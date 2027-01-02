package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

type BookingHandler struct {
	Q             *db.Queries
	Pool          *pgxpool.Pool
	Perms         *PermissionCache
	Notifier      notifications.Notifier
	GChatNotifier notifications.Notifier
	BaseURL       string
}

func (h *BookingHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Get("/{id}", h.Get)
	r.Post("/{id}/shares", h.AddShare)
	r.Delete("/{id}/shares/{shareId}", h.RemoveShare)
	r.Get("/{id}/events", h.ListEvents)
	r.Post("/{id}/events", h.AddNote)
	r.Put("/{id}", h.Update)
	r.Post("/{id}/items", h.AddItems)
	r.Post("/{id}/apply-package", h.ApplyPackage)
	r.Get("/{id}/compare-package", h.ComparePackage)
	r.Delete("/{id}/items/{itemId}", h.RemoveItem)
	r.Post("/{id}/submit", h.Submit)
	r.Post("/{id}/reopen", h.Reopen)
	r.Post("/{id}/cancel", h.Cancel)
	r.Post("/{id}/copy", h.Copy)
	r.Get("/{id}/merge-candidates", h.MergeCandidates)
	r.Post("/{id}/merge", h.Merge)
	r.Post("/{id}/approve", auth.RequireRole("equipment_manager")(http.HandlerFunc(h.Approve)).ServeHTTP)
	r.Post("/{id}/reject", auth.RequireRole("equipment_manager")(http.HandlerFunc(h.Reject)).ServeHTTP)
	r.Post("/{id}/pickup", h.Pickup)
	r.Post("/{id}/finish-pickup", h.FinishPickup)
	r.Post("/{id}/collect-all", h.CollectAll)
	r.Post("/{id}/close", h.Close)
	r.Put("/{id}/items/{itemId}/pickup", h.UpdateItemPickup)
	r.Post("/{id}/items/{itemId}/swap", h.SwapItem)
	r.Post("/{id}/return", h.Return)
	r.Put("/{id}/items/{itemId}/return", h.UpdateItemReturn)
	r.Get("/{id}/items/{itemId}/delay-preview", h.DelayPreview)
	return r
}

// bookingAccess holds the fields needed for access checking.
type bookingAccess struct {
	ID           pgtype.UUID
	CreatedBy    string
	UsedByTeamID pgtype.UUID
	Status       string
}

func accessFromGetBookingRow(b db.GetBookingRow) bookingAccess {
	return bookingAccess{ID: b.ID, CreatedBy: b.CreatedBy, UsedByTeamID: b.UsedByTeamID, Status: b.Status}
}

// isEditable returns true if the booking can be modified.
func isEditable(status string) bool {
	return status == "draft" || status == "confirmed" || status == "picked_up" ||
		status == "submitted" || status == "approved" || status == "rejected"
}

// reopenForEdit returns a pre-checkout booking to draft the moment the user
// edits it (Update/AddItems/RemoveItem, or the explicit Reopen endpoint).
// Items stay reserved; the booking must be explicitly resubmitted. Rejected
// bookings keep their original behavior; submitted/approved/confirmed bookings
// are pulled back the moment the leader changes anything. picked_up bookings
// are NOT downgraded - mid-pickup item adds must keep the booking in
// picked_up. Returns the effective status.
func (h *BookingHandler) reopenForEdit(ctx context.Context, groupID string, actorID string, bookingID pgtype.UUID, status string) string {
	switch status {
	case "rejected", "submitted", "approved", "confirmed":
	default:
		return status
	}
	h.Q.UpdateBookingStatus(ctx, db.UpdateBookingStatusParams{
		ID: bookingID, GroupID: groupID, Status: "draft",
	})
	// The event restarts the draft archive deadline. For a rejected booking it is
	// left out of the thread: the edit itself is what shows in the history.
	metadata, _ := json.Marshal(map[string]string{"from": status})
	h.Q.CreateBookingEvent(ctx, db.CreateBookingEventParams{
		GroupID: groupID, BookingID: bookingID, ActorID: actorID,
		EventType: "reopened",
		Message:   "Bokningen återgick till utkast för redigering",
		Metadata:  metadata,
	})
	return "draft"
}

// itemsChangedMergeWindow bounds how long a burst of item add/remove actions by
// the same actor collapses into a single thread entry, rather than one per
// action - avoids flooding the comment thread when someone is actively
// building their cart. A different actor, a different event type in between
// (comment, approval action), or exceeding the window all start a fresh entry.
const itemsChangedMergeWindow = 10 * time.Minute

// itemsChangedCounts is the structured metadata stored on an items_changed
// event - a running count for this actor's current merge window, not a list
// of items. A future diff view can extend this with article-level detail;
// for now the thread only shows how many, not which.
type itemsChangedCounts struct {
	Added         int  `json:"added"`
	Removed       int  `json:"removed"`
	PreSubmission bool `json:"pre_submission"`
	// Archived marks the entry written when archiving removes an item. It has
	// its own message, so later changes are not merged into it.
	Archived bool `json:"archived,omitempty"`
}

// itemsChangedMessage renders a static, count-free label while the booking
// has never been submitted - a running "Skapade bokning med N" would flicker
// as the count changes while someone is still actively building the cart.
// Once it's been submitted at least once, later edits use add/remove delta
// wording; the item state at each submission is captured on the submitted
// event itself instead (see Submit).
func itemsChangedMessage(c itemsChangedCounts) string {
	if c.PreSubmission {
		return "Påbörjade bokning"
	}
	var parts []string
	if c.Added > 0 {
		parts = append(parts, fmt.Sprintf("La till %d föremål", c.Added))
	}
	if c.Removed > 0 {
		parts = append(parts, fmt.Sprintf("Tog bort %d föremål", c.Removed))
	}
	return strings.Join(parts, ", ")
}

// logItemsChangedEvent merges into the latest booking_events row if it's an
// items_changed event from the same actor within itemsChangedMergeWindow,
// otherwise creates a new event.
func (h *BookingHandler) logItemsChangedEvent(ctx context.Context, groupID string, bookingID pgtype.UUID, actorID string, added, removed int) {
	latest, err := h.Q.GetLatestBookingEvent(ctx, db.GetLatestBookingEventParams{
		BookingID: bookingID, GroupID: groupID,
	})
	if err == nil &&
		latest.EventType == "items_changed" &&
		latest.ActorID == actorID {
		var counts itemsChangedCounts
		json.Unmarshal(latest.Metadata, &counts)
		// A pre-submission entry only says that the booking was started, so
		// repeating it after the window would add nothing.
		if !counts.Archived && (counts.PreSubmission || time.Since(latest.CreatedAt.Time) < itemsChangedMergeWindow) {
			counts.Added += added
			counts.Removed += removed
			metadata, _ := json.Marshal(counts)
			h.Q.UpdateBookingEventMessage(ctx, db.UpdateBookingEventMessageParams{
				ID: latest.ID, GroupID: groupID,
				Message: itemsChangedMessage(counts), Metadata: metadata,
			})
			return
		}
	}

	hasSubmitted, _ := h.Q.HasSubmittedEvent(ctx, db.HasSubmittedEventParams{
		BookingID: bookingID, GroupID: groupID,
	})
	counts := itemsChangedCounts{Added: added, Removed: removed, PreSubmission: !hasSubmitted}
	metadata, _ := json.Marshal(counts)
	h.Q.CreateBookingEvent(ctx, db.CreateBookingEventParams{
		GroupID: groupID, BookingID: bookingID,
		ActorID: actorID, EventType: "items_changed",
		Message: itemsChangedMessage(counts), Metadata: metadata,
	})
}

func (h *BookingHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	var req struct {
		StartDate             string  `json:"start_date"`
		EndDate               string  `json:"end_date"`
		UsedByTeamID          *string `json:"used_by_team_id"`
		UsedByExternal        *string `json:"used_by_external"`
		UsedByExternalContact *string `json:"used_by_external_contact"`
		Title                 string  `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if strings.TrimSpace(req.Title) == "" {
		WriteError(w, http.StatusBadRequest, "title is required")
		return
	}

	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid start_date")
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid end_date")
		return
	}
	if endDate.Before(startDate) {
		WriteError(w, http.StatusBadRequest, "end_date must be after start_date")
		return
	}
	if !checkNewBookingDates(w, &startDate, &endDate, claims.IsManager()) {
		return
	}

	params := db.CreateBookingParams{
		GroupID:   claims.GroupID,
		CreatedBy: claims.MemberID,
		StartDate: pgtype.Date{Time: startDate, Valid: true},
		EndDate:   pgtype.Date{Time: endDate, Valid: true},
		Title:     req.Title,
	}
	if req.UsedByTeamID != nil {
		id, err := parseUUID(*req.UsedByTeamID)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid used_by_team_id")
			return
		}
		params.UsedByTeamID = id
	}
	if status, message := h.bookingOwnerRefusal(r, claims, params.UsedByTeamID); status != 0 {
		WriteError(w, status, message)
		return
	}
	if req.UsedByExternal != nil {
		params.UsedByExternal = pgtype.Text{String: *req.UsedByExternal, Valid: true}
	}
	if req.UsedByExternalContact != nil {
		params.UsedByExternalContact = pgtype.Text{String: *req.UsedByExternalContact, Valid: true}
	}

	booking, err := h.Q.CreateBooking(r.Context(), params)
	if err != nil {
		slog.Error("failed to create booking", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to create booking")
		return
	}
	// Opens the thread; the items added next merge into this entry.
	h.logItemsChangedEvent(r.Context(), claims.GroupID, booking.ID, claims.MemberID, 0, 0)
	WriteJSON(w, http.StatusCreated, booking)
}

// teamIDsForAccess converts the caller's team memberships to UUIDs for
// ID-based access filtering in SQL. Placeholder memberships whose TeamID is
// empty or not a UUID (hand-built dev claims) are skipped.
func teamIDsForAccess(claims auth.Claims) []pgtype.UUID {
	ids := make([]pgtype.UUID, 0, len(claims.Teams))
	for _, raw := range claims.TeamIDs() {
		id, err := parseUUID(raw)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// callerInTeam reports whether the caller's memberships include the given team.
func callerInTeam(claims auth.Claims, team db.Team) bool {
	_, ok := callerMembership(claims, team)
	return ok
}

// callerMembership returns the caller's membership in the given team.
// Memberships are matched by team ID; only a membership without a usable UUID
// (a placeholder from a dev persona without a resolver) falls back to the team
// name. Team names are not unique per group, so name matching must never decide
// access for a real membership.
func callerMembership(claims auth.Claims, team db.Team) (auth.TeamMembership, bool) {
	id := formatUUID(team.ID)
	for _, t := range claims.Teams {
		if t.TeamID != "" {
			if _, err := parseUUID(t.TeamID); err == nil {
				if t.TeamID == id {
					return t, true
				}
				continue
			}
		}
		if t.TeamName != "" && t.TeamName == team.Name {
			return t, true
		}
	}
	return auth.TeamMembership{}, false
}

// bookingOwnerRefusal says why the caller may not create or reassign a booking
// for the given primary team (or personally, when no team is set). The status
// is 0 when it is allowed. Managers may target any owner in their group;
// everyone else needs book access in a team they belong to and the group's
// booking permission, or the personal-booking permission when the booking is
// personal.
func (h *BookingHandler) bookingOwnerRefusal(r *http.Request, claims auth.Claims, teamID pgtype.UUID) (int, string) {
	if !teamID.Valid {
		if claims.IsManager() {
			return 0, ""
		}
		if !auth.AccessAtLeast(claims.MaxAccess, h.Perms.Get(r, claims.GroupID).PersonalBooking) {
			return http.StatusForbidden, "you are not allowed to create personal bookings"
		}
		return 0, ""
	}
	// Resolve the team group-scoped even for managers: a manager may book for
	// any team in their own group, but never for another tenant's team.
	team, err := h.Q.GetTeamByID(r.Context(), db.GetTeamByIDParams{ID: teamID, GroupID: claims.GroupID})
	if err != nil {
		return http.StatusBadRequest, "team not found"
	}
	if claims.IsManager() {
		return 0, ""
	}
	membership, ok := callerMembership(claims, team)
	if !ok {
		return http.StatusForbidden, "you are not a member of this team"
	}
	if !auth.AccessAtLeast(membership.AccessLevel, auth.AccessBook) ||
		!auth.AccessAtLeast(claims.MaxAccess, h.Perms.Get(r, claims.GroupID).Booking) {
		return http.StatusForbidden, "you are not allowed to book for this team"
	}
	return 0, ""
}

// optionalTextUnchanged reports whether a requested optional text value matches
// the stored one, treating NULL and an empty string as the same empty value.
func optionalTextUnchanged(current pgtype.Text, requested string) bool {
	if !current.Valid {
		return requested == ""
	}
	return current.String == requested
}

func (h *BookingHandler) Get(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: id, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	access := accessFromGetBookingRow(booking)
	permission := h.sharePermission(r.Context(), claims, booking.ID)
	if !h.canViewBookingAs(r.Context(), claims, access, permission) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	items, err := h.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
		BookingID: id, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list booking items")
		return
	}

	shares, err := h.Q.ListBookingShares(r.Context(), db.ListBookingSharesParams{
		BookingID: id, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list booking shares")
		return
	}

	autoApproves := true
	maxLevel, err := h.Q.BookingMaxApprovalLevel(r.Context(), db.BookingMaxApprovalLevelParams{
		BookingID: id, GroupID: claims.GroupID,
	})
	if err == nil {
		teamAccess := h.resolveBookingAccess(r.Context(), claims, booking.UsedByTeamID)
		autoApproves = !needsApprovalForLevel(maxLevel.(string), booking.UsedByTeamID, teamAccess)
	}

	blockedItems, err := h.Q.GetBlockedItemsForBooking(r.Context(), db.GetBlockedItemsForBookingParams{
		BookingID: id, GroupID: claims.GroupID,
	})
	if err != nil {
		slog.Error("failed to check blocked items", "error", err)
		blockedItems = nil
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"booking":           booking,
		"items":             attachVisibleLinks(r.Context(), h.Q, claims, items),
		"auto_approves":     autoApproves,
		"archive_deadline":  archiveDeadline(r.Context(), h.Q, claims.GroupID, booking.ID, booking.Status, booking.CreatedAt, booking.UpdatedAt),
		"blocked_items":     blockedItems,
		"can_close":         canClose(booking, items, time.Now()),
		"shares":            bookingShareResponses(shares),
		"caller_access":     h.callerAccess(r.Context(), claims, access, permission),
		"can_manage_shares": h.canManageBooking(r.Context(), claims, access),
	})
}

// archiveDeadline computes when a booking will be auto-archived (docs/implementation/pre-release.md
// "Booking auto-archive setting"), for the booking-detail countdown - nil unless the
// booking is in one of the two timed states with a nonzero group setting. Mirrors the
// SQL in GetBookingsNearingArchive/GetBookingsPastArchiveDeadline. The draft deadline
// runs from created_at, or from the latest reopening or merge, so the countdown
// applies from the moment a draft is created, with or without items yet - this supersedes the old separate 48h empty-draft cleanup.
func archiveDeadline(ctx context.Context, q *db.Queries, groupID string, bookingID pgtype.UUID, status string, createdAt, updatedAt pgtype.Timestamptz) *time.Time {
	settings, err := q.GetGroupSettings(ctx, groupID)
	if err != nil {
		return nil
	}
	switch status {
	case "draft":
		if settings.DraftArchiveDays <= 0 {
			return nil
		}
		from := createdAt.Time
		restarted, err := q.GetDraftRestartTime(ctx, db.GetDraftRestartTimeParams{BookingID: bookingID, GroupID: groupID})
		if err == nil && restarted.Time.After(from) {
			from = restarted.Time
		}
		t := from.AddDate(0, 0, int(settings.DraftArchiveDays))
		return &t
	case "rejected":
		if settings.RejectedArchiveDays <= 0 {
			return nil
		}
		t := updatedAt.Time.AddDate(0, 0, int(settings.RejectedArchiveDays))
		return &t
	default:
		return nil
	}
}

func (h *BookingHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	// Status filter (e.g. ?status=submitted for approval queue)
	statusFilter := r.URL.Query().Get("status")

	if statusFilter != "" && claims.IsManager() {
		bookings, err := h.Q.ListBookingsByStatus(r.Context(), db.ListBookingsByStatusParams{
			GroupID: claims.GroupID, Status: statusFilter,
		})
		if err != nil {
			slog.Error("failed to list bookings", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to list bookings")
			return
		}
		WriteJSON(w, http.StatusOK, bookings)
		return
	}

	if claims.IsManager() {
		bookings, err := h.Q.ListAllBookings(r.Context(), claims.GroupID)
		if err != nil {
			slog.Error("failed to list bookings", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to list bookings")
			return
		}
		WriteJSON(w, http.StatusOK, bookings)
		return
	}

	bookings, err := h.Q.ListBookingsByUser(r.Context(), db.ListBookingsByUserParams{
		GroupID: claims.GroupID,
		UserID:  claims.MemberID,
		TeamIds: teamIDsForAccess(claims),
	})
	if err != nil {
		slog.Error("failed to list bookings", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list bookings")
		return
	}
	WriteJSON(w, http.StatusOK, bookings)
}

func (h *BookingHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if booking.Status == "picked_up" || !isEditable(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	var req struct {
		StartDate             *string `json:"start_date"`
		EndDate               *string `json:"end_date"`
		UsedByTeamID          *string `json:"used_by_team_id"`
		UsedByExternal        *string `json:"used_by_external"`
		UsedByExternalContact *string `json:"used_by_external_contact"`
		Title                 *string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// A date change checks availability and may swap articles, so the whole
	// edit runs under the assignment lock. A rejected edit changes nothing.
	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if booking.Status == "picked_up" || !isEditable(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	params := db.UpdateBookingParams{
		ID:                    bookingID,
		GroupID:               claims.GroupID,
		StartDate:             booking.StartDate,
		EndDate:               booking.EndDate,
		UsedByTeamID:          booking.UsedByTeamID,
		UsedByExternal:        booking.UsedByExternal,
		UsedByExternalContact: booking.UsedByExternalContact,
		Title:                 booking.Title,
	}

	if req.StartDate != nil {
		t, err := time.Parse("2006-01-02", *req.StartDate)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid start_date")
			return
		}
		params.StartDate = pgtype.Date{Time: t, Valid: true}
	}
	if req.EndDate != nil {
		t, err := time.Parse("2006-01-02", *req.EndDate)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid end_date")
			return
		}
		params.EndDate = pgtype.Date{Time: t, Valid: true}
	}
	if params.EndDate.Time.Before(params.StartDate.Time) {
		WriteError(w, http.StatusBadRequest, "end_date must be after start_date")
		return
	}
	// The edit form resends both dates on every save, so only changed ones count.
	var newStart, newEnd *time.Time
	if !params.StartDate.Time.Equal(booking.StartDate.Time) {
		newStart = &params.StartDate.Time
	}
	if !params.EndDate.Time.Equal(booking.EndDate.Time) {
		newEnd = &params.EndDate.Time
	}
	if !checkNewBookingDates(w, newStart, newEnd, claims.IsManager()) {
		return
	}
	if req.Title != nil {
		if strings.TrimSpace(*req.Title) == "" {
			WriteError(w, http.StatusBadRequest, "title is required")
			return
		}
		params.Title = *req.Title
	}
	if req.UsedByTeamID != nil {
		if *req.UsedByTeamID == "" {
			// Clear team (personal booking)
			params.UsedByTeamID = pgtype.UUID{}
		} else {
			id, err := parseUUID(*req.UsedByTeamID)
			if err != nil {
				WriteError(w, http.StatusBadRequest, "invalid used_by_team_id")
				return
			}
			// Reject a team that does not belong to the caller's group, whether
			// or not the caller is a manager - ownership can never cross tenants.
			if _, err := txh.Q.GetTeamByID(r.Context(), db.GetTeamByIDParams{ID: id, GroupID: claims.GroupID}); err != nil {
				WriteError(w, http.StatusBadRequest, "team not found")
				return
			}
			params.UsedByTeamID = id
		}
	}
	if req.UsedByExternal != nil {
		params.UsedByExternal = pgtype.Text{String: *req.UsedByExternal, Valid: true}
	}
	if req.UsedByExternalContact != nil {
		params.UsedByExternalContact = pgtype.Text{String: *req.UsedByExternalContact, Valid: true}
	}

	// Ownership is the primary team plus the external borrower fields. An edit
	// share may resend them unchanged (the edit form always sends the unit on
	// save), but actually moving the booking to another team/person is a
	// management action: it changes who can cancel/manage it and whose access
	// level decides approval. Reassignment must also satisfy the same rules as
	// creating a booking for that owner.
	ownershipChanged := params.UsedByTeamID != booking.UsedByTeamID
	if req.UsedByExternal != nil && !optionalTextUnchanged(booking.UsedByExternal, *req.UsedByExternal) {
		ownershipChanged = true
	}
	if req.UsedByExternalContact != nil && !optionalTextUnchanged(booking.UsedByExternalContact, *req.UsedByExternalContact) {
		ownershipChanged = true
	}
	if ownershipChanged {
		if !txh.canManageBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
			WriteError(w, http.StatusForbidden, "forbidden")
			return
		}
		if status, message := txh.bookingOwnerRefusal(r, claims, params.UsedByTeamID); status != 0 {
			WriteError(w, status, message)
			return
		}
	}

	// If dates changed, re-validate availability for all existing items.
	// Compared via .Time.Equal() rather than struct !=: pgtype.Date embeds
	// time.Time, and struct equality on time.Time can spuriously report a
	// change for the same instant depending on how the value was constructed
	// (parsed vs. scanned from the DB).
	datesChanged := !params.StartDate.Time.Equal(booking.StartDate.Time) || !params.EndDate.Time.Equal(booking.EndDate.Time)
	var swapMessages []string
	if datesChanged {
		items, err := txh.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
			BookingID: bookingID, GroupID: claims.GroupID,
		})
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "failed to check items")
			return
		}

		available, err := txh.Q.AvailableArticlesExcludingBooking(r.Context(), db.AvailableArticlesExcludingBookingParams{
			GroupID:          claims.GroupID,
			ExcludeBookingID: bookingID,
			ExcludeOwnItems:  false,
			StartDate:        params.StartDate,
			EndDate:          params.EndDate,
		})
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "failed to check availability")
			return
		}

		availSet := map[pgtype.UUID]bool{}
		for _, a := range available {
			availSet[a.ID] = true
		}

		// Exclude every unit this booking already holds, so a swap can never
		// reassign an item onto another item of its own - grown as swaps happen
		// below so two conflicting items in the same request can't both be
		// handed the same single replacement unit.
		excludeIDs := make([]pgtype.UUID, len(items))
		for i, item := range items {
			excludeIDs[i] = item.ArticleID
		}

		var conflictNames, conflictIDs []string
		for _, item := range items {
			if item.ReturnStatus.Valid && item.ReturnStatus.String != "pending" {
				continue // already returned, skip
			}
			if availSet[item.ArticleID] {
				continue
			}

			// docs/implementation/delayed-return-swap.md decision 7: try to silently substitute
			// an equivalent unit for the new date range before falling back to
			// the 409 - the user doesn't care which physical unit they end up
			// with, only that they have one.
			replacementID, err := txh.Q.FindReplacementArticle(r.Context(), db.FindReplacementArticleParams{
				GroupID:        claims.GroupID,
				ScopeKey:       linkScopeKey(item.CommercialName, item.CommonName),
				LocationID:     item.LocationID,
				Statuses:       []string{"ok", "reported_usable"},
				ExcludeIds:     excludeIDs,
				StartDate:      params.StartDate,
				EndDate:        params.EndDate,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				conflictNames = append(conflictNames, item.CommonName)
				conflictIDs = append(conflictIDs, formatUUID(item.ArticleID))
				continue
			}
			if err == nil {
				_, err = txh.Q.SwapBookingItemArticleByArticle(r.Context(), db.SwapBookingItemArticleByArticleParams{
					NewArticleID: replacementID,
					OldArticleID: item.ArticleID,
					BookingID:    bookingID,
					GroupID:      claims.GroupID,
				})
			}
			if err != nil {
				WriteError(w, http.StatusInternalServerError, "failed to swap article")
				return
			}

			excludeIDs = append(excludeIDs, replacementID)
			replacement, err := txh.Q.GetArticle(r.Context(), db.GetArticleParams{ID: replacementID, GroupID: claims.GroupID})
			if err == nil {
				swapMessages = append(swapMessages, "Bytte automatiskt ut "+item.CommonName+" mot "+replacement.CommonName+" för de nya datumen.")
			}
		}
		if len(conflictNames) > 0 {
			errKey := "article_not_available_for_dates"
			if len(conflictNames) > 1 {
				errKey = "articles_not_available_for_dates"
			}
			WriteErrorWithParams(w, http.StatusConflict, errKey, map[string]string{
				"name":        conflictNames[0],
				"names":       strings.Join(conflictNames, ", "),
				"count":       strconv.Itoa(len(conflictNames)),
				"article_ids": strings.Join(conflictIDs, ","),
			})
			return
		}
	}

	// Only downgrade the booking once every validation has passed: a rejected
	// edit (bad dates, unavailable items) must leave the status untouched.
	booking.Status = txh.reopenForEdit(r.Context(), claims.GroupID, claims.MemberID, bookingID, booking.Status)

	updated, err := txh.Q.UpdateBooking(r.Context(), params)
	if err != nil {
		slog.Error("failed to update booking", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return
	}

	txh.logBookingEdits(r.Context(), claims.MemberID, booking, params)
	for _, message := range swapMessages {
		txh.logBookingEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, "swap", message, nil)
	}

	// If team changed on a confirmed booking, re-evaluate approval
	teamChanged := params.UsedByTeamID != booking.UsedByTeamID
	if teamChanged && updated.Status != "draft" && updated.Status != "returned" && updated.Status != "cancelled" {
		maxLevel, err := txh.Q.BookingMaxApprovalLevel(r.Context(), db.BookingMaxApprovalLevelParams{
			BookingID: bookingID, GroupID: claims.GroupID,
		})
		if err == nil {
			teamAccess := txh.resolveBookingAccess(r.Context(), claims, updated.UsedByTeamID)
			needs := needsApprovalForLevel(maxLevel.(string), updated.UsedByTeamID, teamAccess)

			if needs && (updated.Status == "confirmed" || updated.Status == "approved") {
				// Downgrade: new team needs approval
				updated, _ = txh.Q.UpdateBookingStatus(r.Context(), db.UpdateBookingStatusParams{
					ID: bookingID, GroupID: claims.GroupID, Status: "submitted",
				})
				txh.Q.CreateBookingEvent(r.Context(), db.CreateBookingEventParams{
					GroupID: claims.GroupID, BookingID: bookingID,
					ActorID: claims.MemberID, EventType: "submitted",
					Message:  teamChangeNeedsApprovalMessage,
					Metadata: []byte("{}"),
				})
			} else if !needs && updated.Status == "submitted" {
				// Upgrade: new team doesn't need approval
				updated, _ = txh.Q.UpdateBookingStatus(r.Context(), db.UpdateBookingStatusParams{
					ID: bookingID, GroupID: claims.GroupID, Status: "confirmed",
				})
			}
		}
	}

	if !commitBookingUpdate(w, r, tx) {
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

// AddItems assigns specific available articles to a booking.
func (h *BookingHandler) AddItems(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !isEditable(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	var req struct {
		CommercialName string `json:"commercial_name"`
		LocationName   string `json:"location_name"`
		Quantity       int    `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.CommercialName == "" || req.Quantity < 1 {
		WriteError(w, http.StatusBadRequest, "commercial_name and quantity >= 1 required")
		return
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if !isEditable(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	available, err := txh.availableForNewItems(r.Context(), claims.GroupID, booking)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to check availability")
		return
	}

	matches := func(a db.AvailableArticlesExcludingBookingRow) bool {
		return linkScopeKey(a.CommercialName, a.CommonName) == req.CommercialName &&
			(req.LocationName == "" || a.LocationName == req.LocationName)
	}
	// A picked-up booking is never reopened, so nothing needing approval may be
	// added to it (the same rule as applying a package).
	eligible := matches
	if booking.Status == "picked_up" {
		eligible = func(a db.AvailableArticlesExcludingBookingRow) bool {
			return matches(a) && a.ApprovalLevel == "none"
		}
	}
	matching := pickAvailable(available, eligible, req.Quantity)
	if len(matching) < req.Quantity && len(pickAvailable(available, matches, req.Quantity)) > len(matching) {
		WriteError(w, http.StatusConflict, "pickup_add_requires_approval")
		return
	}

	if len(matching) < req.Quantity {
		WriteErrorWithParams(w, http.StatusConflict, "insufficient_availability", map[string]string{"available": fmt.Sprintf("%d", len(matching)), "requested": fmt.Sprintf("%d", req.Quantity)})
		return
	}

	added, err := txh.addArticlesToBooking(r.Context(), claims, &booking, matching, duringPickup(r, booking.Status))
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		slog.Error("failed to add booking item", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to add item")
		return
	}

	WriteJSON(w, http.StatusCreated, added)
}

// availableForNewItems lists the articles that can still be added to the
// booking for its date range: bookable, not reserved by another overlapping
// booking and not already on this booking.
func (h *BookingHandler) availableForNewItems(ctx context.Context, groupID string, booking db.GetBookingRow) ([]db.AvailableArticlesExcludingBookingRow, error) {
	return h.Q.AvailableArticlesExcludingBooking(ctx, db.AvailableArticlesExcludingBookingParams{
		GroupID:          groupID,
		ExcludeBookingID: booking.ID,
		ExcludeOwnItems:  true,
		StartDate:        booking.StartDate,
		EndDate:          booking.EndDate,
	})
}

// pickAvailable returns up to limit of the available articles accepted by
// match, in availability order.
func pickAvailable(available []db.AvailableArticlesExcludingBookingRow, match func(db.AvailableArticlesExcludingBookingRow) bool, limit int) []db.AvailableArticlesExcludingBookingRow {
	var picked []db.AvailableArticlesExcludingBookingRow
	for _, a := range available {
		if len(picked) == limit {
			break
		}
		if match(a) {
			picked = append(picked, a)
		}
	}
	return picked
}

// addArticlesToBooking is the shared add-items path: it reopens the booking
// for editing (only once the articles are known to be available), assigns the
// articles, records one merged items_changed event for the whole batch and
// applies the approval auto-transition. booking.Status is updated to the
// effective status. With fromPickupList set (see duringPickup) the booking
// keeps its status, unless the articles need approval. Every statement goes through h.Q, so a caller that needs
// atomicity passes a handler whose Q is bound to a transaction.
func (h *BookingHandler) addArticlesToBooking(ctx context.Context, claims auth.Claims, booking *db.GetBookingRow, articles []db.AvailableArticlesExcludingBookingRow, fromPickupList bool) ([]db.BookingItem, error) {
	// Only downgrade the booking once the request is valid and the items are
	// actually available: a failed add must leave the status untouched.
	keepStatus := fromPickupList && !h.anyNeedsApproval(ctx, claims, booking.UsedByTeamID, articles)
	if !keepStatus {
		booking.Status = h.reopenForEdit(ctx, claims.GroupID, claims.MemberID, booking.ID, booking.Status)
	}

	added := make([]db.BookingItem, 0, len(articles))
	for _, a := range articles {
		item, err := h.Q.AddBookingItem(ctx, db.AddBookingItemParams{
			GroupID:   claims.GroupID,
			BookingID: booking.ID,
			ArticleID: a.ID,
		})
		if err != nil {
			return nil, err
		}
		added = append(added, item)
		LogArticleEvent(ctx, h.Q, claims, a.ID, "booked", "Added to booking", map[string]string{
			"booking_id": formatUUID(booking.ID),
		})
	}

	h.logItemsChangedEvent(ctx, claims.GroupID, booking.ID, claims.MemberID, len(added), 0)

	// Auto-transition: if confirmed booking now has approval-required items, check level
	if booking.Status == "confirmed" && !keepStatus {
		maxLevel, err := h.Q.BookingMaxApprovalLevel(ctx, db.BookingMaxApprovalLevelParams{
			BookingID: booking.ID, GroupID: claims.GroupID,
		})
		if err == nil {
			teamAccess := h.resolveBookingAccess(ctx, claims, booking.UsedByTeamID)
			if needsApprovalForLevel(maxLevel.(string), booking.UsedByTeamID, teamAccess) {
				h.Q.UpdateBookingStatus(ctx, db.UpdateBookingStatusParams{
					ID: booking.ID, GroupID: claims.GroupID, Status: "submitted",
				})
			}
		}
	}
	return added, nil
}

func (h *BookingHandler) RemoveItem(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid booking id")
		return
	}
	itemID, err := parseUUID(chi.URLParam(r, "itemId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid item id")
		return
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if !isEditable(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	items, err := txh.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to check items")
		return
	}
	var articleID pgtype.UUID
	found, collected := false, false
	for _, item := range items {
		if item.ID == itemID {
			articleID = item.ArticleID
			collected = isCollected(item)
			found = true
			break
		}
	}
	if !found {
		WriteError(w, http.StatusNotFound, "item not found")
		return
	}

	// Only downgrade the booking once the item is known to exist and belong to
	// this booking: a 404 must leave the status untouched.
	if !duringPickup(r, booking.Status) {
		booking.Status = txh.reopenForEdit(r.Context(), claims.GroupID, claims.MemberID, bookingID, booking.Status)
	}

	err = txh.Q.RemoveBookingItem(r.Context(), db.RemoveBookingItemParams{
		ID: itemID, GroupID: claims.GroupID, BookingID: bookingID,
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "item not found")
		return
	}

	LogArticleEvent(r.Context(), txh.Q, claims, articleID, "unbooked", "Removed from booking", map[string]string{
		"booking_id": formatUUID(bookingID),
	})
	txh.logItemsChangedEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, 0, 1)

	// Auto-transition: if submitted booking no longer needs approval, auto-confirm
	if booking.Status == "submitted" {
		maxLevel, err := txh.Q.BookingMaxApprovalLevel(r.Context(), db.BookingMaxApprovalLevelParams{
			BookingID: bookingID, GroupID: claims.GroupID,
		})
		if err == nil {
			teamAccess := txh.resolveBookingAccess(r.Context(), claims, booking.UsedByTeamID)
			if !needsApprovalForLevel(maxLevel.(string), booking.UsedByTeamID, teamAccess) {
				txh.Q.UpdateBookingStatus(r.Context(), db.UpdateBookingStatusParams{
					ID: bookingID, GroupID: claims.GroupID, Status: "confirmed",
				})
			}
		}
	}

	// Removing the last collected item ends the pickup, like unticking it.
	if collected {
		if err := txh.revertEmptyPickup(r.Context(), claims, booking); err != nil {
			slog.Error("failed to revert pickup", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to update booking")
			return
		}
	}
	if !commitBookingUpdate(w, r, tx) {
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Reopen returns a pre-checkout booking to draft for editing ("Redigera"):
// items stay reserved, the booking must be explicitly resubmitted afterwards.
// Rejected bookings keep their original behavior; submitted/approved/confirmed
// bookings are pulled back before any change is made, so the edit page always
// works in draft mode. A no-op for drafts; picked_up and later statuses are
// not editable this way.
func (h *BookingHandler) Reopen(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	switch booking.Status {
	case "draft":
		// Already editable - idempotent no-op.
	case "submitted", "approved", "confirmed", "rejected":
		txh.reopenForEdit(r.Context(), claims.GroupID, claims.MemberID, bookingID, booking.Status)
	default:
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	updated, err := txh.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return
	}
	if !commitBookingUpdate(w, r, tx) {
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

func (h *BookingHandler) Submit(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req struct {
		Message       string `json:"message"`
		ForceApproval bool   `json:"force_approval"`
	}
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&req)
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	// Collected items cannot be submitted: the booking stays picked up.
	if booking.Status == "picked_up" || !isEditable(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	needsApproval := req.ForceApproval
	if !needsApproval {
		maxLevel, err := txh.Q.BookingMaxApprovalLevel(r.Context(), db.BookingMaxApprovalLevelParams{
			BookingID: bookingID, GroupID: claims.GroupID,
		})
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "failed to check approval")
			return
		}

		teamAccess := txh.resolveBookingAccess(r.Context(), claims, booking.UsedByTeamID)
		needsApproval = needsApprovalForLevel(maxLevel.(string), booking.UsedByTeamID, teamAccess)
	}

	newStatus := "confirmed"
	if needsApproval {
		newStatus = "submitted"
	}

	updated, err := txh.Q.UpdateBookingStatus(r.Context(), db.UpdateBookingStatusParams{
		ID: bookingID, GroupID: claims.GroupID, Status: newStatus,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return
	}

	items, _ := txh.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	message := fmt.Sprintf("%d föremål", len(items))
	if req.Message != "" {
		message = req.Message + " - " + message
	}

	// Compare against the previous submission so a resubmit can send an
	// item diff. The snapshot is stored on this submitted event for next time.
	changes := notifications.BookingItemChanges{}
	previous, prevErr := txh.Q.GetLatestSubmittedBookingEvent(r.Context(), db.GetLatestSubmittedBookingEventParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if prevErr == nil {
		changes = diffBookingItems(previous.Metadata, items)
	} else if !errors.Is(prevErr, pgx.ErrNoRows) {
		slog.Error("failed to load previous submitted booking event", "booking_id", bookingID, "error", prevErr)
	}
	snapshot, _ := json.Marshal(bookingItemsSnapshotFor(items))
	txh.Q.CreateBookingEvent(r.Context(), db.CreateBookingEventParams{
		GroupID: claims.GroupID, BookingID: bookingID,
		ActorID: claims.MemberID, EventType: "submitted",
		Metadata: snapshot,
		Message:  message,
	})

	if !commitBookingUpdate(w, r, tx) {
		return
	}
	if h.Notifier != nil {
		b, n, gn, q, u := updated, h.Notifier, h.GChatNotifier, h.Q, h.BaseURL
		go notifications.SendBookingSubmitted(context.Background(), q, n, gn, b, notifications.Submission{
			NeedsApproval: newStatus == "submitted",
			Changes:       changes,
			ActorID:       claims.MemberID,
			Message:       req.Message,
		}, u)
	}

	WriteJSON(w, http.StatusOK, updated)
}

// anyBooking is the permission check for routes that already require a manager.
func anyBooking(*BookingHandler, context.Context, auth.Claims, bookingAccess) bool { return true }

// Approve transitions a submitted booking to confirmed.
func (h *BookingHandler) Approve(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req struct {
		Message string `json:"message"`
	}
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&req)
	}

	txh, tx, _, ok := h.lockBooking(w, r, claims, bookingID, anyBooking)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	updated, err := txh.Q.ApproveBooking(r.Context(), db.ApproveBookingParams{
		ID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found or not in submitted status")
		return
	}

	txh.Q.CreateBookingEvent(r.Context(), db.CreateBookingEventParams{
		GroupID: claims.GroupID, BookingID: bookingID,
		ActorID: claims.MemberID, EventType: "approved",
		Metadata: []byte("{}"),
		Message:  req.Message,
	})

	if !commitBookingUpdate(w, r, tx) {
		return
	}
	if h.Notifier != nil {
		b, n, gn, q, u := updated, h.Notifier, h.GChatNotifier, h.Q, h.BaseURL
		go notifications.SendBookingApproved(context.Background(), q, n, gn, b, claims.MemberID, req.Message, u)
	}

	WriteJSON(w, http.StatusOK, updated)
}

// Reject transitions a submitted booking back to draft.
func (h *BookingHandler) Reject(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req struct {
		Message string `json:"message"`
	}
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&req)
	}

	txh, tx, _, ok := h.lockBooking(w, r, claims, bookingID, anyBooking)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	updated, err := txh.Q.RejectBooking(r.Context(), db.RejectBookingParams{
		ID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found or not in submitted status")
		return
	}

	txh.Q.CreateBookingEvent(r.Context(), db.CreateBookingEventParams{
		GroupID: claims.GroupID, BookingID: bookingID,
		ActorID: claims.MemberID, EventType: "rejected",
		Metadata: []byte("{}"),
		Message:  req.Message,
	})

	if !commitBookingUpdate(w, r, tx) {
		return
	}
	if h.Notifier != nil {
		b, n, gn, q, u := updated, h.Notifier, h.GChatNotifier, h.Q, h.BaseURL
		go notifications.SendBookingRejected(context.Background(), q, n, gn, b, claims.MemberID, req.Message, u)
	}

	WriteJSON(w, http.StatusOK, updated)
}

// ListEvents returns the event history for a booking.
func (h *BookingHandler) ListEvents(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canViewBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	events, err := h.Q.ListBookingEvents(r.Context(), db.ListBookingEventsParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list events")
		return
	}
	out := make([]bookingEventResponse, len(events))
	for i, e := range events {
		out[i] = bookingEventResponse{ListBookingEventsRow: e, TypedMessage: hasTypedMessage(e.EventType, e.Message)}
	}
	WriteJSON(w, http.StatusOK, out)
}

type bookingEventResponse struct {
	db.ListBookingEventsRow
	// TypedMessage marks text written by a person, which the UI never hides.
	TypedMessage bool `json:"typed_message"`
}

// AddNote adds a note event to a booking. Any user with access can add notes regardless of status.
func (h *BookingHandler) AddNote(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	// Viewers may comment - notes are not a booking mutation.
	if !h.canViewBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	var req struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Message == "" {
		WriteError(w, http.StatusBadRequest, "message required")
		return
	}

	event, err := h.Q.CreateBookingEvent(r.Context(), db.CreateBookingEventParams{
		GroupID: claims.GroupID, BookingID: bookingID,
		ActorID: claims.MemberID, EventType: "note",
		Message:  req.Message,
		Metadata: []byte("{}"),
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to add note")
		return
	}

	if h.Notifier != nil {
		b := db.Booking{
			ID: booking.ID, GroupID: booking.GroupID, CreatedBy: booking.CreatedBy,
			UsedByTeamID: booking.UsedByTeamID, StartDate: booking.StartDate,
			EndDate: booking.EndDate, Status: booking.Status, Title: booking.Title,
		}
		n, gn, q, u := h.Notifier, h.GChatNotifier, h.Q, h.BaseURL
		go notifications.SendBookingCommented(context.Background(), q, n, gn, b, claims.MemberID, req.Message, u)
	}
	WriteJSON(w, http.StatusCreated, event)
}

// Cancel transitions a booking to cancelled. Drafts are deleted entirely.
func (h *BookingHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	// Cancelling is a management action - editors and viewers cannot do it.
	txh, tx, booking, ok := h.lockBooking(w, r, claims, bookingID, (*BookingHandler).canManageBooking)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if booking.Status == "returned" || booking.Status == "cancelled" {
		WriteError(w, http.StatusBadRequest, "booking already completed")
		return
	}
	if booking.Status == "picked_up" {
		WriteError(w, http.StatusBadRequest, "booking is picked up")
		return
	}

	if booking.Status == "draft" {
		// Delete drafts entirely
		err = txh.Q.DeleteBooking(r.Context(), db.DeleteBookingParams{ID: bookingID, GroupID: claims.GroupID})
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "failed to delete draft")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			WriteError(w, http.StatusInternalServerError, "failed to delete draft")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	updated, err := txh.Q.UpdateBookingStatus(r.Context(), db.UpdateBookingStatusParams{
		ID: bookingID, GroupID: claims.GroupID, Status: "cancelled",
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to cancel booking")
		return
	}
	txh.logBookingEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, "cancelled", "",
		map[string]string{"from": booking.Status})

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("failed to cancel booking", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to cancel booking")
		return
	}
	if h.Notifier != nil {
		b, n, gn, q, u := updated, h.Notifier, h.GChatNotifier, h.Q, h.BaseURL
		go notifications.SendBookingCancelled(context.Background(), q, n, gn, b, claims.MemberID, u)
	}

	WriteJSON(w, http.StatusOK, updated)
}

// Pickup is kept for API compatibility and changes nothing: a booking becomes
// picked_up when the first item is collected (see startPickup).
func (h *BookingHandler) Pickup(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if booking.Status != "confirmed" && booking.Status != "approved" {
		WriteError(w, http.StatusBadRequest, "booking must be confirmed or approved")
		return
	}
	WriteJSON(w, http.StatusOK, booking)
}

// FinishPickup closes a partial pickup. Items that were not actually collected
// are marked not_picked_up so their reservation is released and they are
// excluded from the return checklist. Collected items keep the normal return
// flow, and the booking stays in picked_up status.
func (h *BookingHandler) FinishPickup(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if booking.Status != "picked_up" {
		WriteError(w, http.StatusBadRequest, "booking must be in picked_up status")
		return
	}

	items, err := txh.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list booking items")
		return
	}
	picked := 0
	for _, item := range items {
		if item.PickupStatus.Valid && (item.PickupStatus.String == "picked_up" || item.PickupStatus.String == "swapped") {
			picked++
		}
	}
	if picked == 0 {
		WriteError(w, http.StatusBadRequest, "pickup_requires_picked_item")
		return
	}

	released, err := txh.Q.FinishBookingPickup(r.Context(), db.FinishBookingPickupParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to finish pickup")
		return
	}
	message := "Uthämtning avslutad"
	if released > 0 {
		message = "Uthämtning avslutad - föremål som inte hämtades är fria igen"
	}
	// Finishing again without releasing anything is not a new action.
	latest, err := txh.Q.GetLatestBookingEvent(r.Context(), db.GetLatestBookingEventParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if released > 0 || err != nil || latest.EventType != "pickup_finished" {
		txh.logBookingEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, "pickup_finished", message,
			map[string]int{"not_picked_up": int(released)})
	}

	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("failed to finish pickup", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to finish pickup")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"released": released, "picked": picked})
}

// UpdateItemPickup sets the pickup_status for a single booking item.
func (h *BookingHandler) UpdateItemPickup(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid booking id")
		return
	}
	itemID, err := parseUUID(chi.URLParam(r, "itemId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid item id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !canCollect(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking must be confirmed, approved or picked_up")
		return
	}

	var req struct {
		PickupStatus string `json:"pickup_status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	switch req.PickupStatus {
	case "picked_up", "":
		// "" clears the status (undo)
	default:
		WriteError(w, http.StatusBadRequest, "pickup_status must be picked_up or empty")
		return
	}

	var pickupStatus pgtype.Text
	if req.PickupStatus != "" {
		pickupStatus = pgtype.Text{String: req.PickupStatus, Valid: true}
	}

	// The tick and the status change that follows from it are one change.
	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if !canCollect(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking must be confirmed, approved or picked_up")
		return
	}

	current, err := txh.bookingItem(r.Context(), claims.GroupID, bookingID, itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "item not found")
		return
	}
	if err != nil {
		slog.Error("failed to load booking item", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return
	}
	// Clearing the pickup also clears the return (see the query).
	returnStatus := current.ReturnStatus
	if !pickupStatus.Valid {
		returnStatus = pgtype.Text{}
	}
	if !txh.mayHold(w, r, booking, current, pickupStatus, returnStatus) {
		return
	}

	item, err := txh.Q.UpdateBookingItemPickupStatus(r.Context(), db.UpdateBookingItemPickupStatusParams{
		ID: itemID, GroupID: claims.GroupID, BookingID: bookingID,
		PickupStatus: pickupStatus,
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "item not found")
		return
	}

	if req.PickupStatus == "picked_up" {
		LogArticleEvent(r.Context(), txh.Q, claims, item.ArticleID, "picked_up", "Picked up", map[string]string{
			"booking_id": formatUUID(bookingID),
		})
		err = txh.startPickup(r.Context(), claims, booking, "")
	} else {
		err = txh.revertEmptyPickup(r.Context(), claims, booking)
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		slog.Error("failed to update pickup", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return
	}

	WriteJSON(w, http.StatusOK, item)
}

// bookingItem returns one item of a booking, or pgx.ErrNoRows.
func (h *BookingHandler) bookingItem(ctx context.Context, groupID string, bookingID, itemID pgtype.UUID) (db.ListBookingItemsRow, error) {
	items, err := h.Q.ListBookingItems(ctx, db.ListBookingItemsParams{BookingID: bookingID, GroupID: groupID})
	if err != nil {
		return db.ListBookingItemsRow{}, err
	}
	for _, item := range items {
		if item.ID == itemID {
			return item, nil
		}
	}
	return db.ListBookingItemsRow{}, pgx.ErrNoRows
}

// holdsArticle reports whether an item with these statuses reserves its article.
func holdsArticle(pickup, returned pgtype.Text) bool {
	return pickup.String != "not_picked_up" &&
		(!returned.Valid || returned.String == "pending" || returned.String == "delayed")
}

// articlesReservedByOthers returns the articles that other bookings hold during
// the booking's dates.
func (h *BookingHandler) articlesReservedByOthers(ctx context.Context, booking db.GetBookingRow) (map[pgtype.UUID]bool, error) {
	reserved, err := h.Q.ReservedArticleIDs(ctx, db.ReservedArticleIDsParams{
		GroupID:          booking.GroupID,
		ExcludeBookingID: booking.ID,
		StartDate:        booking.StartDate,
		EndDate:          booking.EndDate,
	})
	if err != nil {
		return nil, err
	}
	taken := make(map[pgtype.UUID]bool, len(reserved))
	for _, id := range reserved {
		taken[id] = true
	}
	return taken, nil
}

// mayHold checks a change of an item's statuses that would make a released or
// returned item reserve its article again: no other booking may hold it. It
// must run under the assignment lock. On refusal or failure the response has
// been written and it returns false.
func (h *BookingHandler) mayHold(w http.ResponseWriter, r *http.Request, booking db.GetBookingRow, item db.ListBookingItemsRow, pickup, returned pgtype.Text) bool {
	if holdsArticle(item.PickupStatus, item.ReturnStatus) || !holdsArticle(pickup, returned) {
		return true
	}
	taken, err := h.articlesReservedByOthers(r.Context(), booking)
	if err != nil {
		slog.Error("failed to check availability", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to check availability")
		return false
	}
	if taken[item.ArticleID] {
		name := itemDisplayName(item.CommonName, item.CommercialName)
		WriteErrorWithParams(w, http.StatusConflict, "item_held_by_other_booking", map[string]string{"name": name})
		return false
	}
	return true
}

// SwapItem replaces the article on a booking item during pickup.
func (h *BookingHandler) SwapItem(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid booking id")
		return
	}
	itemID, err := parseUUID(chi.URLParam(r, "itemId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid item id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !canCollect(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking must be confirmed, approved or picked_up")
		return
	}

	var req struct {
		NewArticleID string `json:"new_article_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	newArticleID, err := parseUUID(req.NewArticleID)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid new_article_id")
		return
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if !canCollect(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking must be confirmed, approved or picked_up")
		return
	}

	// Verify the new article is available for this booking's dates
	available, err := txh.Q.AvailableArticlesExcludingBooking(r.Context(), db.AvailableArticlesExcludingBookingParams{
		GroupID:          claims.GroupID,
		ExcludeBookingID: bookingID,
		ExcludeOwnItems:  true,
		StartDate:        booking.StartDate,
		EndDate:          booking.EndDate,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to check availability")
		return
	}

	found := false
	var replacement db.AvailableArticlesExcludingBookingRow
	for _, a := range available {
		if a.ID == newArticleID {
			found = true
			replacement = a
			break
		}
	}
	newName := replacement.CommonName
	if !found {
		WriteError(w, http.StatusConflict, "article not available")
		return
	}

	items, err := txh.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list booking items")
		return
	}
	var old db.ListBookingItemsRow
	for _, existing := range items {
		if existing.ID == itemID {
			old = existing
		}
	}
	oldName := old.CommonName
	if old.ID.Valid && !swapNeedsNoApproval(old, replacement) {
		WriteError(w, http.StatusConflict, "pickup_add_requires_approval")
		return
	}

	item, err := txh.Q.SwapBookingItemArticle(r.Context(), db.SwapBookingItemArticleParams{
		ID: itemID, GroupID: claims.GroupID, BookingID: bookingID,
		NewArticleID: newArticleID,
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "item not found")
		return
	}
	LogArticleEvent(r.Context(), txh.Q, claims, newArticleID, "picked_up", "Swapped in during pickup", map[string]string{
		"booking_id": formatUUID(bookingID),
	})
	txh.logBookingEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, "swap",
		"Bytte ut "+oldName+" mot "+newName+" vid utlämningen.", nil)
	// A swapped-in item counts as collected.
	if err := txh.startPickup(r.Context(), claims, booking, ""); err != nil {
		slog.Error("failed to start pickup", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to swap article")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to swap article")
		return
	}
	WriteJSON(w, http.StatusOK, item)
}

// Return transitions a picked_up booking to returned.
func (h *BookingHandler) Return(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if booking.Status != "picked_up" {
		WriteError(w, http.StatusBadRequest, "booking must be in picked_up status")
		return
	}

	allReturned, err := txh.Q.AllItemsReturned(r.Context(), db.AllItemsReturnedParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to check return status")
		return
	}
	if !allReturned {
		WriteError(w, http.StatusBadRequest, "not all items have been returned")
		return
	}

	updated, err := txh.Q.UpdateBookingStatus(r.Context(), db.UpdateBookingStatusParams{
		ID: bookingID, GroupID: claims.GroupID, Status: "returned",
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return
	}
	txh.logBookingEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, "return_finished", "", nil)
	if !commitBookingUpdate(w, r, tx) {
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

// commitBookingUpdate commits a booking change. On failure the response has
// been written and it returns false.
func commitBookingUpdate(w http.ResponseWriter, r *http.Request, tx pgx.Tx) bool {
	if err := tx.Commit(r.Context()); err != nil {
		slog.Error("failed to update booking", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return false
	}
	return true
}

// itemDisplayName names one article: its own name, or the product name when it
// has none.
func itemDisplayName(commonName, commercialName string) string {
	if commonName != "" {
		return commonName
	}
	return commercialName
}

// UpdateItemReturn sets the return status for a single booking item.
// reported_usable, reported_unusable, missing: caller is responsible for creating an issue
// via POST /issues with the booking_id. This endpoint no longer sets article status directly.
func (h *BookingHandler) UpdateItemReturn(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid booking id")
		return
	}
	itemID, err := parseUUID(chi.URLParam(r, "itemId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid item id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if booking.Status != "picked_up" && booking.Status != "returned" {
		WriteError(w, http.StatusBadRequest, "booking must be in picked_up or returned status")
		return
	}

	var req struct {
		ReturnStatus       string   `json:"return_status"`
		ExpectedReturnDate *string  `json:"expected_return_date"`
		ImageIds           []string `json:"image_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	validStatuses := map[string]bool{"returned_ok": true, "delayed": true, "reported_usable": true, "reported_unusable": true, "missing": true, "": true}
	if !validStatuses[req.ReturnStatus] {
		WriteError(w, http.StatusBadRequest, "return_status must be returned_ok, delayed, reported_usable, reported_unusable, missing, or empty")
		return
	}

	if req.ReturnStatus == "delayed" && req.ExpectedReturnDate == nil {
		WriteError(w, http.StatusBadRequest, "expected_return_date required when return_status is delayed")
		return
	}

	var returnStatus pgtype.Text
	if req.ReturnStatus != "" {
		returnStatus = pgtype.Text{String: req.ReturnStatus, Valid: true}
	}

	// Only meaningful while return_status is 'delayed' - cleared for every other
	// outcome (including undo), since the estimate no longer applies.
	var expectedReturnDate pgtype.Date
	var expectedReturnDateParsed time.Time
	if req.ReturnStatus == "delayed" {
		t, err := time.Parse("2006-01-02", *req.ExpectedReturnDate)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid expected_return_date")
			return
		}
		expectedReturnDateParsed = t
		expectedReturnDate = pgtype.Date{Time: t, Valid: true}
	}

	// The status is read again under the lock: undoing a return reclaims the
	// article, and a returned booking is reopened.
	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if booking.Status != "picked_up" && booking.Status != "returned" {
		WriteError(w, http.StatusBadRequest, "booking must be in picked_up or returned status")
		return
	}
	current, err := txh.bookingItem(r.Context(), claims.GroupID, bookingID, itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "item not found")
		return
	}
	if err != nil {
		slog.Error("failed to load booking item", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return
	}
	if !txh.mayHold(w, r, booking, current, current.PickupStatus, returnStatus) {
		return
	}

	item, err := txh.Q.UpdateBookingItemReturnStatus(r.Context(), db.UpdateBookingItemReturnStatusParams{
		ID: itemID, GroupID: claims.GroupID, BookingID: bookingID,
		ReturnStatus:       returnStatus,
		ExpectedReturnDate: expectedReturnDate,
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "item not found")
		return
	}

	// Changing a return on a returned booking reopens it, once the change is made.
	if booking.Status == "returned" {
		if _, err := txh.Q.UpdateBookingStatus(r.Context(), db.UpdateBookingStatusParams{
			ID: bookingID, GroupID: claims.GroupID, Status: "picked_up",
		}); err != nil {
			WriteError(w, http.StatusInternalServerError, "failed to update booking")
			return
		}
		txh.logBookingEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, "reopened",
			"Återlämningen ändrades - bokningen är aktiv igen", map[string]string{"from": "returned"})
	}

	switch req.ReturnStatus {
	case "delayed", "reported_usable", "reported_unusable", "missing":
		mark := returnMark{
			ItemID: formatUUID(item.ID), Status: req.ReturnStatus,
			Name: itemDisplayName(current.CommonName, current.CommercialName),
		}
		if expectedReturnDate.Valid {
			mark.ExpectedReturnDate = expectedReturnDate.Time.Format("2006-01-02")
		}
		txh.logReturnMarkedEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, mark)
	}

	// Log return events. reported_usable/reported_unusable/missing: caller creates issue via POST /issues.
	// Article status is derived from issue entities, not set directly here.
	switch req.ReturnStatus {
	case "returned_ok":
		LogArticleEvent(r.Context(), txh.Q, claims, item.ArticleID, "returned", "Returned OK", map[string]string{
			"booking_id": formatUUID(bookingID),
		})
	case "delayed":
		LogArticleEvent(r.Context(), txh.Q, claims, item.ArticleID, "returned", "Delayed return", map[string]string{
			"return_status": "delayed", "booking_id": formatUUID(bookingID),
		})
	}
	if !commitBookingUpdate(w, r, tx) {
		return
	}

	// The swaps take the assignment lock themselves, so they run after the commit.
	switch req.ReturnStatus {
	case "delayed":
		// docs/implementation/delayed-return-swap.md: try to silently substitute an equivalent
		// unit into whichever booking is waiting on this exact article before
		// its expected return date arrives.
		if _, err := ResolveBlockedItemsForArticle(r.Context(), h.Pool, h.Q, h.Notifier, h.GChatNotifier, h.BaseURL, claims.GroupID, item.ArticleID, expectedReturnDateParsed, false); err != nil {
			slog.Error("delayed-item swap resolution failed", "article_id", item.ArticleID, "error", err)
		}
	case "reported_usable":
		// No article status side effect - caller creates issue via POST /issues.
		// Opportunistic upgrade only (docs/implementation/delayed-return-swap.md decision 6): the
		// unit is still bookable, so a waiting booking is never actually blocked -
		// swap it onto a fully-ok unit if one's free, otherwise leave it as-is.
		if _, err := ResolveBlockedItemsForArticle(r.Context(), h.Pool, h.Q, h.Notifier, h.GChatNotifier, h.BaseURL, claims.GroupID, item.ArticleID, time.Now(), true); err != nil {
			slog.Error("reported_usable upgrade resolution failed", "article_id", item.ArticleID, "error", err)
		}
	case "reported_unusable", "missing":
		// No article status side effect - caller creates issue via POST /issues.
		// The article becomes genuinely unbookable, so any waiting booking gets
		// the full swap-or-notify treatment, identical to a delayed item.
		if _, err := ResolveBlockedItemsForArticle(r.Context(), h.Pool, h.Q, h.Notifier, h.GChatNotifier, h.BaseURL, claims.GroupID, item.ArticleID, time.Now(), false); err != nil {
			slog.Error("condition-change swap resolution failed", "article_id", item.ArticleID, "error", err)
		}
	}

	WriteJSON(w, http.StatusOK, item)
}

// DelayPreview shows the "next expected user" (docs/implementation/delayed-return-swap.md) while a
// manager is still filling in the expected_return_date field, before saving - read-only,
// makes no changes. Reuses FindWaitingBookingItemsForArticle with check_date = the
// date currently typed into the form, rather than today.
func (h *BookingHandler) DelayPreview(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid booking id")
		return
	}
	itemID, err := parseUUID(chi.URLParam(r, "itemId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid item id")
		return
	}
	checkDate, err := time.Parse("2006-01-02", r.URL.Query().Get("expected_return_date"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid expected_return_date")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	// Read-only preview.
	if !h.canViewBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	items, err := h.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list booking items")
		return
	}
	var articleID pgtype.UUID
	found := false
	for _, item := range items {
		if item.ID == itemID {
			articleID = item.ArticleID
			found = true
			break
		}
	}
	if !found {
		WriteError(w, http.StatusNotFound, "item not found")
		return
	}

	waiting, err := h.Q.FindWaitingBookingItemsForArticle(r.Context(), db.FindWaitingBookingItemsForArticleParams{
		ArticleID: articleID,
		GroupID:   claims.GroupID,
		CheckDate: pgtype.Date{Time: checkDate, Valid: true},
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to check waiting bookings")
		return
	}
	if len(waiting) == 0 {
		WriteJSON(w, http.StatusOK, map[string]any{"blocked": false})
		return
	}
	earliest := waiting[0]
	WriteJSON(w, http.StatusOK, map[string]any{
		"blocked":        true,
		"booking_id":     formatUUID(earliest.BookingID),
		"holder_user_id": earliest.CreatedBy,
		"holder_name":    earliest.CreatorName.String,
		"holder_picture": earliest.CreatorPicture.String,
	})
}

// Copy creates a new draft booking with the same unit and items as the source.
// The request may carry the new dates; without them a placeholder (today + 7
// days) is used until the user picks some. An item whose article is not free for
// those dates gets an equivalent unit, or is left out when there is none
// (items_copied < items_total).
func (h *BookingHandler) Copy(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	sourceID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	source, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: sourceID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	// A copy is a new booking owned by the source's team/person, so the caller
	// needs both booking rights and the same ownership rights as Create.
	if !claims.CanBook() {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !h.canViewBooking(r.Context(), claims, accessFromGetBookingRow(source)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if status, message := h.bookingOwnerRefusal(r, claims, source.UsedByTeamID); status != 0 {
		WriteError(w, status, message)
		return
	}

	var req struct {
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	startDate := bookingToday(time.Now())
	endDate := startDate.AddDate(0, 0, 7)
	if req.StartDate != "" || req.EndDate != "" {
		if startDate, err = time.Parse("2006-01-02", req.StartDate); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid start_date")
			return
		}
		if endDate, err = time.Parse("2006-01-02", req.EndDate); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid end_date")
			return
		}
		if endDate.Before(startDate) {
			WriteError(w, http.StatusBadRequest, "end_date must be after start_date")
			return
		}
		if !checkNewBookingDates(w, &startDate, &endDate, claims.IsManager()) {
			return
		}
	}

	tx, txQ, err := beginAssignment(r.Context(), h.Pool, h.Q, claims.GroupID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to create copy")
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	sourceItems, err := txQ.ListBookingItems(r.Context(), db.ListBookingItemsParams{
		BookingID: sourceID, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list source items")
		return
	}

	newBooking, err := txQ.CreateBooking(r.Context(), db.CreateBookingParams{
		GroupID:               claims.GroupID,
		CreatedBy:             claims.MemberID,
		UsedByTeamID:          source.UsedByTeamID,
		UsedByExternal:        source.UsedByExternal,
		UsedByExternalContact: source.UsedByExternalContact,
		StartDate:             pgtype.Date{Time: startDate, Valid: true},
		EndDate:               pgtype.Date{Time: endDate, Valid: true},
		Title:                 source.Title,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to create copy")
		return
	}

	available, err := h.bound(txQ).availableForNewItems(r.Context(), claims.GroupID, db.GetBookingRow{
		ID: newBooking.ID, StartDate: newBooking.StartDate, EndDate: newBooking.EndDate,
	})
	if err != nil {
		slog.Error("failed to check availability", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to check availability")
		return
	}
	articleIDs := copyAssignments(sourceItems, available)
	for _, articleID := range articleIDs {
		if _, err := txQ.AddBookingItem(r.Context(), db.AddBookingItemParams{
			GroupID:   claims.GroupID,
			BookingID: newBooking.ID,
			ArticleID: articleID,
		}); err != nil {
			slog.Error("failed to copy booking item", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to create copy")
			return
		}
	}
	txh := h.bound(txQ)
	txh.logBookingEvent(r.Context(), claims.GroupID, sourceID, claims.MemberID, "copied",
		"Kopierades till en ny bokning.", map[string]string{"to": formatUUID(newBooking.ID)})
	txh.logBookingEvent(r.Context(), claims.GroupID, newBooking.ID, claims.MemberID, "copied",
		"Kopierad från bokningen \""+source.Title+"\" ("+source.StartDate.Time.Format("2006-01-02")+" - "+
			source.EndDate.Time.Format("2006-01-02")+").", map[string]string{"from": formatUUID(sourceID)})
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to create copy")
		return
	}

	WriteJSON(w, http.StatusCreated, map[string]any{
		"booking":      newBooking,
		"items_copied": len(articleIDs),
		"items_total":  len(sourceItems),
	})
}

// copyAssignments picks the articles for a copy of items: the same article where
// it is free, otherwise another free unit of the same product type and
// location. Items with neither are left out.
func copyAssignments(items []db.ListBookingItemsRow, available []db.AvailableArticlesExcludingBookingRow) []pgtype.UUID {
	free := make(map[pgtype.UUID]bool, len(available))
	for _, a := range available {
		free[a.ID] = true
	}
	picked := make([]pgtype.UUID, 0, len(items))
	// Keep the source's own articles first, so that a substitute never takes a
	// unit that a later item holds itself.
	var missing []db.ListBookingItemsRow
	for _, item := range items {
		if free[item.ArticleID] {
			picked = append(picked, item.ArticleID)
			delete(free, item.ArticleID)
		} else {
			missing = append(missing, item)
		}
	}
	for _, item := range missing {
		substitute := pickAvailable(available, func(a db.AvailableArticlesExcludingBookingRow) bool {
			return free[a.ID] && a.LocationID == item.LocationID &&
				linkScopeKey(a.CommercialName, a.CommonName) == linkScopeKey(item.CommercialName, item.CommonName)
		}, 1)
		if len(substitute) == 1 {
			picked = append(picked, substitute[0].ID)
			delete(free, substitute[0].ID)
		}
	}
	return picked
}

// resolveBookingAccess returns the effective access level for a booking from
// the booking's own primary team, not the caller's teams. Approval must follow
// the team that will use the equipment: an editor from a trusted team cannot
// upgrade a book-level booking, and a manager booking on behalf of a trusted
// team gets that team's approval treatment. The one exception is scouts, who get
// at most "book" so that they are never trusted: callers who belong to the
// primary team without a role, or who have no role in any team. The latter can
// still edit a booking they created earlier or that is shared with them.
// Personal bookings (no team) use "book" level, which always requires approval.
func (h *BookingHandler) resolveBookingAccess(ctx context.Context, claims auth.Claims, usedByTeamID pgtype.UUID) string {
	if !usedByTeamID.Valid {
		return auth.AccessBook
	}
	team, err := h.Q.GetTeamByID(ctx, db.GetTeamByIDParams{ID: usedByTeamID, GroupID: claims.GroupID})
	if err != nil {
		return auth.AccessBook
	}
	if !claims.IsManager() && (claims.MemberOnlyIn(formatUUID(usedByTeamID)) || !claims.HoldsRole()) {
		return auth.CapMemberAccess(team.AccessLevel)
	}
	return team.AccessLevel
}

// needsApprovalForLevel applies the approval matrix:
//   - personal bookings (no team) always need approval, regardless of article level
//   - none: never needs approval
//   - low: needs approval unless teamAccess >= trusted
//   - high: always needs approval (even for managers)
func needsApprovalForLevel(articleLevel string, usedByTeamID pgtype.UUID, teamAccess string) bool {
	if !usedByTeamID.Valid {
		return true
	}
	switch articleLevel {
	case "high":
		return true
	case "low":
		return !auth.AccessAtLeast(teamAccess, auth.AccessTrusted)
	}
	return false
}

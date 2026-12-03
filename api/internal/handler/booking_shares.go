package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// isPrimaryTeamMember reports whether the caller belongs to the booking's
// "used by" team, matched by team ID (names are not unique per group).
func (h *BookingHandler) isPrimaryTeamMember(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	if !b.UsedByTeamID.Valid {
		return false
	}
	team, err := h.Q.GetTeamByID(ctx, db.GetTeamByIDParams{
		ID: b.UsedByTeamID, GroupID: claims.GroupID,
	})
	if err != nil {
		return false
	}
	return callerInTeam(claims, team)
}

// sharePermission returns the caller's effective permission on a booking
// ("edit" or "view"), or "" when the booking is not shared with them. A direct
// user share and a team share both count; edit wins over view.
func (h *BookingHandler) sharePermission(ctx context.Context, claims auth.Claims, bookingID pgtype.UUID) string {
	permission, err := h.Q.GetBookingSharePermission(ctx, db.GetBookingSharePermissionParams{
		BookingID: bookingID,
		GroupID:   claims.GroupID,
		UserID:    claims.MemberID,
		TeamIds:   teamIDsForAccess(claims),
	})
	if err != nil {
		return ""
	}
	return permission
}

// canManageBooking covers owners, equipment managers and members of the
// booking's primary team. Shared users never qualify - only these three may
// manage shares or cancel the booking.
func (h *BookingHandler) canManageBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	if claims.MemberID == b.CreatedBy {
		return true
	}
	if claims.IsManager() {
		return true
	}
	return h.isPrimaryTeamMember(ctx, claims, b)
}

// canViewBooking is canViewBookingAs with the share permission looked up.
func (h *BookingHandler) canViewBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	return h.canViewBookingAs(ctx, claims, b, h.sharePermission(ctx, claims, b.ID))
}

func (h *BookingHandler) canViewBookingAs(ctx context.Context, claims auth.Claims, b bookingAccess, permission string) bool {
	return h.canManageBooking(ctx, claims, b) || permission != ""
}

// canEditBooking allows owners, managers, primary-team members and shares with
// the edit permission.
func (h *BookingHandler) canEditBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	if h.canManageBooking(ctx, claims, b) {
		return true
	}
	return h.sharePermission(ctx, claims, b.ID) == "edit"
}

// callerAccess describes the caller's relationship to the booking for the
// detail response: owner, manager (equipment manager or primary-team member),
// edit, view, or "" when they have no access.
func (h *BookingHandler) callerAccess(ctx context.Context, claims auth.Claims, b bookingAccess, sharePermission string) string {
	switch {
	case claims.MemberID == b.CreatedBy:
		return "owner"
	case claims.IsManager():
		return "manager"
	case h.isPrimaryTeamMember(ctx, claims, b):
		return "manager"
	case sharePermission == "edit":
		return "edit"
	case sharePermission != "":
		return "view"
	default:
		return ""
	}
}

// bookingShareResponse is the API shape of one share row. User and team details
// are flattened, with the irrelevant half left null.
type bookingShareResponse struct {
	ID                    string  `json:"id"`
	UserID                *string `json:"user_id"`
	TeamID                *string `json:"team_id"`
	Name                  string  `json:"name"`
	Picture               *string `json:"picture"`
	Email                 *string `json:"email"`
	TeamName              *string `json:"team_name"`
	TeamType              *string `json:"team_type"`
	TeamNotificationEmail *string `json:"team_notification_email"`
	Permission            string  `json:"permission"`
}

func bookingShareResponses(rows []db.ListBookingSharesRow) []bookingShareResponse {
	result := make([]bookingShareResponse, 0, len(rows))
	for _, s := range rows {
		resp := bookingShareResponse{
			ID:         formatUUID(s.ID),
			Permission: s.Permission,
		}
		if s.UserID.Valid {
			userID := s.UserID.String
			resp.UserID = &userID
			resp.Name = s.UserName.String
			if s.UserPicture.Valid {
				picture := s.UserPicture.String
				resp.Picture = &picture
			}
			if s.UserEmail.Valid {
				email := s.UserEmail.String
				resp.Email = &email
			}
		}
		if s.TeamID.Valid {
			teamID := formatUUID(s.TeamID)
			resp.TeamID = &teamID
			resp.Name = s.TeamName.String
			teamName := s.TeamName.String
			resp.TeamName = &teamName
			teamType := s.TeamType.String
			resp.TeamType = &teamType
			if s.TeamNotificationEmail.Valid {
				email := s.TeamNotificationEmail.String
				resp.TeamNotificationEmail = &email
			}
		}
		result = append(result, resp)
	}
	return result
}

// writeShares responds with the booking's current share list.
func (h *BookingHandler) writeShares(w http.ResponseWriter, r *http.Request, claims auth.Claims, bookingID pgtype.UUID, status int) {
	rows, err := h.Q.ListBookingShares(r.Context(), db.ListBookingSharesParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		slog.Error("failed to list booking shares", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list booking shares")
		return
	}
	WriteJSON(w, status, bookingShareResponses(rows))
}

// sharesChangedMergeWindow bounds how long a burst of share add/remove actions
// by the same actor collapses into a single thread entry, mirroring
// itemsChangedMergeWindow: a different actor or a different event type in
// between starts a fresh entry.
const sharesChangedMergeWindow = 10 * time.Minute

// shareChange is one user or team being added to or removed from the booking's
// share list. Permission is only recorded for additions - an addition without
// a permission still grants edit, so it is always present there.
type shareChange struct {
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	Name       string `json:"name"`
	Permission string `json:"permission,omitempty"`
}

// sharesChangedMetadata is the structured payload stored on a shares_changed
// event: the run of changes merged into this entry, in the order they happened.
type sharesChangedMetadata struct {
	Changes []shareChange `json:"changes"`
}

func sharePermissionWording(permission string) string {
	if permission == "edit" {
		return "kan ändra"
	}
	return "kan bara se"
}

// joinSwedishList renders a natural-language list: "a", "a och b",
// "a, b och c".
func joinSwedishList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " och " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " och " + items[len(items)-1]
	}
}

// sharesChangedMessage renders the thread message for a run of merged share
// changes, e.g. "Delade bokningen med Anna (kan ändra)" or
// "Tog bort delningen med Erik". Additions and removals in the same entry are
// combined with " och ".
func sharesChangedMessage(changes []shareChange) string {
	var added, removed []string
	for _, c := range changes {
		switch c.Action {
		case "added":
			added = append(added, fmt.Sprintf("%s (%s)", c.Name, sharePermissionWording(c.Permission)))
		case "removed":
			removed = append(removed, c.Name)
		}
	}

	var parts []string
	if len(added) > 0 {
		parts = append(parts, "Delade bokningen med "+joinSwedishList(added))
	}
	if len(removed) > 0 {
		parts = append(parts, "tog bort delningen med "+joinSwedishList(removed))
	}
	message := strings.Join(parts, " och ")
	if len(added) == 0 && message != "" {
		message = "T" + message[1:]
	}
	return message
}

// mergeShareChange folds one change into a run of share changes, keeping the
// list at the target's net effect:
//   - same target and action: an added entry takes the latest permission, a
//     removed entry stays as one removal;
//   - existing added + new removed: the pair cancels out and both are dropped;
//   - existing removed + new added: the removal is replaced by the addition,
//     keeping its position and the latest permission;
//   - otherwise the change is appended.
//
// A target is identified by target_type + name, so a user and a team sharing a
// name are still tracked separately.
func mergeShareChange(changes []shareChange, change shareChange) []shareChange {
	for i, existing := range changes {
		if existing.TargetType != change.TargetType || existing.Name != change.Name {
			continue
		}
		switch {
		case existing.Action == "added" && change.Action == "added":
			changes[i].Permission = change.Permission
		case existing.Action == "removed" && change.Action == "removed":
			// One removal is enough.
		case existing.Action == "added" && change.Action == "removed":
			changes = append(changes[:i], changes[i+1:]...)
		case existing.Action == "removed" && change.Action == "added":
			changes[i] = change
		}
		return changes
	}
	return append(changes, change)
}

// logSharesChangedEvent merges a share change into the latest booking_events
// row when it is a shares_changed event from the same actor within
// sharesChangedMergeWindow, otherwise creates a new event. Changes collapse to
// each target's net effect; an event whose changes all cancel out is deleted so
// the thread never shows an empty entry. Failures are logged only: recording
// the history must never fail the share operation itself.
func (h *BookingHandler) logSharesChangedEvent(ctx context.Context, groupID string, bookingID pgtype.UUID, actorID string, change shareChange) {
	latest, err := h.Q.GetLatestBookingEvent(ctx, db.GetLatestBookingEventParams{
		BookingID: bookingID, GroupID: groupID,
	})
	if err == nil &&
		latest.EventType == "shares_changed" &&
		latest.ActorID == actorID &&
		time.Since(latest.CreatedAt.Time) < sharesChangedMergeWindow {
		var metadata sharesChangedMetadata
		json.Unmarshal(latest.Metadata, &metadata)
		changes := mergeShareChange(metadata.Changes, change)
		if len(changes) == 0 {
			if _, err := h.Q.DeleteBookingEvent(ctx, db.DeleteBookingEventParams{
				ID: latest.ID, GroupID: groupID,
			}); err != nil {
				slog.Error("failed to delete cancelled booking share event", "error", err)
			}
			return
		}
		metadata.Changes = changes
		raw, _ := json.Marshal(metadata)
		if _, err := h.Q.UpdateBookingEventMessage(ctx, db.UpdateBookingEventMessageParams{
			ID: latest.ID, GroupID: groupID,
			Message: sharesChangedMessage(metadata.Changes), Metadata: raw,
		}); err != nil {
			slog.Error("failed to update booking share event", "error", err)
		}
		return
	}

	metadata := sharesChangedMetadata{Changes: mergeShareChange(nil, change)}
	raw, _ := json.Marshal(metadata)
	if _, err := h.Q.CreateBookingEvent(ctx, db.CreateBookingEventParams{
		GroupID: groupID, BookingID: bookingID,
		ActorID: actorID, EventType: "shares_changed",
		Message: sharesChangedMessage(metadata.Changes), Metadata: raw,
	}); err != nil {
		slog.Error("failed to log booking share event", "error", err)
	}
}

// AddShare shares a booking with a user or a team, with edit or view permission.
func (h *BookingHandler) AddShare(w http.ResponseWriter, r *http.Request) {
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
	if !h.canManageBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	var req struct {
		UserID     *string `json:"user_id"`
		TeamID     *string `json:"team_id"`
		Permission string  `json:"permission"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Permission != "edit" && req.Permission != "view" {
		WriteError(w, http.StatusBadRequest, "booking_share_invalid_permission")
		return
	}

	hasUser := req.UserID != nil && strings.TrimSpace(*req.UserID) != ""
	hasTeam := req.TeamID != nil && strings.TrimSpace(*req.TeamID) != ""
	if hasUser == hasTeam {
		WriteError(w, http.StatusBadRequest, "booking_share_invalid_target")
		return
	}

	params := db.CreateBookingShareParams{
		GroupID:    claims.GroupID,
		BookingID:  bookingID,
		Permission: req.Permission,
		CreatedBy:  claims.MemberID,
	}

	change := shareChange{Action: "added", Permission: req.Permission}
	if hasUser {
		userID := *req.UserID
		if userID == booking.CreatedBy {
			WriteError(w, http.StatusBadRequest, "booking_share_redundant_target")
			return
		}
		user, err := h.Q.GetUser(r.Context(), db.GetUserParams{ID: userID, GroupID: claims.GroupID})
		if err != nil {
			WriteError(w, http.StatusBadRequest, "booking_share_invalid_target")
			return
		}
		params.UserID = pgtype.Text{String: userID, Valid: true}
		change.TargetType = "user"
		change.Name = user.Name
	} else {
		teamID, err := parseUUID(*req.TeamID)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "booking_share_invalid_target")
			return
		}
		if booking.UsedByTeamID.Valid && teamID == booking.UsedByTeamID {
			WriteError(w, http.StatusBadRequest, "booking_share_redundant_target")
			return
		}
		team, err := h.Q.GetTeamByID(r.Context(), db.GetTeamByIDParams{ID: teamID, GroupID: claims.GroupID})
		if err != nil {
			WriteError(w, http.StatusBadRequest, "booking_share_invalid_target")
			return
		}
		params.TeamID = teamID
		change.TargetType = "team"
		change.Name = team.Name
	}

	if _, err := h.Q.CreateBookingShare(r.Context(), params); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			WriteError(w, http.StatusConflict, "booking_share_duplicate")
			return
		}
		slog.Error("failed to add booking share", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to add booking share")
		return
	}

	h.logSharesChangedEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, change)

	h.writeShares(w, r, claims, bookingID, http.StatusCreated)
}

// RemoveShare removes a share from a booking.
func (h *BookingHandler) RemoveShare(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	shareID, err := parseUUID(chi.URLParam(r, "shareId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid share id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canManageBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	// Read the share before deleting it so the thread entry can name the
	// removed target. A share that isn't in this booking's list leaves change
	// nil and the delete below responds 404 as before.
	shares, err := h.Q.ListBookingShares(r.Context(), db.ListBookingSharesParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		slog.Error("failed to list booking shares", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list booking shares")
		return
	}
	var change *shareChange
	for _, share := range shares {
		if share.ID != shareID {
			continue
		}
		removedChange := shareChange{Action: "removed"}
		if share.UserID.Valid {
			removedChange.TargetType = "user"
			removedChange.Name = share.UserName.String
		} else if share.TeamID.Valid {
			removedChange.TargetType = "team"
			removedChange.Name = share.TeamName.String
		}
		change = &removedChange
		break
	}

	removed, err := h.Q.DeleteBookingShare(r.Context(), db.DeleteBookingShareParams{
		ID: shareID, BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		slog.Error("failed to remove booking share", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to remove booking share")
		return
	}
	if removed == 0 {
		WriteError(w, http.StatusNotFound, "booking_share_not_found")
		return
	}

	if change != nil {
		h.logSharesChangedEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, *change)
	}

	h.writeShares(w, r, claims, bookingID, http.StatusOK)
}

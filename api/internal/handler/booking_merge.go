package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

// Merging moves the items of one booking (the source) into another (the
// target), which keeps its dates and title, and cancels the source. The rules
// are described in docs/implementation/SPEC.md "Merging bookings".

const mergeNeedsApprovalMessage = "Bokning behöver godkännande efter sammanslagning"

// mergeApprovalSlackDays is how many days of the kept booking's period may fall
// outside an approved period while the approval still carries over.
const mergeApprovalSlackDays = 2

// sharesOwner reports whether the bookings have the same creator, team or
// external borrower. A missing team or borrower matches nothing.
func sharesOwner(a, b db.GetBookingRow) bool {
	return a.CreatedBy == b.CreatedBy ||
		(a.UsedByTeamID.Valid && a.UsedByTeamID == b.UsedByTeamID) ||
		(a.UsedByExternal.String != "" && a.UsedByExternal.String == b.UsedByExternal.String)
}

// approvalCoversDates reports whether an approval given for the approved
// booking's period holds for the kept booking's: the periods overlap and at most
// mergeApprovalSlackDays days of the kept one fall outside.
func approvalCoversDates(approved, kept db.GetBookingRow) bool {
	if kept.StartDate.Time.After(approved.EndDate.Time) || kept.EndDate.Time.Before(approved.StartDate.Time) {
		return false
	}
	days := func(from, to time.Time) int { return max(int(to.Sub(from).Hours()/24), 0) }
	outside := days(kept.StartDate.Time, approved.StartDate.Time) + days(approved.EndDate.Time, kept.EndDate.Time)
	return outside <= mergeApprovalSlackDays
}

func isOpenForMerge(status string) bool {
	switch status {
	case "draft", "submitted", "rejected", "approved", "confirmed", "picked_up":
		return true
	}
	return false
}

// isApproved reports whether the booking's contents have passed approval.
func isApproved(status string) bool {
	return status == "approved" || status == "confirmed" || status == "picked_up"
}

func isCollected(item db.ListBookingItemsRow) bool {
	return item.PickupStatus.String == "picked_up" || item.PickupStatus.String == "swapped"
}

func returnStarted(items []db.ListBookingItemsRow) bool {
	for _, item := range items {
		if item.ReturnStatus.Valid && item.ReturnStatus.String != "pending" {
			return true
		}
	}
	return false
}

// movableItems are the items that still hold their article.
func movableItems(items []db.ListBookingItemsRow) []db.ListBookingItemsRow {
	movable := make([]db.ListBookingItemsRow, 0, len(items))
	for _, item := range items {
		if item.PickupStatus.String != "not_picked_up" {
			movable = append(movable, item)
		}
	}
	return movable
}

// mergeRefusal returns the error key that rules out merging source into target
// regardless of which items they hold, or "" when the two can be merged.
func mergeRefusal(target, source db.GetBookingRow, targetItems, sourceItems []db.ListBookingItemsRow) string {
	switch {
	case !isOpenForMerge(target.Status) || !isOpenForMerge(source.Status):
		return "merge_booking_closed"
	case !sharesOwner(target, source):
		return "merge_different_owner"
	case returnStarted(targetItems) || returnStarted(sourceItems):
		return "merge_return_started"
	// The result would be picked up, which an unapproved booking cannot become.
	case source.Status == "picked_up" && !isApproved(target.Status):
		return "merge_picked_up_into_unapproved"
	case len(movableItems(sourceItems)) == 0:
		return "merge_nothing_to_move"
	}
	return ""
}

func writeMergeItemsError(w http.ResponseWriter, key string, items []db.ListBookingItemsRow) {
	names := make([]string, len(items))
	for i, item := range items {
		if names[i] = item.CommonName; names[i] == "" {
			names[i] = item.CommercialName
		}
	}
	WriteErrorWithParams(w, http.StatusConflict, key, map[string]string{
		"names": strings.Join(names, ", "),
		"count": strconv.Itoa(len(names)),
	})
}

type mergeCandidate struct {
	ID        pgtype.UUID `json:"id"`
	Title     string      `json:"title"`
	Status    string      `json:"status"`
	StartDate pgtype.Date `json:"start_date"`
	EndDate   pgtype.Date `json:"end_date"`
	ItemCount int         `json:"item_count"`
	// The owner can differ from the kept booking's.
	CreatorName    pgtype.Text `json:"creator_name"`
	TeamName       pgtype.Text `json:"team_name"`
	UsedByExternal pgtype.Text `json:"used_by_external"`
}

// MergeCandidates lists the bookings that can be merged into this one. Item
// availability and approval are only checked by Merge, which names the items.
func (h *BookingHandler) MergeCandidates(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	target, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canManageBooking(r.Context(), claims, accessFromGetBookingRow(target)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	candidates, err := h.mergeCandidates(r.Context(), claims, target)
	if err != nil {
		slog.Error("failed to list merge candidates", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list bookings")
		return
	}
	WriteJSON(w, http.StatusOK, candidates)
}

func (h *BookingHandler) mergeCandidates(ctx context.Context, claims auth.Claims, target db.GetBookingRow) ([]mergeCandidate, error) {
	candidates := []mergeCandidate{}
	if !isOpenForMerge(target.Status) {
		return candidates, nil
	}
	targetItems, err := h.Q.ListBookingItems(ctx, db.ListBookingItemsParams{BookingID: target.ID, GroupID: target.GroupID})
	if err != nil {
		return nil, err
	}
	ids, err := h.Q.ListMergeCandidateIDs(ctx, db.ListMergeCandidateIDsParams{
		GroupID:        target.GroupID,
		BookingID:      target.ID,
		CreatedBy:      target.CreatedBy,
		UsedByTeamID:   target.UsedByTeamID,
		UsedByExternal: target.UsedByExternal.String,
	})
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		source, err := h.Q.GetBooking(ctx, db.GetBookingParams{ID: id, GroupID: target.GroupID})
		if err != nil {
			return nil, err
		}
		if !h.canManageBooking(ctx, claims, accessFromGetBookingRow(source)) {
			continue
		}
		items, err := h.Q.ListBookingItems(ctx, db.ListBookingItemsParams{BookingID: id, GroupID: target.GroupID})
		if err != nil {
			return nil, err
		}
		if mergeRefusal(target, source, targetItems, items) != "" {
			continue
		}
		candidates = append(candidates, mergeCandidate{
			ID: source.ID, Title: source.Title, Status: source.Status,
			StartDate: source.StartDate, EndDate: source.EndDate,
			ItemCount:   len(movableItems(items)),
			CreatorName: source.CreatorName, TeamName: source.TeamName, UsedByExternal: source.UsedByExternal,
		})
	}
	return candidates, nil
}

// Merge moves the items of the source booking into this one and cancels the
// source. Nothing changes unless every item can be moved.
func (h *BookingHandler) Merge(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	targetID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		SourceBookingID string `json:"source_booking_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	sourceID, err := parseUUID(req.SourceBookingID)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid source_booking_id")
		return
	}
	if sourceID == targetID {
		WriteError(w, http.StatusBadRequest, "merge_same_booking")
		return
	}

	fail := func(err error) {
		slog.Error("failed to merge bookings", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to merge bookings")
	}
	ctx := r.Context()
	tx, txQ, err := beginAssignment(ctx, h.Pool, h.Q, claims.GroupID)
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	txh := h.bound(txQ)

	both := []pgtype.UUID{targetID, sourceID}
	if err := txQ.LockBookingsForMerge(ctx, db.LockBookingsForMergeParams{GroupID: claims.GroupID, BookingIds: both}); err != nil {
		fail(err)
		return
	}
	if err := txQ.LockBookingItemsForMerge(ctx, db.LockBookingItemsForMergeParams{GroupID: claims.GroupID, BookingIds: both}); err != nil {
		fail(err)
		return
	}

	var bookings [2]db.GetBookingRow
	var items [2][]db.ListBookingItemsRow
	for i, id := range both {
		bookings[i], err = txQ.GetBooking(ctx, db.GetBookingParams{ID: id, GroupID: claims.GroupID})
		if err != nil {
			WriteError(w, http.StatusNotFound, "booking not found")
			return
		}
		if !txh.canManageBooking(ctx, claims, accessFromGetBookingRow(bookings[i])) {
			WriteError(w, http.StatusForbidden, "forbidden")
			return
		}
		items[i], err = txQ.ListBookingItems(ctx, db.ListBookingItemsParams{BookingID: id, GroupID: claims.GroupID})
		if err != nil {
			fail(err)
			return
		}
	}
	target, source := bookings[0], bookings[1]
	if key := mergeRefusal(target, source, items[0], items[1]); key != "" {
		WriteError(w, http.StatusBadRequest, key)
		return
	}
	moving := movableItems(items[1])

	// The same unit can be on both when their dates differ. A row the target
	// released as not_picked_up makes way for the source's.
	held := map[pgtype.UUID]db.ListBookingItemsRow{}
	for _, item := range items[0] {
		held[item.ArticleID] = item
	}
	var onBoth []db.ListBookingItemsRow
	var released []pgtype.UUID
	for _, item := range moving {
		existing, ok := held[item.ArticleID]
		switch {
		case !ok:
		case existing.PickupStatus.String == "not_picked_up":
			released = append(released, existing.ID)
		default:
			onBoth = append(onBoth, item)
		}
	}
	if len(onBoth) > 0 {
		writeMergeItemsError(w, "merge_items_on_both", onBoth)
		return
	}

	// Cancelled first, so that the source no longer reserves its own items in
	// the availability check for the target's dates.
	if _, err := txQ.UpdateBookingStatus(ctx, db.UpdateBookingStatusParams{
		ID: sourceID, GroupID: claims.GroupID, Status: "cancelled",
	}); err != nil {
		fail(err)
		return
	}
	unavailable, err := txh.unavailableForMerge(ctx, target, moving)
	if err != nil {
		fail(err)
		return
	}
	if len(unavailable) > 0 {
		writeMergeItemsError(w, "merge_items_not_available", unavailable)
		return
	}

	// An approval given to the source carries over if the dates are about the
	// same. Its being confirmed can rest on its own team's access level, so for
	// another team only a manager's approval counts.
	covered := isApproved(source.Status) && approvalCoversDates(source, target)
	if covered && source.UsedByTeamID != target.UsedByTeamID {
		covered, err = txQ.IsManagerApproved(ctx, db.IsManagerApprovedParams{BookingID: sourceID, GroupID: claims.GroupID})
		if err != nil {
			fail(err)
			return
		}
	}
	var unapproved []db.ListBookingItemsRow
	teamAccess := txh.resolveBookingAccess(ctx, claims.GroupID, target.UsedByTeamID)
	for _, item := range moving {
		if !covered && needsApprovalForLevel(item.ApprovalLevel, target.UsedByTeamID, teamAccess) {
			unapproved = append(unapproved, item)
		}
	}

	status := target.Status
	switch {
	case target.Status == "picked_up" || slices.ContainsFunc(moving, isCollected):
		// A picked-up booking is never sent back for approval, so it only
		// takes items that do not need any.
		if len(unapproved) > 0 {
			writeMergeItemsError(w, "merge_items_need_approval", unapproved)
			return
		}
		status = "picked_up"
	case target.Status == "rejected":
		status = "draft"
	case isApproved(target.Status) && len(unapproved) > 0:
		status = "submitted"
	}

	for _, itemID := range released {
		if err := txQ.RemoveBookingItem(ctx, db.RemoveBookingItemParams{
			ID: itemID, GroupID: claims.GroupID, BookingID: targetID,
		}); err != nil {
			fail(err)
			return
		}
	}
	if _, err := txQ.MoveBookingItems(ctx, db.MoveBookingItemsParams{
		SourceID: sourceID, TargetID: targetID, GroupID: claims.GroupID,
	}); err != nil {
		fail(err)
		return
	}
	updated, err := txQ.UpdateBookingStatus(ctx, db.UpdateBookingStatusParams{
		ID: targetID, GroupID: claims.GroupID, Status: status,
	})
	if err != nil {
		fail(err)
		return
	}
	for _, item := range moving {
		LogArticleEvent(ctx, txQ, claims, item.ArticleID, "booked", "Moved by merging bookings", map[string]string{
			"booking_id": formatUUID(targetID),
		})
	}

	const day = "2006-01-02"
	describe := func(b db.GetBookingRow) string {
		return "\"" + b.Title + "\" (" + b.StartDate.Time.Format(day) + " - " + b.EndDate.Time.Format(day) + ")"
	}
	count := strconv.Itoa(len(moving))
	txh.logBookingEvent(ctx, claims.GroupID, sourceID, claims.MemberID, "merged",
		"Slogs ihop med bokningen "+describe(target)+". "+count+" föremål flyttades dit och den här bokningen avbokades.",
		map[string]string{"to": formatUUID(targetID)})
	txh.logBookingEvent(ctx, claims.GroupID, targetID, claims.MemberID, "merged",
		"Bokningen "+describe(source)+" slogs ihop med den här. "+count+" föremål flyttades hit.",
		map[string]string{"from": formatUUID(sourceID)})
	if status == "picked_up" && target.Status != "picked_up" {
		txh.logBookingEvent(ctx, claims.GroupID, targetID, claims.MemberID, "pickup_started", "",
			map[string]string{"from": target.Status})
	}
	// A submitted booking is submitted again: a manager must not approve items
	// they have not been told about.
	needsApproval := status == "submitted"
	var changes notifications.BookingItemChanges
	if needsApproval {
		// The snapshot lets a later resubmission list what changed.
		all, err := txQ.ListBookingItems(ctx, db.ListBookingItemsParams{BookingID: targetID, GroupID: claims.GroupID})
		if err != nil {
			fail(err)
			return
		}
		previous, err := txQ.GetLatestSubmittedBookingEvent(ctx, db.GetLatestSubmittedBookingEventParams{
			BookingID: targetID, GroupID: claims.GroupID,
		})
		if err == nil {
			changes = diffBookingItems(previous.Metadata, all)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			fail(err)
			return
		}
		txh.logBookingEvent(ctx, claims.GroupID, targetID, claims.MemberID, "submitted",
			mergeNeedsApprovalMessage, bookingItemsSnapshotFor(all))
	}

	if err := tx.Commit(ctx); err != nil {
		fail(err)
		return
	}

	if needsApproval && h.Notifier != nil {
		b, n, gn, q, u := updated, h.Notifier, h.GChatNotifier, h.Q, h.BaseURL
		go notifications.SendBookingSubmitted(context.Background(), q, n, gn, b, notifications.Submission{
			NeedsApproval: true,
			Changes:       changes,
			ActorID:       claims.MemberID,
		}, u)
	}

	WriteJSON(w, http.StatusOK, map[string]any{"booking": updated, "items_moved": len(moving)})
}

// unavailableForMerge returns the items that cannot be held for the target's
// dates. An item already collected only has to be free of other bookings; its
// condition no longer decides anything.
func (h *BookingHandler) unavailableForMerge(ctx context.Context, target db.GetBookingRow, moving []db.ListBookingItemsRow) ([]db.ListBookingItemsRow, error) {
	available, err := h.Q.AvailableArticlesExcludingBooking(ctx, db.AvailableArticlesExcludingBookingParams{
		GroupID:          target.GroupID,
		ExcludeBookingID: target.ID,
		ExcludeOwnItems:  false,
		StartDate:        target.StartDate,
		EndDate:          target.EndDate,
	})
	if err != nil {
		return nil, err
	}
	reserved, err := h.Q.ReservedArticleIDs(ctx, db.ReservedArticleIDsParams{
		GroupID:          target.GroupID,
		ExcludeBookingID: target.ID,
		StartDate:        target.StartDate,
		EndDate:          target.EndDate,
	})
	if err != nil {
		return nil, err
	}
	free := make(map[pgtype.UUID]bool, len(available))
	for _, a := range available {
		free[a.ID] = true
	}
	taken := make(map[pgtype.UUID]bool, len(reserved))
	for _, id := range reserved {
		taken[id] = true
	}

	var unavailable []db.ListBookingItemsRow
	for _, item := range moving {
		ok := free[item.ArticleID]
		if isCollected(item) {
			ok = !taken[item.ArticleID]
		}
		if !ok {
			unavailable = append(unavailable, item)
		}
	}
	return unavailable, nil
}

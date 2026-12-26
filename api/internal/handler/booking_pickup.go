package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// A booking is picked_up exactly while something has been collected: the first
// collected item moves it there and clearing the last one moves it back.

// canCollect reports whether items of a booking in this status can be collected.
func canCollect(status string) bool {
	return status == "confirmed" || status == "approved" || status == "picked_up"
}

// duringPickup reports whether an item change comes from the pickup list of a
// booking where nothing is collected yet. Such a change does not reopen the
// booking as long as it needs no approval.
func duringPickup(r *http.Request, status string) bool {
	return r.URL.Query().Get("during_pickup") == "true" && (status == "confirmed" || status == "approved")
}

// anyNeedsApproval reports whether adding any of the articles would need
// approval for a booking owned by the given team.
func (h *BookingHandler) anyNeedsApproval(ctx context.Context, groupID string, teamID pgtype.UUID, articles []db.AvailableArticlesExcludingBookingRow) bool {
	teamAccess := h.resolveBookingAccess(ctx, groupID, teamID)
	return slices.ContainsFunc(articles, func(a db.AvailableArticlesExcludingBookingRow) bool {
		return needsApprovalForLevel(a.ApprovalLevel, teamID, teamAccess)
	})
}

var approvalRank = map[string]int{"none": 0, "low": 1, "high": 2}

// swapNeedsNoApproval reports whether an item can be swapped for the article at
// pickup without approval: it needs none, or it is another unit of the same
// product with no stricter level than the one it replaces.
func swapNeedsNoApproval(old db.ListBookingItemsRow, a db.AvailableArticlesExcludingBookingRow) bool {
	return a.ApprovalLevel == "none" ||
		(linkScopeKey(a.CommercialName, a.CommonName) == linkScopeKey(old.CommercialName, old.CommonName) &&
			approvalRank[a.ApprovalLevel] <= approvalRank[old.ApprovalLevel])
}

// startPickup moves a confirmed or approved booking to picked_up and records
// it. The previous status is kept on the event so that it can be restored.
func (h *BookingHandler) startPickup(ctx context.Context, claims auth.Claims, booking db.GetBookingRow, message string) error {
	if booking.Status == "picked_up" {
		return nil
	}
	if _, err := h.Q.UpdateBookingStatus(ctx, db.UpdateBookingStatusParams{
		ID: booking.ID, GroupID: claims.GroupID, Status: "picked_up",
	}); err != nil {
		return err
	}
	h.logBookingEvent(ctx, claims.GroupID, booking.ID, claims.MemberID, "pickup_started", message,
		map[string]string{"from": booking.Status})
	return nil
}

// revertEmptyPickup returns a picked_up booking with nothing collected to the
// status it had before the pickup and removes the entry about starting it.
// Items released by a finished pickup are reserved again where the article is
// still free, and removed otherwise. It must run under the assignment lock.
func (h *BookingHandler) revertEmptyPickup(ctx context.Context, claims auth.Claims, booking db.GetBookingRow) error {
	if booking.Status != "picked_up" {
		return nil
	}
	items, err := h.Q.ListBookingItems(ctx, db.ListBookingItemsParams{BookingID: booking.ID, GroupID: claims.GroupID})
	if err != nil {
		return err
	}
	if slices.ContainsFunc(items, isCollected) {
		return nil
	}

	status := "confirmed"
	event, err := h.Q.GetLatestPickupStartedEvent(ctx, db.GetLatestPickupStartedEventParams{
		BookingID: booking.ID, GroupID: claims.GroupID,
	})
	switch {
	case err == nil:
		var metadata struct {
			From string `json:"from"`
		}
		if json.Unmarshal(event.Metadata, &metadata) == nil && metadata.From == "approved" {
			status = metadata.From
		}
		if _, err := h.Q.DeleteBookingEvent(ctx, db.DeleteBookingEventParams{ID: event.ID, GroupID: claims.GroupID}); err != nil {
			return err
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}

	if err := h.reclaimReleasedItems(ctx, claims, booking, items); err != nil {
		return err
	}
	_, err = h.Q.UpdateBookingStatus(ctx, db.UpdateBookingStatusParams{
		ID: booking.ID, GroupID: claims.GroupID, Status: status,
	})
	return err
}

func (h *BookingHandler) reclaimReleasedItems(ctx context.Context, claims auth.Claims, booking db.GetBookingRow, items []db.ListBookingItemsRow) error {
	reserved, err := h.Q.ReservedArticleIDs(ctx, db.ReservedArticleIDsParams{
		GroupID:          claims.GroupID,
		ExcludeBookingID: booking.ID,
		StartDate:        booking.StartDate,
		EndDate:          booking.EndDate,
	})
	if err != nil {
		return err
	}
	taken := make(map[pgtype.UUID]bool, len(reserved))
	for _, id := range reserved {
		taken[id] = true
	}

	removed := 0
	for _, item := range items {
		if item.PickupStatus.String != "not_picked_up" {
			continue
		}
		if !taken[item.ArticleID] {
			err = h.Q.RestoreReleasedBookingItem(ctx, db.RestoreReleasedBookingItemParams{
				ID: item.ID, GroupID: claims.GroupID, BookingID: booking.ID,
			})
		} else {
			removed++
			err = h.Q.RemoveBookingItem(ctx, db.RemoveBookingItemParams{
				ID: item.ID, GroupID: claims.GroupID, BookingID: booking.ID,
			})
			LogArticleEvent(ctx, h.Q, claims, item.ArticleID, "unbooked", "Removed from booking", map[string]string{
				"booking_id": formatUUID(booking.ID),
			})
		}
		if err != nil {
			return err
		}
	}
	if removed > 0 {
		h.logItemsChangedEvent(ctx, claims.GroupID, booking.ID, claims.MemberID, 0, removed)
	}
	return nil
}

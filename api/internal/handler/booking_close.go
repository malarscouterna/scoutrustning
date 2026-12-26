package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"time"
	_ "time/tzdata" // the runtime image may have no timezone database

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// Closing registers afterwards what happened to a booking whose pickup was
// never recorded. Nothing is ever closed automatically.

const (
	closeNeverPickedUp      = "never_picked_up"
	closeReturnedUnrecorded = "returned_unrecorded"
)

var stockholm = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Stockholm")
	if err != nil {
		panic(err)
	}
	return loc
}()

// hasEnded reports whether the booking's end date is before today in Sweden.
func hasEnded(booking db.GetBookingRow, now time.Time) bool {
	const day = "2006-01-02"
	return booking.EndDate.Time.Format(day) < now.In(stockholm).Format(day)
}

// canClose reports whether nothing is recorded as collected and the booking is
// either past its end date or already marked as picked up.
func canClose(booking db.GetBookingRow, items []db.ListBookingItemsRow, now time.Time) bool {
	switch booking.Status {
	case "confirmed", "approved":
		return hasEnded(booking, now)
	case "picked_up":
		return !slices.ContainsFunc(items, isCollected)
	}
	return false
}

// CollectAll marks every remaining item of a booking as picked up. Once the
// booking has ended this registers a pickup afterwards, so no dated article
// history is written and unavailable articles are included.
func (h *BookingHandler) CollectAll(w http.ResponseWriter, r *http.Request) {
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
	if !canCollect(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking must be confirmed, approved or picked_up")
		return
	}

	fail := func(err error) {
		slog.Error("failed to collect all items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
	}
	late := hasEnded(booking, time.Now())
	collected, err := txh.Q.CollectAllBookingItems(r.Context(), db.CollectAllBookingItemsParams{
		BookingID: bookingID, GroupID: claims.GroupID, IncludeUnavailable: late,
	})
	if err != nil {
		fail(err)
		return
	}
	if len(collected) > 0 {
		message := ""
		if late {
			message = "Registrerat i efterhand: allt markerades som uthämtat."
		} else {
			for _, articleID := range collected {
				LogArticleEvent(r.Context(), txh.Q, claims, articleID, "picked_up", "Picked up", map[string]string{
					"booking_id": formatUUID(bookingID),
				})
			}
		}
		if err := txh.startPickup(r.Context(), claims, booking, message); err != nil {
			fail(err)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		fail(err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"collected": len(collected)})
}

// Close ends a booking that has nothing recorded as collected: either nothing
// was ever picked up (cancelled) or everything was picked up and returned
// (returned). No dated pickup or return history is written on the articles.
func (h *BookingHandler) Close(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Outcome string `json:"outcome"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Outcome != closeNeverPickedUp && req.Outcome != closeReturnedUnrecorded {
		WriteError(w, http.StatusBadRequest, "outcome must be never_picked_up or returned_unrecorded")
		return
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	// Closing as never picked up cancels the booking, which an edit share may not.
	if req.Outcome == closeNeverPickedUp && !txh.canManageBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	fail := func(err error) {
		slog.Error("failed to close booking", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
	}
	items, err := txh.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		fail(err)
		return
	}
	if !canClose(booking, items, time.Now()) {
		WriteError(w, http.StatusBadRequest, "booking_cannot_be_closed")
		return
	}

	status, eventType := "cancelled", "cancelled"
	message := "Stängd i efterhand: ingenting hämtades ut."
	if req.Outcome == closeReturnedUnrecorded {
		status, eventType = "returned", "return_finished"
		message = "Registrerat i efterhand: utrustningen hämtades och lämnades tillbaka utan att det noterades."
		if err := txh.Q.ReturnAllBookingItems(r.Context(), db.ReturnAllBookingItemsParams{
			BookingID: bookingID, GroupID: claims.GroupID,
		}); err != nil {
			fail(err)
			return
		}
	}
	updated, err := txh.Q.UpdateBookingStatus(r.Context(), db.UpdateBookingStatusParams{
		ID: bookingID, GroupID: claims.GroupID, Status: status,
	})
	if err != nil {
		fail(err)
		return
	}
	txh.logBookingEvent(r.Context(), claims.GroupID, bookingID, claims.MemberID, eventType, message,
		map[string]any{"from": booking.Status, "after_the_fact": true})
	if err := tx.Commit(r.Context()); err != nil {
		fail(err)
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

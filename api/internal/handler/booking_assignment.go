package handler

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// Every path that assigns an article to a booking (adding items, applying a
// package, copying, and swapping: at pickup, on a date change, for a delayed or
// broken item, nightly and on archive) checks availability and writes in one
// transaction that holds the group's assignment lock, so two of them can never
// hand out the same article.
//
// Code holding the lock must only query through that transaction. Asking the
// pool for a second connection while others hold theirs waiting for the lock
// can exhaust the pool and stall all of them.

// beginAssignment starts a transaction holding the group's assignment lock and
// returns queries bound to it. The caller commits or rolls back.
func beginAssignment(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, groupID string) (pgx.Tx, *db.Queries, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	txQ := q.WithTx(tx)
	if err := txQ.LockGroupForAssignment(ctx, groupID); err != nil {
		tx.Rollback(ctx) //nolint:errcheck
		return nil, nil, err
	}
	return tx, txQ, nil
}

// bound returns a copy of the handler whose queries, including permission
// lookups, run through q, so the shared booking helpers can be used inside a
// transaction.
func (h *BookingHandler) bound(q *db.Queries) *BookingHandler {
	txh := *h
	txh.Q = q
	txh.Perms = NewPermissionCache(q)
	return &txh
}

// lockBookingForAssignment starts an assignment transaction and re-reads the
// booking inside it, since it may have changed while waiting for the lock. The
// caller checks the status again, uses the returned handler for everything
// until the commit and defers the rollback. On failure the response has been
// written and ok is false.
func (h *BookingHandler) lockBookingForAssignment(w http.ResponseWriter, r *http.Request, claims auth.Claims, bookingID pgtype.UUID) (*BookingHandler, pgx.Tx, db.GetBookingRow, bool) {
	var booking db.GetBookingRow
	tx, txQ, err := beginAssignment(r.Context(), h.Pool, h.Q, claims.GroupID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update booking")
		return nil, nil, booking, false
	}
	txh := h.bound(txQ)
	booking, err = txQ.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		tx.Rollback(r.Context()) //nolint:errcheck
		WriteError(w, http.StatusNotFound, "booking not found")
		return nil, nil, booking, false
	}
	if !txh.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		tx.Rollback(r.Context()) //nolint:errcheck
		WriteError(w, http.StatusForbidden, "forbidden")
		return nil, nil, booking, false
	}
	return txh, tx, booking, true
}

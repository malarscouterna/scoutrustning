package handler

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// ArchiveExpiredBookings cancels every booking past its group's auto-archive
// deadline (draft-with-items or rejected-awaiting-resubmission, per
// docs/implementation/pre-release.md "Booking auto-archive setting"), releasing their items
// and recording the archival in the booking's event thread rather than
// deleting the row - unlike a manual Cancel of a draft, so the history stays
// visible for anyone who had the booking open.
func ArchiveExpiredBookings(ctx context.Context, pool *pgxpool.Pool, q *db.Queries) (int, error) {
	bookings, err := q.GetBookingsPastArchiveDeadline(ctx, pgtype.UUID{})
	if err != nil {
		return 0, err
	}
	archived := 0
	for _, b := range bookings {
		ok, err := archiveBooking(ctx, pool, q, b.GroupID, b.ID)
		if err != nil {
			slog.Error("auto-archive: failed to cancel booking", "booking_id", b.ID, "error", err)
			continue
		}
		if ok {
			archived++
		}
	}
	return archived, nil
}

// archiveBooking cancels one booking, unless it was edited, reopened, submitted
// or merged into since the job listed it.
func archiveBooking(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, groupID string, bookingID pgtype.UUID) (bool, error) {
	tx, txQ, err := beginAssignment(ctx, pool, q, groupID)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	current, err := txQ.GetBookingsPastArchiveDeadline(ctx, bookingID)
	if err != nil || len(current) == 0 {
		return false, err
	}
	b := current[0]
	if _, err := txQ.UpdateBookingStatus(ctx, db.UpdateBookingStatusParams{
		ID: b.ID, GroupID: b.GroupID, Status: "cancelled",
	}); err != nil {
		return false, err
	}
	message := "Arkiverades automatiskt efter för lång inaktivitet - föremålen är inte längre reserverade åt er. Kopiera bokningen om utrustningen fortfarande behövs."
	if b.Status == "rejected" {
		message = "Arkiverades automatiskt - inte återinskickad i tid, föremålen är inte längre reserverade åt er. Kopiera bokningen om utrustningen fortfarande behövs."
	}
	if _, err := txQ.CreateBookingEvent(ctx, db.CreateBookingEventParams{
		GroupID:   b.GroupID,
		BookingID: b.ID,
		ActorID:   b.CreatedBy,
		EventType: "auto_archived",
		Message:   message,
		Metadata:  []byte("{}"),
	}); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

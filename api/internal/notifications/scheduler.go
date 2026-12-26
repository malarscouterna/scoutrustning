package notifications

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// StartScheduler launches the daily notification scheduler in a background goroutine.
// It fires at NOTIFICATION_REMINDER_TIME (default "08:00") in the server's local timezone.
func StartScheduler(q *db.Queries, n, gn Notifier, baseURL string) {
	go runScheduler(q, n, gn, baseURL)
}

func runScheduler(q *db.Queries, n, gn Notifier, baseURL string) {
	hour, minute := parseReminderTime(os.Getenv("NOTIFICATION_REMINDER_TIME"))

	for {
		now := time.Now()
		next := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
		if !next.After(now) {
			next = next.Add(24 * time.Hour)
		}
		time.Sleep(time.Until(next))

		today := pgtype.Date{Time: time.Now(), Valid: true}
		ctx := context.Background()
		slog.Info("running scheduled notifications", "date", today.Time.Format("2006-01-02"))
		SendReminders(ctx, q, n, gn, today, baseURL)
		SendOverdueAlerts(ctx, q, n, gn, today, baseURL)
	}
}

func parseReminderTime(s string) (hour, minute int) {
	parts := strings.SplitN(s, ":", 2)
	if len(parts) == 2 {
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		if err1 == nil && err2 == nil && h >= 0 && h < 24 && m >= 0 && m < 60 {
			return h, m
		}
	}
	return 8, 0
}

// SendReminders sends booking_reminder to the shared channels, creator and team
// members of bookings starting on date.Time + 1 day (i.e., date is "today",
// bookings start "tomorrow").
func SendReminders(ctx context.Context, q *db.Queries, n, gn Notifier, today pgtype.Date, baseURL string) {
	tomorrow := pgtype.Date{Time: today.Time.AddDate(0, 0, 1), Valid: true}
	bookings, err := q.GetAllBookingsStartingOn(ctx, tomorrow)
	if err != nil {
		slog.Error("scheduler: GetAllBookingsStartingOn failed", "error", err)
		return
	}
	for _, b := range bookings {
		booking := db.Booking{
			ID: b.ID, GroupID: b.GroupID, CreatedBy: b.CreatedBy,
			UsedByTeamID: b.UsedByTeamID, StartDate: b.StartDate, EndDate: b.EndDate,
			Status: "confirmed",
		}
		msg, texts := bookingBuilders(ctx, q, booking, EventBookingReminder, baseURL)
		a := teamAudience(ctx, q, booking, EventBookingReminder, msg, texts)
		a.once = true
		bookingDelivery(q, n, gn, booking).send(ctx, a)
	}
}

// SendOverdueAlerts sends booking_overdue once per (booking, user or shared
// channel) for picked_up bookings whose end_date is before today, to the booking
// team and the managers. Uses notification_log to prevent duplicates.
func SendOverdueAlerts(ctx context.Context, q *db.Queries, n, gn Notifier, today pgtype.Date, baseURL string) {
	bookings, err := q.GetAllOverdueBookings(ctx, today)
	if err != nil {
		slog.Error("scheduler: GetAllOverdueBookings failed", "error", err)
		return
	}
	for _, b := range bookings {
		sendOverdueForBooking(ctx, q, n, gn, b, baseURL)
	}
}

// SendArchiveWarnings sends a one-time booking_archive_warning - to the team's broadcast
// channels (Gruppkanal email/GChat) plus a personal email to the creator and team members -
// for any draft-with-items or rejected-awaiting-resubmission booking whose auto-archive
// deadline (docs/implementation/pre-release.md "Booking auto-archive setting") falls within the next 24
// hours. Deduped via notification_log like reminders/overdue alerts, once per deadline: a
// booking whose countdown started over is warned again.
func SendArchiveWarnings(ctx context.Context, q *db.Queries, n, gn Notifier, baseURL string) {
	bookings, err := q.GetBookingsNearingArchive(ctx)
	if err != nil {
		slog.Error("scheduler: GetBookingsNearingArchive failed", "error", err)
		return
	}
	for _, b := range bookings {
		sendArchiveWarningForBooking(ctx, q, n, gn, b, baseURL)
	}
}

func sendArchiveWarningForBooking(ctx context.Context, q *db.Queries, n, gn Notifier, row db.GetBookingsNearingArchiveRow, baseURL string) {
	b := db.Booking{
		ID: row.ID, GroupID: row.GroupID, CreatedBy: row.CreatedBy,
		UsedByTeamID: row.UsedByTeamID, StartDate: row.StartDate, EndDate: row.EndDate,
		Status: row.Status, Title: row.Title,
	}
	msg, texts := bookingBuilders(ctx, q, b, EventBookingArchiveWarning, baseURL,
		func(d *BookingEmailData) { d.ArchiveDeadline = row.ArchiveDeadline })
	a := teamAudience(ctx, q, b, EventBookingArchiveWarning, msg, texts)
	a.once = true
	a.onceSince = row.CountdownStart
	bookingDelivery(q, n, gn, b).send(ctx, a)
}

func sendOverdueForBooking(ctx context.Context, q *db.Queries, n, gn Notifier, b db.GetAllOverdueBookingsRow, baseURL string) {
	booking := db.Booking{
		ID: b.ID, GroupID: b.GroupID, CreatedBy: b.CreatedBy,
		UsedByTeamID: b.UsedByTeamID, StartDate: b.StartDate, EndDate: b.EndDate,
		Status: "picked_up",
	}
	msg, texts := bookingBuilders(ctx, q, booking, EventBookingOverdue, baseURL)
	a := teamAudience(ctx, q, booking, EventBookingOverdue, msg, texts)
	a.teams = append(a.teams, managerTeamIDs(ctx, q, b.GroupID)...)
	a.recipients = dedup(append(a.recipients, groupManagers(ctx, q, b.GroupID)...))
	a.once = true
	bookingDelivery(q, n, gn, booking).send(ctx, a)
}

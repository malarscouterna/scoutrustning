package tests

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

// Shared channels only replace personal email for people who are in the team
// that owns the channel.
func TestNotificationAudience(t *testing.T) {
	ctx := context.Background()

	t.Run("manager mail is suppressed by the manager team's channel, not the booking team's", func(t *testing.T) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.mgrTeamID, "", "spaces/MGR", []string{"gchat"})
		n, gn := &notifications.CapturingNotifier{}, &notifications.CapturingNotifier{}

		b := d.newBooking(t)
		b.UsedByTeamID = pgtype.UUID{} // personal booking
		notifications.SendBookingSubmitted(ctx, d.q, n, gn, b, notifications.Submission{NeedsApproval: true}, "http://localhost")

		if containsEmail(n.Messages(), "manager@test.example") {
			t.Errorf("manager should not get personal mail, got %v", recipientEmails(n.Messages()))
		}
		if !containsEmail(gn.Messages(), "spaces/MGR") {
			t.Errorf("expected chat post to manager space, got %v", recipientEmails(gn.Messages()))
		}
	})

	t.Run("every manager team gets the broadcast, a shared space only once", func(t *testing.T) {
		d := setupDispatchEnv(t)
		var otherID pgtype.UUID
		if err := d.env.Pool.QueryRow(ctx, `SELECT id FROM teams WHERE group_id = '766' AND name = 'IT-gruppen'`).Scan(&otherID); err != nil {
			t.Fatal(err)
		}
		d.setTeamNotifSettings(t, d.mgrTeamID, "a@test.example", "spaces/SAME", []string{"email", "gchat"})
		d.setTeamNotifSettings(t, otherID, "b@test.example", "spaces/SAME", []string{"email", "gchat"})
		n, gn := &notifications.CapturingNotifier{}, &notifications.CapturingNotifier{}

		notifications.SendIssueCreated(ctx, d.q, n, gn, d.newIssue(t), "http://localhost")

		if !containsEmail(n.Messages(), "a@test.example") || !containsEmail(n.Messages(), "b@test.example") {
			t.Errorf("expected both manager mailboxes, got %v", recipientEmails(n.Messages()))
		}
		if got := len(gn.Messages()); got != 2 { // opener + detail
			t.Errorf("expected one post to the shared space, got %d messages", got)
		}
	})

	t.Run("reporter outside the manager team still hears about comments", func(t *testing.T) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.mgrTeamID, "a@test.example", "", []string{"email"})
		n := &notifications.CapturingNotifier{}

		notifications.SendIssueCommented(ctx, d.q, n, notifications.NoopNotifier{}, d.newIssue(t), "http://localhost")

		if !containsEmail(n.Messages(), "user@test.example") {
			t.Errorf("expected personal mail to reporter, got %v", recipientEmails(n.Messages()))
		}
	})

	t.Run("a disabled shared channel event does not suppress personal mail", func(t *testing.T) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.unitTeamID, "unit@test.example", "", []string{"email"})
		if _, err := d.env.Pool.Exec(ctx, `UPDATE teams SET notification_prefs = '{"booking_confirmed":{"gruppkanal":false}}' WHERE id = $1`, d.unitTeamID); err != nil {
			t.Fatal(err)
		}
		n := &notifications.CapturingNotifier{}

		notifications.SendBookingSubmitted(ctx, d.q, n, notifications.NoopNotifier{}, d.newBooking(t), notifications.Submission{}, "http://localhost")

		if !containsEmail(n.Messages(), "user@test.example") {
			t.Errorf("expected personal mail, got %v", recipientEmails(n.Messages()))
		}
	})

	t.Run("reminders and overdue alerts reach shared channels once", func(t *testing.T) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.unitTeamID, "", "spaces/UNIT", []string{"gchat"})
		d.setTeamNotifSettings(t, d.mgrTeamID, "", "spaces/MGR", []string{"gchat"})
		n, gn := &notifications.CapturingNotifier{}, &notifications.CapturingNotifier{}
		today := pgtype.Date{Time: time.Now(), Valid: true}

		b := d.newBooking(t)
		if _, err := d.env.Pool.Exec(ctx, `UPDATE bookings SET status = 'picked_up', end_date = CURRENT_DATE - 1, start_date = CURRENT_DATE - 3 WHERE id = $1`, b.ID); err != nil {
			t.Fatal(err)
		}
		notifications.SendOverdueAlerts(ctx, d.q, n, gn, today, "http://localhost")

		if !containsEmail(gn.Messages(), "spaces/UNIT") || !containsEmail(gn.Messages(), "spaces/MGR") {
			t.Errorf("expected overdue posts to both spaces, got %v", recipientEmails(gn.Messages()))
		}
		if len(n.Messages()) != 0 {
			t.Errorf("expected no personal mail, got %v", recipientEmails(n.Messages()))
		}
		gn.Reset()
		notifications.SendOverdueAlerts(ctx, d.q, n, gn, today, "http://localhost")
		if len(gn.Messages())+len(n.Messages()) != 0 {
			t.Errorf("second run must be silent")
		}

		if _, err := d.env.Pool.Exec(ctx, `UPDATE bookings SET status = 'confirmed', start_date = CURRENT_DATE + 1, end_date = CURRENT_DATE + 2 WHERE id = $1`, b.ID); err != nil {
			t.Fatal(err)
		}
		notifications.SendReminders(ctx, d.q, n, gn, today, "http://localhost")
		if !containsEmail(gn.Messages(), "spaces/UNIT") {
			t.Errorf("expected reminder post, got %v", recipientEmails(gn.Messages()))
		}
	})
}

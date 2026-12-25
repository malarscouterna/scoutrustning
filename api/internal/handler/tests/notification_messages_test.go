package tests

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

func chatText(msgs []notifications.Message, space string) string {
	var b strings.Builder
	for _, m := range msgs {
		if m.To == space {
			b.WriteString(m.Subject + "\n")
		}
	}
	return b.String()
}

func TestNotificationMessages(t *testing.T) {
	ctx := context.Background()
	changes := notifications.BookingItemChanges{Added: []notifications.ItemChange{{CommercialName: "Vattendunk", Count: 2}}}
	setup := func(t *testing.T) (*dispatchEnv, *notifications.CapturingNotifier, *notifications.CapturingNotifier) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.unitTeamID, "", "spaces/UNIT", []string{"gchat"})
		d.setTeamNotifSettings(t, d.mgrTeamID, "", "spaces/MGR", []string{"gchat"})
		return d, &notifications.CapturingNotifier{}, &notifications.CapturingNotifier{}
	}

	t.Run("auto-confirmed resubmit sends one change message per space", func(t *testing.T) {
		d, n, gn := setup(t)
		notifications.SendBookingSubmitted(ctx, d.q, n, gn, d.newBooking(t), notifications.Submission{Changes: changes, ActorID: d.reporterID}, "http://localhost")

		for _, space := range []string{"spaces/UNIT", "spaces/MGR"} {
			text := chatText(gn.Messages(), space)
			if strings.Count(text, "<http") != 1 || !strings.Contains(text, "uppdaterad") || !strings.Contains(text, "Vattendunk ×2") {
				t.Errorf("%s: expected a single change message, got:\n%s", space, text)
			}
		}
	})

	t.Run("approval is announced in the manager thread with approver and reason", func(t *testing.T) {
		d, n, gn := setup(t)
		b := d.newBooking(t)
		notifications.SendBookingSubmitted(ctx, d.q, n, gn, b, notifications.Submission{NeedsApproval: true, ActorID: d.reporterID, Message: "snälla"}, "http://localhost")
		if text := chatText(gn.Messages(), "spaces/MGR"); !strings.Contains(text, "snälla") {
			t.Errorf("expected submit message in manager post, got:\n%s", text)
		}
		gn.Reset()

		notifications.SendBookingApproved(ctx, d.q, n, gn, b, d.managerID, "lycka till", "http://localhost")
		for _, space := range []string{"spaces/UNIT", "spaces/MGR"} {
			text := chatText(gn.Messages(), space)
			if !strings.Contains(text, "Godkänd av Test Manager") || !strings.Contains(text, "lycka till") {
				t.Errorf("%s: expected approval, got:\n%s", space, text)
			}
		}
	})

	t.Run("no outcome in a manager space that has no thread", func(t *testing.T) {
		d, n, gn := setup(t)
		notifications.SendBookingCancelled(ctx, d.q, n, gn, d.newBooking(t), d.reporterID, "http://localhost")
		if text := chatText(gn.Messages(), "spaces/MGR"); text != "" {
			t.Errorf("expected nothing in manager space, got:\n%s", text)
		}
	})

	t.Run("comments reach managers only while approval is pending", func(t *testing.T) {
		d, n, gn := setup(t)
		b := d.newBooking(t)
		notifications.SendBookingCommented(ctx, d.q, n, gn, b, d.reporterID, "hej", "http://localhost")
		if chatText(gn.Messages(), "spaces/MGR") != "" || !strings.Contains(chatText(gn.Messages(), "spaces/UNIT"), "hej") {
			t.Errorf("confirmed booking: expected team only, got %v", recipientEmails(gn.Messages()))
		}
		gn.Reset()
		b.Status = "submitted"
		notifications.SendBookingCommented(ctx, d.q, n, gn, b, d.reporterID, "hallå", "http://localhost")
		if !strings.Contains(chatText(gn.Messages(), "spaces/MGR"), "hallå") {
			t.Errorf("pending booking: expected managers too, got %v", recipientEmails(gn.Messages()))
		}
	})

	t.Run("personal booking shows the booker and the author gets no mail", func(t *testing.T) {
		d, n, gn := setup(t)
		b := d.newBooking(t)
		b.UsedByTeamID = pgtype.UUID{}
		notifications.SendBookingSubmitted(ctx, d.q, n, gn, b, notifications.Submission{NeedsApproval: true}, "http://localhost")
		if text := chatText(gn.Messages(), "spaces/MGR"); !strings.Contains(text, "Bokning för Test User") {
			t.Errorf("expected booker name, got:\n%s", text)
		}
		n.Reset()
		notifications.SendBookingCommented(ctx, d.q, n, gn, b, d.reporterID, "hej", "http://localhost")
		if containsEmail(n.Messages(), "user@test.example") {
			t.Errorf("author must not be mailed")
		}
	})
}

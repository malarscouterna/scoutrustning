package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/i18n"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// slowNotifier stands in for a chat API that takes a while to answer.
type slowNotifier struct {
	*notifications.CapturingNotifier
}

func (s slowNotifier) Send(ctx context.Context, m notifications.Message) error {
	time.Sleep(150 * time.Millisecond)
	return s.CapturingNotifier.Send(ctx, m)
}

func mailTo(msgs []notifications.Message, addr string) (out []notifications.Message) {
	for _, m := range msgs {
		if m.To == addr {
			out = append(out, m)
		}
	}
	return out
}

func TestNotificationOutcomes(t *testing.T) {
	ctx := context.Background()
	const mgr, user = "manager@test.example", "user@test.example"
	noop := notifications.NoopNotifier{}

	request := func(t *testing.T, d *dispatchEnv, n, gn notifications.Notifier) db.Booking {
		t.Helper()
		b := d.newBooking(t)
		b.Status = "submitted"
		notifications.SendBookingSubmitted(ctx, d.q, n, gn, b, notifications.Submission{
			NeedsApproval: true, ActorID: d.reporterID, Message: "snälla",
		}, "http://localhost")
		return b
	}

	for name, tc := range map[string]struct {
		send    func(d *dispatchEnv, n, gn notifications.Notifier, b db.Booking)
		subject string
		text    string
	}{
		"rejection": {func(d *dispatchEnv, n, gn notifications.Notifier, b db.Booking) {
			notifications.SendBookingRejected(ctx, d.q, n, gn, b, d.managerID+"-other", "för sent", "http://localhost")
		}, "email_subject_booking_outcome_rejected", "för sent"},
		"cancellation": {func(d *dispatchEnv, n, gn notifications.Notifier, b db.Booking) {
			notifications.SendBookingCancelled(ctx, d.q, n, gn, b, d.reporterID, "http://localhost")
		}, "email_subject_booking_outcome_cancelled", "Avbokad av Test User"},
	} {
		t.Run(name+" reaches managers by mail with manager wording", func(t *testing.T) {
			d := setupDispatchEnv(t)
			n := &notifications.CapturingNotifier{}
			b := request(t, d, n, noop)
			if m := mailTo(n.Messages(), mgr); len(m) != 1 || !strings.Contains(m[0].TextBody, "snälla") {
				t.Fatalf("expected the request with its message, got %+v", m)
			}
			n.Reset()

			tc.send(d, n, noop, b)

			m := mailTo(n.Messages(), mgr)
			if len(m) != 1 || !strings.Contains(m[0].Subject, i18n.T("sv", tc.subject)) || !strings.Contains(m[0].TextBody, tc.text) {
				t.Fatalf("expected manager outcome mail, got %+v", m)
			}
			if strings.Contains(m[0].Subject+m[0].TextBody, "Din bokning") {
				t.Errorf("manager mail uses the booker's wording: %s", m[0].TextBody)
			}
		})

		t.Run(name+" is posted in the manager thread", func(t *testing.T) {
			d := setupDispatchEnv(t)
			d.setTeamNotifSettings(t, d.mgrTeamID, "mgr-team@test.example", "spaces/MGR", []string{"email", "gchat"})
			n, gn := &notifications.CapturingNotifier{}, &notifications.CapturingNotifier{}
			b := request(t, d, n, gn)
			n.Reset()
			gn.Reset()

			tc.send(d, n, gn, b)

			if text := chatText(gn.Messages(), "spaces/MGR"); !strings.Contains(text, tc.text) {
				t.Errorf("expected outcome in chat, got:\n%s", text)
			}
			if m := mailTo(n.Messages(), "mgr-team@test.example"); len(m) != 1 || !strings.Contains(m[0].Subject, i18n.T("sv", tc.subject)) || m[0].InReplyTo == "" {
				t.Errorf("expected threaded outcome to the shared mailbox, got %+v", m)
			}
		})
	}

	t.Run("the actor and a manager who opted out get no outcome mail", func(t *testing.T) {
		d := setupDispatchEnv(t)
		n := &notifications.CapturingNotifier{}
		b := request(t, d, n, noop)
		n.Reset()
		notifications.SendBookingApproved(ctx, d.q, n, noop, b, d.managerID, "", "http://localhost")
		if m := mailTo(n.Messages(), mgr); len(m) != 0 {
			t.Errorf("the approver must not be mailed, got %+v", m)
		}
		if _, err := d.env.Pool.Exec(ctx, `UPDATE users SET notification_prefs = '{"booking_needs_approval":{"personal_email_policy":"never"}}' WHERE id = $1`, d.managerID); err != nil {
			t.Fatal(err)
		}
		notifications.SendBookingCancelled(ctx, d.q, n, noop, b, d.reporterID, "http://localhost")
		if m := mailTo(n.Messages(), mgr); len(m) != 0 {
			t.Errorf("expected opt-out to be respected, got %+v", m)
		}
	})

	t.Run("a thread is closed even with the request toggle off", func(t *testing.T) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.mgrTeamID, "", "spaces/MGR", []string{"gchat"})
		if _, err := d.env.Pool.Exec(ctx, `UPDATE teams SET notification_prefs = '{"booking_needs_approval":{"gruppkanal":false}}' WHERE id = $1`, d.mgrTeamID); err != nil {
			t.Fatal(err)
		}
		n, gn := &notifications.CapturingNotifier{}, &notifications.CapturingNotifier{}
		b := d.newBooking(t)
		notifications.SendBookingSubmitted(ctx, d.q, n, gn, b, notifications.Submission{ActorID: d.reporterID}, "http://localhost")
		gn.Reset()
		notifications.SendBookingCancelled(ctx, d.q, n, gn, b, d.reporterID, "http://localhost")
		if !strings.Contains(chatText(gn.Messages(), "spaces/MGR"), "Avbokad av") {
			t.Errorf("expected follow-up, got %v", recipientEmails(gn.Messages()))
		}
	})

	t.Run("approval right after submit still follows up", func(t *testing.T) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.mgrTeamID, "", "spaces/MGR", []string{"gchat"})
		n := &notifications.CapturingNotifier{}
		gn := slowNotifier{&notifications.CapturingNotifier{}}
		b := d.newBooking(t)
		done := make(chan struct{})
		go func() {
			defer close(done)
			notifications.SendBookingSubmitted(ctx, d.q, n, gn, b, notifications.Submission{NeedsApproval: true, ActorID: d.reporterID}, "http://localhost")
		}()
		time.Sleep(50 * time.Millisecond)
		notifications.SendBookingApproved(ctx, d.q, n, gn, b, d.managerID, "", "http://localhost")
		<-done
		if !strings.Contains(chatText(gn.Messages(), "spaces/MGR"), "Godkänd av Test Manager") {
			t.Errorf("expected follow-up, got %v", gn.Messages())
		}
	})

	t.Run("comments are mailed with text and the booker's name", func(t *testing.T) {
		d := setupDispatchEnv(t)
		n := &notifications.CapturingNotifier{}
		b := d.newBooking(t)
		b.UsedByTeamID.Valid = false
		b.Status = "submitted"
		notifications.SendBookingCommented(ctx, d.q, n, noop, b, d.reporterID, "kan vi få den tidigare?", "http://localhost")
		m := mailTo(n.Messages(), mgr)
		if len(m) != 1 || !strings.HasPrefix(m[0].Subject, "Test User: ") ||
			!strings.Contains(m[0].TextBody, "Kommentar från Test User") || !strings.Contains(m[0].Body, "kan vi få den tidigare?") {
			t.Fatalf("expected comment mail to the manager, got %+v", m)
		}
		if len(mailTo(n.Messages(), user)) != 0 {
			t.Error("author must not be mailed")
		}
	})

	t.Run("HTTP actions pass actor and reason on", func(t *testing.T) {
		env := testutil.SetupTestEnv(t)
		notifier := &notifications.CapturingNotifier{}
		mountNotifRoutes(env, notifier)
		manager, leader := env.ClientAs("manager-equipment"), env.ClientAs("leader-yggdrasil")
		createTestArticle(t, manager, "UtfallTält")
		teamID := getTeamID(t, leader, "Yggdrasil")
		if _, err := env.Pool.Exec(ctx, `UPDATE teams SET notification_email = 'mgr-team@test.example', gruppkanal_channels = '{email}' WHERE group_id = '766' AND name = 'Utrustningsgruppen'`); err != nil {
			t.Fatal(err)
		}

		post := func(c *testutil.TestClient, path string, body any, status int) []byte {
			t.Helper()
			raw, _ := json.Marshal(body)
			resp, err := c.Post(path, bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			return expectStatus(t, resp, status)
		}
		day := 0
		submitted := func() string {
			day += 10
			var booking map[string]any
			json.Unmarshal(post(leader, "/api/v1/bookings", map[string]any{
				"start_date": fmt.Sprintf(yearAfter+"-01-%02d", day), "end_date": fmt.Sprintf(yearAfter+"-01-%02d", day+1),
				"title": "Utfall", "used_by_team_id": teamID,
			}, http.StatusCreated), &booking)
			path := "/api/v1/bookings/" + booking["id"].(string)
			post(leader, path+"/items", map[string]any{"commercial_name": "UtfallTält", "quantity": 1}, http.StatusCreated)
			post(leader, path+"/submit", map[string]any{"force_approval": true, "message": "inskickad-text"}, http.StatusOK)
			waitForMessage(t, notifier, func(m notifications.Message) bool { return strings.Contains(m.TextBody, "inskickad-text") })
			return path
		}
		// expect waits for a mail to the shared mailbox saying who did what and why.
		expect := func(headingKey, memberID, reason string) {
			t.Helper()
			var name string
			if err := env.Pool.QueryRow(ctx, `SELECT name FROM users WHERE group_id = '766' AND id = $1`, memberID).Scan(&name); err != nil {
				t.Fatal(err)
			}
			heading := strings.ReplaceAll(i18n.T("sv", headingKey), "{name}", name)
			waitForMessage(t, notifier, func(m notifications.Message) bool {
				return m.To == "mgr-team@test.example" && strings.Contains(m.TextBody, heading) && strings.Contains(m.TextBody, reason)
			})
		}
		const managerID, leaderID = "3000002", "3000005"

		path := submitted()
		expect("notif_note_submitted", leaderID, "inskickad-text")
		post(leader, path+"/events", map[string]any{"message": "kommentar-text"}, http.StatusCreated)
		expect("notif_note_comment", leaderID, "kommentar-text")
		post(manager, path+"/approve", map[string]any{"message": "godkänd-text"}, http.StatusOK)
		expect("notif_note_approved", managerID, "godkänd-text")

		path = submitted()
		post(manager, path+"/reject", map[string]any{"message": "nekad-text"}, http.StatusOK)
		expect("notif_note_rejected", managerID, "nekad-text")

		path = submitted()
		post(leader, path+"/cancel", map[string]any{}, http.StatusOK)
		expect("notif_note_cancelled", leaderID, "")
	})
}

func TestLinkingSpaceEnablesChatChannel(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountGChatRoutes(env, newGChatHandler(env))
	manager := env.ClientAs("manager-equipment")
	expectStatus(t, uploadKey(t, manager), http.StatusOK)
	teamID := getTeamID(t, manager, "Yggdrasil")

	resp, err := manager.Put("/api/v1/teams/"+teamID+"/gchat-space", strings.NewReader(`{"gchat_space_id":"spaces/AAA111"}`))
	if err != nil {
		t.Fatal(err)
	}
	expectStatus(t, resp, http.StatusNoContent)

	var channels []string
	if err := env.Pool.QueryRow(context.Background(), `SELECT gruppkanal_channels FROM teams WHERE group_id = '766' AND id = $1`, teamID).Scan(&channels); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(channels, "gchat") {
		t.Errorf("expected gchat to be enabled, got %v", channels)
	}
}

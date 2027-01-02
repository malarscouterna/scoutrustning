package tests

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/crypto"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

// failingNotifier rejects every send.
type failingNotifier struct{}

func (failingNotifier) Send(context.Context, notifications.Message) error {
	return errors.New("down")
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNotificationDelivery(t *testing.T) {
	ctx := context.Background()
	today := pgtype.Date{Time: time.Now(), Valid: true}

	t.Run("a failed shared send falls back to personal mail", func(t *testing.T) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.mgrTeamID, "", "spaces/MGR", []string{"gchat"})
		n := &notifications.CapturingNotifier{}

		notifications.SendIssueCreated(ctx, d.q, n, failingNotifier{}, d.newIssue(t), "http://localhost")

		if !containsEmail(n.Messages(), "manager@test.example") {
			t.Errorf("expected fallback mail, got %v", recipientEmails(n.Messages()))
		}
	})

	overdue := func(t *testing.T, d *dispatchEnv) {
		t.Helper()
		b := d.newBooking(t)
		if _, err := d.env.Pool.Exec(ctx, `UPDATE bookings SET status = 'picked_up', start_date = CURRENT_DATE - 3, end_date = CURRENT_DATE - 1 WHERE id = $1`, b.ID); err != nil {
			t.Fatal(err)
		}
	}
	setTeamPolicy := func(t *testing.T, d *dispatchEnv, teamID pgtype.UUID, policy string) {
		t.Helper()
		if _, err := d.env.Pool.Exec(ctx, `UPDATE teams SET notification_prefs = jsonb_build_object('booking_overdue', jsonb_build_object('personal_email_policy', $2::text)) WHERE id = $1`, teamID, policy); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("team default always mails despite a shared channel", func(t *testing.T) {
		d := setupDispatchEnv(t)
		d.setTeamNotifSettings(t, d.unitTeamID, "unit@test.example", "", []string{"email"})
		setTeamPolicy(t, d, d.unitTeamID, "always")
		n := &notifications.CapturingNotifier{}
		overdue(t, d)
		notifications.SendOverdueAlerts(ctx, d.q, n, notifications.NoopNotifier{}, today, "http://localhost")
		if !containsEmail(n.Messages(), "user@test.example") {
			t.Errorf("expected personal mail, got %v", recipientEmails(n.Messages()))
		}
	})

	t.Run("a booking team's never does not mute a manager", func(t *testing.T) {
		d := setupDispatchEnv(t)
		if _, err := d.env.Pool.Exec(ctx, `UPDATE users SET team_ids = ARRAY[$1::uuid, $2::uuid], role_team_ids = ARRAY[$1::uuid, $2::uuid] WHERE id = $3`, d.mgrTeamID, d.unitTeamID, d.managerID); err != nil {
			t.Fatal(err)
		}
		setTeamPolicy(t, d, d.unitTeamID, "never")
		n := &notifications.CapturingNotifier{}
		overdue(t, d)
		notifications.SendOverdueAlerts(ctx, d.q, n, notifications.NoopNotifier{}, today, "http://localhost")
		if !containsEmail(n.Messages(), "manager@test.example") {
			t.Errorf("expected manager mail, got %v", recipientEmails(n.Messages()))
		}
		if containsEmail(n.Messages(), "user@test.example") {
			t.Errorf("the team's never still applies to plain members, got %v", recipientEmails(n.Messages()))
		}
	})

	t.Run("rejection reaches the team channel and always mails the creator", func(t *testing.T) {
		d := setupDispatchEnv(t)
		notifier := &notifications.CapturingNotifier{}
		mountNotifRoutes(d.env, notifier)
		d.setTeamNotifSettings(t, d.unitTeamID, "unit@test.example", "", []string{"email"})
		if _, err := d.env.Pool.Exec(ctx, `UPDATE teams SET notification_prefs = '{"booking_rejected":{"personal_email_policy":"never"}}' WHERE id = $1`, d.unitTeamID); err != nil {
			t.Fatal(err)
		}
		b := d.newBooking(t)
		if _, err := d.env.Pool.Exec(ctx, `UPDATE bookings SET status = 'submitted' WHERE id = $1`, b.ID); err != nil {
			t.Fatal(err)
		}
		id, _ := b.ID.MarshalJSON()
		resp, err := d.env.ClientAs("manager-equipment").Post("/api/v1/bookings/"+strings.Trim(string(id), `"`)+"/reject", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusOK)
		for _, to := range []string{"unit@test.example", "user@test.example"} {
			waitForMessage(t, notifier, func(m notifications.Message) bool { return m.To == to })
		}
	})

	t.Run("real chat notifier: a failed detail post is not a delivery", func(t *testing.T) {
		d := setupDispatchEnv(t)
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		der, _ := x509.MarshalPKCS8PrivateKey(key)
		sa, _ := json.Marshal(map[string]string{
			"client_email": "bot@test.example",
			"token_uri":    "https://token.test/token",
			"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		})
		encrypted, err := crypto.Encrypt(sa)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.env.Pool.Exec(ctx, `UPDATE group_settings SET gchat_service_account_json_encrypted = $1 WHERE group_id = $2`, encrypted, d.groupID); err != nil {
			t.Fatal(err)
		}
		d.setTeamNotifSettings(t, d.mgrTeamID, "", "spaces/MGR", []string{"gchat"})

		var posts []string
		original := http.DefaultClient.Transport
		t.Cleanup(func() { http.DefaultClient.Transport = original })
		http.DefaultClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			status, body := 200, `{"access_token":"t"}`
			if r.URL.Host == "chat.googleapis.com" {
				sent, _ := io.ReadAll(r.Body)
				posts = append(posts, string(sent))
				body = `{"thread":{"name":"spaces/MGR/threads/1"}}`
				if len(posts) == 2 {
					status = 500
				}
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
		})

		n := &notifications.CapturingNotifier{}
		issue := d.newIssue(t)
		notifications.SendIssueCreated(ctx, d.q, n, &notifications.GChatNotifier{Q: d.q}, issue, "http://localhost")

		if len(posts) != 2 || !strings.Contains(posts[1], "spaces/MGR/threads/1") {
			t.Fatalf("expected opener and a reply in its thread, got %v", posts)
		}
		if !containsEmail(n.Messages(), "manager@test.example") {
			t.Errorf("expected fallback mail, got %v", recipientEmails(n.Messages()))
		}
		// The opener is on record, so polled events do not post it again.
		sent, err := d.q.HasNotificationBeenSent(ctx, db.HasNotificationBeenSentParams{
			EntityID: issue.ID, EventType: notifications.EventIssueCreated, UserID: "gchat:" + uuidText(d.mgrTeamID), Channel: "gchat",
		})
		if err != nil || !sent {
			t.Errorf("expected the opener logged as sent, got %v %v", sent, err)
		}
	})
}

func uuidText(u pgtype.UUID) string {
	b, _ := u.MarshalJSON()
	return strings.Trim(string(b), `"`)
}

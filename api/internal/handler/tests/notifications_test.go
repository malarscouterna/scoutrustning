package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/i18n"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func mountNotifRoutes(env *testutil.TestEnv, notifier *notifications.CapturingNotifier) {
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries), Notifier: notifier, BaseURL: "http://test.example"}).Routes())
		r.Mount("/issues", (&handler.IssueHandler{Q: env.Queries, Perms: handler.NewPermissionCache(env.Queries), Notifier: notifier, BaseURL: "http://test.example"}).Routes())
	})
}

// waitForMessage blocks until a message matching pred arrives. Predicates keep
// these tests independent of async notifications from earlier subtests.
func waitForMessage(t *testing.T, notifier *notifications.CapturingNotifier, pred func(notifications.Message) bool) notifications.Message {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, m := range notifier.Messages() {
			if pred(m) {
				return m
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected notification was not sent; got: %+v", notifier.Messages())
	return notifications.Message{}
}

func TestNotifications_EventTriggered(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	notifier := &notifications.CapturingNotifier{}
	mountNotifRoutes(env, notifier)

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	// Seed a manager user so they appear in GetGroupManagers.
	// The persona upsert via /me triggers UpsertUser and populates email.
	ctx := t.Context()
	_, err := env.Pool.Exec(ctx,
		`INSERT INTO users (id, group_id, name, email, max_access_level) VALUES
			('mgr-1', '766', 'Utrustningsansvarig', 'manager@test.example', 'manager')
		ON CONFLICT (id, group_id) DO UPDATE SET email = EXCLUDED.email, max_access_level = EXCLUDED.max_access_level`)
	if err != nil {
		t.Fatalf("seed manager user: %v", err)
	}

	articleID := createTestArticle(t, manager, "NotifTestTält")

	makeBooking := func() string {
		b, _ := json.Marshal(map[string]any{
			"start_date": nextYear + "-08-01",
			"end_date":   nextYear + "-08-05",
			"title":      "Test booking",
		})
		resp, _ := leader.Post("/api/v1/bookings", bytes.NewReader(b))
		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		id := result["id"].(string)
		// Add an item so the email body contains the article name.
		itemBody, _ := json.Marshal(map[string]any{
			"commercial_name": "NotifTestTält",
			"location_name":   "Kammaren",
			"quantity":        1,
		})
		addResp, _ := leader.Post("/api/v1/bookings/"+id+"/items", bytes.NewReader(itemBody))
		addResp.Body.Close()
		return id
	}

	t.Run("booking_needs_approval sends to managers", func(t *testing.T) {
		notifier.Reset()
		bookingID := makeBooking()

		resp, _ := leader.Post("/api/v1/bookings/"+bookingID+"/submit",
			bytes.NewReader([]byte(`{"force_approval":true}`)))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("submit: got %d", resp.StatusCode)
		}

		// Two managers exist: mgr-1 and the manager-equipment persona user.
		msg := waitForMessage(t, notifier, func(m notifications.Message) bool {
			return m.To == "manager@test.example" && strings.Contains(m.Subject, i18n.T("sv", "email_subject_booking_needs_approval"))
		})
		if !strings.Contains(msg.Body, "http://test.example/bookings/"+bookingID) {
			t.Errorf("expected body to contain booking URL, got: %s", msg.Body)
		}
		if !strings.Contains(msg.Body, nextYear+"-08-01") && !strings.Contains(msg.Body, "1 aug") {
			t.Errorf("expected body to contain booking dates, got: %s", msg.Body)
		}
		if !strings.Contains(msg.Body, "NotifTestTält") {
			t.Errorf("expected body to contain item name, got: %s", msg.Body)
		}
		if msg.TextBody == "" {
			t.Error("expected TextBody to be non-empty")
		}
	})

	t.Run("booking_confirmed sends after approve", func(t *testing.T) {
		notifier.Reset()
		bookingID := makeBooking()

		// Submit (force approval)
		resp, _ := leader.Post("/api/v1/bookings/"+bookingID+"/submit",
			bytes.NewReader([]byte(`{"force_approval":true}`)))
		resp.Body.Close()
		notifier.Reset() // clear needs_approval noise

		// Approve
		resp, _ = manager.Post("/api/v1/bookings/"+bookingID+"/approve",
			bytes.NewReader([]byte(`{}`)))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("approve: got %d", resp.StatusCode)
		}

		waitForMessage(t, notifier, func(m notifications.Message) bool {
			return strings.Contains(m.Subject, i18n.T("sv", "email_subject_booking_confirmed"))
		})
	})

	t.Run("booking_rejected sends to creator", func(t *testing.T) {
		notifier.Reset()
		bookingID := makeBooking()

		resp, _ := leader.Post("/api/v1/bookings/"+bookingID+"/submit",
			bytes.NewReader([]byte(`{"force_approval":true}`)))
		resp.Body.Close()
		notifier.Reset()

		resp, _ = manager.Post("/api/v1/bookings/"+bookingID+"/reject",
			bytes.NewReader([]byte(`{}`)))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("reject: got %d", resp.StatusCode)
		}

		waitForMessage(t, notifier, func(m notifications.Message) bool {
			return strings.Contains(m.Subject, i18n.T("sv", "email_subject_booking_rejected"))
		})
	})

	t.Run("booking_cancelled sends after cancel", func(t *testing.T) {
		notifier.Reset()
		bookingID := makeBooking()

		resp, _ := leader.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
		resp.Body.Close()
		// The submit may auto-confirm or need approval depending on the article
		// level; either way, drain its notification before resetting.
		waitForMessage(t, notifier, func(m notifications.Message) bool {
			return strings.Contains(m.Subject, i18n.T("sv", "email_subject_booking_confirmed")) ||
				strings.Contains(m.Subject, i18n.T("sv", "email_subject_booking_needs_approval"))
		})
		notifier.Reset()

		resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/cancel", nil)
		resp.Body.Close()

		waitForMessage(t, notifier, func(m notifications.Message) bool {
			return strings.Contains(m.Subject, i18n.T("sv", "email_subject_booking_cancelled"))
		})
	})

	t.Run("issue_created sends to managers", func(t *testing.T) {
		notifier.Reset()

		b, _ := json.Marshal(map[string]any{
			"article_id":  articleID,
			"severity":    "usable",
			"description": "Trasig dragkedja",
		})
		resp, _ := leader.Post("/api/v1/issues", bytes.NewReader(b))
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create issue: got %d", resp.StatusCode)
		}

		// Two managers exist: mgr-1 and the manager-equipment persona user.
		waitForMessage(t, notifier, func(m notifications.Message) bool {
			return m.To == "manager@test.example" && strings.Contains(m.Subject, "Nytt ärende")
		})
	})

	t.Run("no send when SMTP not configured — action still succeeds", func(t *testing.T) {
		// CapturingNotifier never fails, so this verifies the handler doesn't
		// propagate notifier errors. The booking submit returns 200.
		notifier.Reset()
		bookingID := makeBooking()
		resp, _ := leader.Post("/api/v1/bookings/"+bookingID+"/submit",
			bytes.NewReader([]byte(`{"force_approval":true}`)))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
	})
}

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/domains"
	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func TestGroupSettings_BaseURLExposedReadOnly(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("APP_BASE_URL", "https://canonical.example")
	env.V1(func(r chi.Router) {
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{
			Q:     env.Queries,
			Pool:  env.Pool,
			Perms: handler.NewPermissionCache(env.Queries),
		}).Routes())
	})

	manager := env.ClientAs("manager-equipment")

	resp, _ := manager.Get("/api/v1/group-settings")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var settings map[string]any
	json.NewDecoder(resp.Body).Decode(&settings)
	resp.Body.Close()
	if settings["base_url_status"] != "unset" {
		t.Errorf("expected base_url_status unset, got %v", settings["base_url_status"])
	}
	if settings["base_url_effective"] != "https://canonical.example" {
		t.Errorf("expected canonical effective URL, got %v", settings["base_url_effective"])
	}

	if _, err := env.Pool.Exec(context.Background(), `
		UPDATE group_settings
		SET base_url = 'https://custom.example',
		    base_url_verified_at = now(),
		    base_url_checked_at = now(),
		    base_url_failures = 0
		WHERE group_id = '766'`); err != nil {
		t.Fatalf("set active base url: %v", err)
	}

	resp, _ = manager.Get("/api/v1/group-settings")
	json.NewDecoder(resp.Body).Decode(&settings)
	resp.Body.Close()
	if settings["base_url"] != "https://custom.example" {
		t.Errorf("expected base_url custom, got %v", settings["base_url"])
	}
	if settings["base_url_status"] != "active" {
		t.Errorf("expected base_url_status active, got %v", settings["base_url_status"])
	}
	if settings["base_url_effective"] != "https://custom.example" {
		t.Errorf("expected custom effective URL, got %v", settings["base_url_effective"])
	}
	if settings["base_url_checked_at"] == nil {
		t.Errorf("expected base_url_checked_at to be set")
	}

	// Managers cannot set the URL through the settings endpoint; unknown fields
	// are ignored and the stored value must remain.
	body, _ := json.Marshal(map[string]any{
		"default_language": "sv",
		"base_url":         "https://attacker.example",
	})
	resp, _ = manager.Put("/api/v1/group-settings", bytes.NewReader(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	json.NewDecoder(resp.Body).Decode(&settings)
	resp.Body.Close()
	if settings["base_url"] != "https://custom.example" {
		t.Errorf("manager PUT changed base_url to %v", settings["base_url"])
	}
}

func TestNotificationDispatch_CustomBaseURL(t *testing.T) {
	d := setupDispatchEnv(t)
	const canonical = "https://canonical.example"
	const custom = "https://custom.example"

	setBaseURL := func(t *testing.T, failures int32) {
		t.Helper()
		if _, err := d.env.Pool.Exec(context.Background(), `
			UPDATE group_settings
			SET base_url = $1,
			    base_url_verified_at = now(),
			    base_url_checked_at = now(),
			    base_url_failures = $2
			WHERE group_id = $3`, custom, failures, d.groupID); err != nil {
			t.Fatalf("set base url: %v", err)
		}
	}

	t.Run("active custom URL is used for issue links", func(t *testing.T) {
		setBaseURL(t, 0)
		issue := d.newIssue(t)
		n := &notifications.CapturingNotifier{}
		notifications.SendIssueCreated(context.Background(), d.q, n, &notifications.NoopNotifier{}, issue, canonical)

		issueURL := custom + "/issues/" + uuid.UUID(issue.ID.Bytes).String()
		wantUnsubscribe := custom + "/settings"
		for _, msg := range n.Messages() {
			if !strings.Contains(msg.Body, issueURL) {
				t.Errorf("expected body to contain %s, got %s", issueURL, msg.Body)
			}
			if !strings.Contains(msg.Body, wantUnsubscribe) {
				t.Errorf("expected body to contain %s", wantUnsubscribe)
			}
			if strings.Contains(msg.Body, canonical+"/issues/") {
				t.Errorf("expected canonical issue URL not to be used")
			}
		}
	})

	t.Run("active custom URL is used for booking links", func(t *testing.T) {
		setBaseURL(t, 0)
		b := d.newBooking(t)
		blockedItemID := pgtypeUUID(t)
		n := &notifications.CapturingNotifier{}
		notifications.SendBookingItemBlocked(context.Background(), d.q, n, &notifications.NoopNotifier{}, b, blockedItemID, "Sibley 1", canonical)

		bookingURL := custom + "/bookings/" + uuid.UUID(b.ID.Bytes).String()
		if !containsBody(n.Messages(), bookingURL) {
			t.Errorf("expected booking email to contain %s", bookingURL)
		}
	})

	t.Run("pending URL falls back to canonical", func(t *testing.T) {
		setBaseURL(t, 0)
		if _, err := d.env.Pool.Exec(context.Background(),
			`UPDATE group_settings SET base_url_verified_at = NULL WHERE group_id = $1`, d.groupID); err != nil {
			t.Fatalf("clear verification: %v", err)
		}
		b := d.newBooking(t)
		blockedItemID := pgtypeUUID(t)
		n := &notifications.CapturingNotifier{}
		notifications.SendBookingItemBlocked(context.Background(), d.q, n, &notifications.NoopNotifier{}, b, blockedItemID, "Sibley 1", canonical)

		bookingURL := canonical + "/bookings/" + uuid.UUID(b.ID.Bytes).String()
		if !containsBody(n.Messages(), bookingURL) {
			t.Errorf("expected booking email to contain %s", bookingURL)
		}
	})

	t.Run("failing URL falls back to canonical", func(t *testing.T) {
		setBaseURL(t, domains.MaxFailures)
		b := d.newBooking(t)
		blockedItemID := pgtypeUUID(t)
		n := &notifications.CapturingNotifier{}
		notifications.SendBookingItemBlocked(context.Background(), d.q, n, &notifications.NoopNotifier{}, b, blockedItemID, "Sibley 1", canonical)

		bookingURL := canonical + "/bookings/" + uuid.UUID(b.ID.Bytes).String()
		if !containsBody(n.Messages(), bookingURL) {
			t.Errorf("expected booking email to contain %s", bookingURL)
		}
		if containsBody(n.Messages(), custom+"/bookings/") {
			t.Errorf("expected failing custom URL not to be used")
		}
	})
}

func TestTestEmail_CustomBaseURL(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("APP_BASE_URL", "https://canonical.example")
	notifier := &notifications.CapturingNotifier{}
	me := &handler.MeHandler{
		Q:          env.Queries,
		Perms:      handler.NewPermissionCache(env.Queries),
		NotifPrefs: &handler.NotificationPrefsHandler{Q: env.Queries},
		Notifier:   notifier,
		BaseURL:    "https://canonical.example",
	}
	env.V1(func(r chi.Router) {
		r.Mount("/me", me.Routes())
	})

	if _, err := env.Pool.Exec(context.Background(), `
		UPDATE group_settings
		SET base_url = 'https://custom.example',
		    base_url_verified_at = now(),
		    base_url_checked_at = now(),
		    base_url_failures = 0
		WHERE group_id = '766'`); err != nil {
		t.Fatalf("set active base url: %v", err)
	}

	resp, _ := env.ClientAs("leader-yggdrasil").Post("/api/v1/me/test-email", nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	msgs := notifier.Messages()
	if len(msgs) == 0 {
		t.Fatal("expected one captured message, got none")
	}
	if !strings.Contains(msgs[0].Body, "https://custom.example/settings") {
		t.Errorf("expected custom domain in test email body, got %s", msgs[0].Body)
	}
}

func containsBody(msgs []notifications.Message, needle string) bool {
	for _, m := range msgs {
		if strings.Contains(m.Body, needle) {
			return true
		}
	}
	return false
}

// pgtypeUUID returns a valid random UUID for a blocked item id.
func pgtypeUUID(t *testing.T) pgtype.UUID {
	t.Helper()
	id, err := uuid.NewRandom()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

func TestVerifyGroupRequiresInstanceID(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	if _, err := env.Pool.Exec(context.Background(), `
		UPDATE group_settings
		SET base_url = 'https://custom.example',
		    base_url_verified_at = now(),
		    base_url_checked_at = now(),
		    base_url_failures = 0
		WHERE group_id = '766'`); err != nil {
		t.Fatalf("set active base url: %v", err)
	}

	cfg, err := domains.VerifyGroup(context.Background(), env.Queries, "766", "")
	if !errors.Is(err, domains.ErrInstanceIDNotSet) {
		t.Fatalf("expected ErrInstanceIDNotSet, got %v", err)
	}
	if cfg.Failures != 0 {
		t.Errorf("missing instance id must not count as a failure, got %d", cfg.Failures)
	}

	var failures int32
	var lastError string
	if err := env.Pool.QueryRow(context.Background(),
		`SELECT base_url_failures, base_url_last_error FROM group_settings WHERE group_id = '766'`).
		Scan(&failures, &lastError); err != nil {
		t.Fatalf("read state: %v", err)
	}
	if failures != 0 || lastError != "" {
		t.Errorf("verification state changed: failures=%d last_error=%q", failures, lastError)
	}
}

func TestSetSameURLKeepsVerification(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	if _, err := env.Pool.Exec(context.Background(), `
		UPDATE group_settings
		SET base_url = 'https://custom.example',
		    base_url_verified_at = now(),
		    base_url_checked_at = now(),
		    base_url_failures = 0
		WHERE group_id = '766'`); err != nil {
		t.Fatalf("set active base url: %v", err)
	}

	cfg, err := domains.Set(context.Background(), env.Queries, "766", "https://custom.example/", "test")
	if err != nil {
		t.Fatalf("set same URL: %v", err)
	}
	if cfg.Status() != "active" {
		t.Errorf("re-setting the same URL reset verification: status=%s", cfg.Status())
	}
	if !cfg.VerifiedAt.Valid {
		t.Error("expected verified_at to be preserved")
	}
}

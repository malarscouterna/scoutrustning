package tests

import (
	"bytes"
	"context"
	"encoding/json"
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
			Q:       env.Queries,
			Pool:    env.Pool,
			Perms:   handler.NewPermissionCache(env.Queries),
			BaseURL: "https://canonical.example",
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

	setBaseURL(t, env, "766", "https://custom.example", 0)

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

// setBaseURL stores a custom base URL for a group; verified=false leaves it pending.
func setBaseURL(t *testing.T, env *testutil.TestEnv, groupID, url string, failures int32) {
	t.Helper()
	if _, err := env.Pool.Exec(context.Background(), `
		UPDATE group_settings
		SET base_url = $1,
		    base_url_verified_at = now(),
		    base_url_checked_at = now(),
		    base_url_failures = $2
		WHERE group_id = $3`, url, failures, groupID); err != nil {
		t.Fatalf("set base url: %v", err)
	}
}

func TestNotificationDispatch_CustomBaseURL(t *testing.T) {
	d := setupDispatchEnv(t)
	const canonical = "https://canonical.example"
	const custom = "https://custom.example"

	bookingLinkBase := func(t *testing.T) string {
		t.Helper()
		b := d.newBooking(t)
		n := &notifications.CapturingNotifier{}
		notifications.SendBookingItemBlocked(context.Background(), d.q, n, &notifications.NoopNotifier{}, b, pgtypeUUID(t), "Sibley 1", canonical)
		path := "/bookings/" + uuid.UUID(b.ID.Bytes).String()
		switch {
		case containsBody(n.Messages(), custom+path):
			return custom
		case containsBody(n.Messages(), canonical+path):
			return canonical
		}
		t.Fatalf("booking email contained neither base URL: %+v", n.Messages())
		return ""
	}

	t.Run("active custom URL is used for links", func(t *testing.T) {
		setBaseURL(t, d.env, d.groupID, custom, 0)
		if got := bookingLinkBase(t); got != custom {
			t.Errorf("base = %s, want custom", got)
		}
		issue := d.newIssue(t)
		n := &notifications.CapturingNotifier{}
		notifications.SendIssueCreated(context.Background(), d.q, n, &notifications.NoopNotifier{}, issue, canonical)
		if !containsBody(n.Messages(), custom+"/issues/"+uuid.UUID(issue.ID.Bytes).String()) ||
			!containsBody(n.Messages(), custom+"/settings/profile") {
			t.Error("expected issue email to use the custom domain for issue and settings links")
		}
	})

	t.Run("pending URL falls back to canonical", func(t *testing.T) {
		setBaseURL(t, d.env, d.groupID, custom, 0)
		if _, err := d.env.Pool.Exec(context.Background(),
			`UPDATE group_settings SET base_url_verified_at = NULL WHERE group_id = $1`, d.groupID); err != nil {
			t.Fatalf("clear verification: %v", err)
		}
		if got := bookingLinkBase(t); got != canonical {
			t.Errorf("base = %s, want canonical", got)
		}
	})

	t.Run("failing URL falls back to canonical", func(t *testing.T) {
		setBaseURL(t, d.env, d.groupID, custom, domains.MaxFailures)
		if got := bookingLinkBase(t); got != canonical {
			t.Errorf("base = %s, want canonical", got)
		}
	})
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

func TestSetSameURLKeepsVerification(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	setBaseURL(t, env, "766", "https://custom.example", 0)

	cfg, err := domains.Set(context.Background(), env.Queries, "766", "https://custom.example/")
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

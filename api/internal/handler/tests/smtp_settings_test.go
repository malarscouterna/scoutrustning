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

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// mountSMTPSettings mounts the group-settings routes with an injectable SMTP
// sender and returns the handler so tests can tweak it (e.g. DemoMode).
func mountSMTPSettings(env *testutil.TestEnv, send func(context.Context, notifications.SMTPConfig, notifications.Message) error, configure ...func(*handler.GroupSettingsHandler)) {
	h := &handler.GroupSettingsHandler{
		Q:            env.Queries,
		Pool:         env.Pool,
		Perms:        handler.NewPermissionCache(env.Queries),
		BaseURL:      "https://app.example",
		SendTestSMTP: send,
	}
	for _, c := range configure {
		c(h)
	}
	env.V1(func(r chi.Router) { r.Mount("/group-settings", h.Routes()) })
}

func okSend(context.Context, notifications.SMTPConfig, notifications.Message) error { return nil }

// smtpBody builds a custom-SMTP smtp-test body; overrides win over defaults.
func smtpBody(overrides map[string]any) map[string]any {
	body := map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"notification_from_name":  "Kåren",
		"smtp_host":               "relay.example.com",
		"smtp_port":               25,
		"smtp_tls":                "starttls",
		"smtp_user":               "",
	}
	for k, v := range overrides {
		body[k] = v
	}
	return body
}

func postSMTPTest(t *testing.T, client *testutil.TestClient, body map[string]any) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := client.Post("/api/v1/group-settings/smtp-test", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("POST smtp-test: %v", err)
	}
	return resp
}

// smtpTestOK posts an smtp-test expecting 200 and returns the settings.
func smtpTestOK(t *testing.T, client *testutil.TestClient, body map[string]any) map[string]any {
	t.Helper()
	resp := postSMTPTest(t, client, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	return decodeSettings(t, resp)
}

func putSettings(t *testing.T, client *testutil.TestClient, body map[string]any) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := client.Put("/api/v1/group-settings", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("PUT group-settings: %v", err)
	}
	return resp
}

func getSettings(t *testing.T, client *testutil.TestClient) map[string]any {
	t.Helper()
	resp, err := client.Get("/api/v1/group-settings")
	if err != nil {
		t.Fatalf("GET group-settings: %v", err)
	}
	return decodeSettings(t, resp)
}

func decodeSettings(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	var settings map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	return settings
}

func expectErrorKey(t *testing.T, resp *http.Response, status int, key string) {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != status {
		t.Fatalf("expected %d, got %d", status, resp.StatusCode)
	}
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	if key != "" && body["error"] != key {
		t.Fatalf("expected error %q, got %v", key, body["error"])
	}
}

func TestSMTPSettingsFlow(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("SETTINGS_ENCRYPTION_KEY", strings.Repeat("0", 63)+"1")
	t.Setenv("SMTP_DEFAULT_HOST", "system.example.com")
	t.Setenv("SMTP_DEFAULT_FROM", "system@example.com")
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "Standardavsändare")
	t.Setenv("SMTP_DEFAULT_PORT", "587")
	t.Setenv("SMTP_DEFAULT_TLS", "starttls")

	var sent notifications.SMTPConfig
	var sendErr error
	mountSMTPSettings(env, func(_ context.Context, cfg notifications.SMTPConfig, _ notifications.Message) error {
		sent = cfg
		return sendErr
	})
	manager := env.ClientAs("manager-equipment")

	t.Run("successful test persists and exposes effective sender", func(t *testing.T) {
		settings := smtpTestOK(t, manager, smtpBody(nil))
		if sent.Host != "relay.example.com" || sent.FromName != "Kåren" || sent.User != "" || sent.Password != "" {
			t.Errorf("test used unexpected config: %+v", sent)
		}
		for k, want := range map[string]any{
			"smtp_host":                "relay.example.com",
			"notification_from_name":   "Kåren",
			"smtp_key_set":             false,
			"smtp_effective_source":    "custom",
			"smtp_effective_from":      "karen@example.com",
			"smtp_effective_from_name": "Kåren",
		} {
			if settings[k] != want {
				t.Errorf("%s = %v, want %v", k, settings[k], want)
			}
		}
	})

	t.Run("empty name stores empty but sends with system default", func(t *testing.T) {
		settings := smtpTestOK(t, manager, smtpBody(map[string]any{"notification_from_name": ""}))
		if sent.FromName != "Standardavsändare" {
			t.Errorf("test FromName = %q, want system default", sent.FromName)
		}
		if settings["notification_from_name"] != "" || settings["smtp_effective_from_name"] != "Standardavsändare" {
			t.Errorf("stored/effective name = %v / %v", settings["notification_from_name"], settings["smtp_effective_from_name"])
		}
	})

	t.Run("failed test does not persist", func(t *testing.T) {
		smtpTestOK(t, manager, smtpBody(nil))
		sendErr = errors.New("dial tcp: connection refused")
		resp := postSMTPTest(t, manager, smtpBody(map[string]any{"smtp_host": "broken.example.com", "notification_email_from": "broken@example.com"}))
		expectErrorKey(t, resp, http.StatusBadGateway, "")
		sendErr = nil
		if sent.Host != "broken.example.com" {
			t.Errorf("test did not try the submitted host: %s", sent.Host)
		}
		settings := getSettings(t, manager)
		if settings["smtp_host"] != "relay.example.com" || settings["notification_email_from"] != "karen@example.com" {
			t.Errorf("config changed after failed test: %v / %v", settings["smtp_host"], settings["notification_email_from"])
		}
	})

	t.Run("blank password reuses stored key only for same host and user", func(t *testing.T) {
		auth := map[string]any{"smtp_host": "smtp.example.com", "smtp_port": 587, "smtp_user": "apikey"}
		first := smtpTestOK(t, manager, smtpBody(map[string]any{"smtp_host": "smtp.example.com", "smtp_port": 587, "smtp_user": "apikey", "smtp_key": "secret-key"}))
		if first["smtp_key_set"] != true {
			t.Fatalf("expected smtp_key_set, got %v", first["smtp_key_set"])
		}

		// Different host, same user, no key: must not send the stored key elsewhere.
		resp := postSMTPTest(t, manager, smtpBody(map[string]any{"smtp_host": "evil.example.com", "smtp_port": 587, "smtp_user": "apikey"}))
		expectErrorKey(t, resp, http.StatusBadRequest, "smtp_password_required")
		if got := getSettings(t, manager); got["smtp_host"] != "smtp.example.com" || got["smtp_key_set"] != true {
			t.Errorf("stored config changed after rejected test: %v / %v", got["smtp_host"], got["smtp_key_set"])
		}

		// Same host (case-insensitive) and user: reuses the key without leaking it.
		auth["smtp_host"] = "SMTP.example.com"
		raw := postSMTPTest(t, manager, smtpBody(auth))
		if raw.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on key reuse, got %d", raw.StatusCode)
		}
		if sent.Password != "secret-key" {
			t.Errorf("stored key was not reused for the test")
		}
		reused := decodeSettings(t, raw)
		if reused["smtp_key_set"] != true || reused["smtp_key_masked"] != first["smtp_key_masked"] {
			t.Errorf("key not preserved: %v / %v", reused["smtp_key_set"], reused["smtp_key_masked"])
		}
		if b, _ := json.Marshal(reused); strings.Contains(string(b), "secret-key") {
			t.Error("plaintext SMTP key leaked into the response")
		}
	})

	t.Run("no-auth config clears stored key", func(t *testing.T) {
		settings := smtpTestOK(t, manager, smtpBody(map[string]any{"smtp_user": "", "smtp_key": ""}))
		if settings["smtp_key_set"] != false {
			t.Errorf("stored key was not cleared: %v", settings["smtp_key_set"])
		}
	})

	t.Run("system default test clears custom config", func(t *testing.T) {
		settings := smtpTestOK(t, manager, map[string]any{"use_custom_smtp": false})
		if sent.Host != "system.example.com" {
			t.Errorf("default test used %s", sent.Host)
		}
		if settings["smtp_host"] != "" || settings["notification_from_name"] != "" ||
			settings["smtp_effective_source"] != "system" || settings["smtp_effective_from"] != "system@example.com" {
			t.Errorf("custom config not cleared: %v", settings)
		}
	})

	t.Run("invalid system config returns 400", func(t *testing.T) {
		t.Setenv("SMTP_DEFAULT_FROM", "")
		resp := postSMTPTest(t, manager, map[string]any{"use_custom_smtp": false})
		expectErrorKey(t, resp, http.StatusBadRequest, "system_smtp_not_configured")
	})
}

func TestGroupSettingsPartialUpdate(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountSMTPSettings(env, okSend)
	manager := env.ClientAs("manager-equipment")
	smtpTestOK(t, manager, smtpBody(nil))

	// PUT ignores SMTP fields entirely; they are written only by smtp-test.
	resp := putSettings(t, manager, map[string]any{
		"default_approval_level": "low",
		"booking_role":           "trusted",
		"smtp_host":              "evil.example.com",
		"notification_from_name": "Hacked",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Another section saves only its own field.
	resp = putSettings(t, manager, map[string]any{"default_language": "en"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on partial save, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	settings := getSettings(t, manager)
	for k, want := range map[string]any{
		"smtp_host":              "relay.example.com",
		"notification_from_name": "Kåren",
		"default_approval_level": "low",
		"booking_role":           "trusted",
		"default_language":       "en",
	} {
		if settings[k] != want {
			t.Errorf("%s = %v, want %v", k, settings[k], want)
		}
	}
}

func TestSMTPSettingsAccess(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("APP_BASE_URL", "https://canonical.example")
	mountSMTPSettings(env, okSend)
	manager := env.ClientAs("manager-equipment")
	smtpTestOK(t, manager, smtpBody(nil))
	setBaseURL(t, env, "766", "https://custom.example", 0)

	t.Run("non-managers are forbidden", func(t *testing.T) {
		for _, persona := range []string{"leader-yggdrasil", "project-leader", "view-only"} {
			c := env.ClientAs(persona)
			resp := putSettings(t, c, map[string]any{"default_language": "en"})
			expectErrorKey(t, resp, http.StatusForbidden, "")
			expectErrorKey(t, postSMTPTest(t, c, map[string]any{"use_custom_smtp": false}), http.StatusForbidden, "")
		}
	})

	t.Run("other group's manager cannot see or change settings", func(t *testing.T) {
		other := env.ClientWithClaims(auth.Claims{
			MemberID:  "3009001",
			GroupID:   "999",
			Name:      "Annan Förvaltare",
			Email:     "annan@example.com",
			MaxAccess: auth.AccessManager,
		})
		settings := getSettings(t, other)
		if settings["smtp_host"] != "" || settings["base_url"] != "" || settings["notification_email_from"] != "" {
			t.Errorf("group 999 sees group 766 settings: %v / %v", settings["smtp_host"], settings["base_url"])
		}
		resp := putSettings(t, other, map[string]any{"default_language": "en", "base_url": "https://attacker.example"})
		resp.Body.Close()
		smtpTestOK(t, other, smtpBody(map[string]any{"smtp_host": "other.example.com"}))

		own := getSettings(t, manager)
		if own["smtp_host"] != "relay.example.com" || own["base_url"] != "https://custom.example" || own["default_language"] == "en" {
			t.Errorf("group 766 settings were modified by group 999: %v / %v / %v", own["smtp_host"], own["base_url"], own["default_language"])
		}
	})

	t.Run("demo mode blocks smtp-test", func(t *testing.T) {
		env := testutil.SetupTestEnv(t)
		mountSMTPSettings(env, okSend, func(h *handler.GroupSettingsHandler) { h.DemoMode = true })
		expectErrorKey(t, postSMTPTest(t, env.ClientAs("manager-equipment"), map[string]any{"use_custom_smtp": false}), http.StatusForbidden, "")
	})
}

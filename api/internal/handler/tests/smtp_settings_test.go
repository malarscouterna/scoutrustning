package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func mountSMTPSettings(env *testutil.TestEnv, h *handler.GroupSettingsHandler) {
	env.V1(func(r chi.Router) {
		r.Mount("/group-settings", h.Routes())
	})
}

func newSMTPSettingsHandler(env *testutil.TestEnv, send func(context.Context, notifications.SMTPConfig, notifications.Message) error) *handler.GroupSettingsHandler {
	return &handler.GroupSettingsHandler{
		Q:            env.Queries,
		Pool:         env.Pool,
		Perms:        handler.NewPermissionCache(env.Queries),
		BaseURL:      "https://app.example",
		SendTestSMTP: send,
	}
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

func decodeSettings(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	var settings map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	return settings
}

func TestSMTPSettings_TestAppliesOnSuccess(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	var sent notifications.SMTPConfig
	h := newSMTPSettingsHandler(env, func(_ context.Context, cfg notifications.SMTPConfig, _ notifications.Message) error {
		sent = cfg
		return nil
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	resp := postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"notification_from_name":  "Kåren",
		"smtp_host":               "relay.example.com",
		"smtp_port":               25,
		"smtp_tls":                "starttls",
		"smtp_user":               "",
		"smtp_key":                "",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	settings := decodeSettings(t, resp)

	if sent.Host != "relay.example.com" || sent.Port != 25 {
		t.Errorf("test used %s:%d", sent.Host, sent.Port)
	}
	if sent.FromName != "Kåren" {
		t.Errorf("test FromName = %q, want Kåren", sent.FromName)
	}
	if sent.User != "" || sent.Password != "" {
		t.Errorf("expected no auth, got user=%q password set=%v", sent.User, sent.Password != "")
	}
	if settings["smtp_host"] != "relay.example.com" {
		t.Errorf("smtp_host = %v", settings["smtp_host"])
	}
	if settings["notification_from_name"] != "Kåren" {
		t.Errorf("notification_from_name = %v", settings["notification_from_name"])
	}
	if settings["smtp_key_set"] != false {
		t.Errorf("smtp_key_set = %v, want false", settings["smtp_key_set"])
	}
	if settings["smtp_effective_source"] != "custom" {
		t.Errorf("smtp_effective_source = %v", settings["smtp_effective_source"])
	}
	if settings["smtp_effective_from"] != "karen@example.com" {
		t.Errorf("smtp_effective_from = %v", settings["smtp_effective_from"])
	}
	if settings["smtp_effective_from_name"] != "Kåren" {
		t.Errorf("smtp_effective_from_name = %v", settings["smtp_effective_from_name"])
	}
}

func TestSMTPSettings_EmptyNameUsesSystemDefault(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "Standardavsändare")
	var sent notifications.SMTPConfig
	h := newSMTPSettingsHandler(env, func(_ context.Context, cfg notifications.SMTPConfig, _ notifications.Message) error {
		sent = cfg
		return nil
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	resp := postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"notification_from_name":  "",
		"smtp_host":               "relay.example.com",
		"smtp_port":               25,
		"smtp_tls":                "starttls",
		"smtp_user":               "",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	settings := decodeSettings(t, resp)
	if sent.FromName != "Standardavsändare" {
		t.Errorf("test FromName = %q, want system default", sent.FromName)
	}
	if settings["notification_from_name"] != "" {
		t.Errorf("stored notification_from_name = %v, want empty", settings["notification_from_name"])
	}
	if settings["smtp_effective_from_name"] != "Standardavsändare" {
		t.Errorf("effective name = %v", settings["smtp_effective_from_name"])
	}
}

func TestSMTPSettings_FailedTestDoesNotPersist(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	sendErr := error(nil)
	var sent notifications.SMTPConfig
	h := newSMTPSettingsHandler(env, func(_ context.Context, cfg notifications.SMTPConfig, _ notifications.Message) error {
		sent = cfg
		return sendErr
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	// Establish a working baseline.
	resp := postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"notification_from_name":  "Kåren",
		"smtp_host":               "relay.example.com",
		"smtp_port":               587,
		"smtp_tls":                "starttls",
		"smtp_user":               "",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected baseline 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// A broken candidate must not replace the saved config.
	sendErr = errors.New("dial tcp: connection refused")
	resp = postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "broken@example.com",
		"notification_from_name":  "Broken",
		"smtp_host":               "broken.example.com",
		"smtp_port":               587,
		"smtp_tls":                "starttls",
		"smtp_user":               "",
	})
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", resp.StatusCode)
	}
	resp.Body.Close()
	if sent.Host != "broken.example.com" {
		t.Errorf("test did not try the submitted host: %s", sent.Host)
	}

	resp, _ = manager.Get("/api/v1/group-settings")
	settings := decodeSettings(t, resp)
	if settings["smtp_host"] != "relay.example.com" {
		t.Errorf("smtp_host changed after failure: %v", settings["smtp_host"])
	}
	if settings["notification_email_from"] != "karen@example.com" {
		t.Errorf("notification_email_from changed after failure: %v", settings["notification_email_from"])
	}
	if settings["smtp_effective_source"] != "custom" {
		t.Errorf("smtp_effective_source changed after failure: %v", settings["smtp_effective_source"])
	}
}

func TestSMTPSettings_DefaultTestClearsCustomConfig(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("SMTP_DEFAULT_HOST", "system.example.com")
	t.Setenv("SMTP_DEFAULT_FROM", "system@example.com")
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "Scoutrustning Notis")
	t.Setenv("SMTP_DEFAULT_PORT", "587")
	t.Setenv("SMTP_DEFAULT_TLS", "starttls")

	var sent notifications.SMTPConfig
	h := newSMTPSettingsHandler(env, func(_ context.Context, cfg notifications.SMTPConfig, _ notifications.Message) error {
		sent = cfg
		return nil
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	resp := postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"notification_from_name":  "Kåren",
		"smtp_host":               "relay.example.com",
		"smtp_port":               587,
		"smtp_tls":                "starttls",
		"smtp_user":               "",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected custom baseline 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = postSMTPTest(t, manager, map[string]any{"use_custom_smtp": false})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected default test 200, got %d", resp.StatusCode)
	}
	settings := decodeSettings(t, resp)

	if sent.Host != "system.example.com" {
		t.Errorf("default test used %s", sent.Host)
	}
	if settings["smtp_host"] != "" {
		t.Errorf("smtp_host not cleared: %v", settings["smtp_host"])
	}
	if settings["notification_from_name"] != "" {
		t.Errorf("notification_from_name not cleared: %v", settings["notification_from_name"])
	}
	if settings["smtp_effective_source"] != "system" {
		t.Errorf("smtp_effective_source = %v", settings["smtp_effective_source"])
	}
	if settings["smtp_effective_from"] != "system@example.com" {
		t.Errorf("smtp_effective_from = %v", settings["smtp_effective_from"])
	}
}

func TestSMTPSettings_NoAuthClearsStoredPassword(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("SETTINGS_ENCRYPTION_KEY", strings.Repeat("0", 63)+"1")
	h := newSMTPSettingsHandler(env, func(context.Context, notifications.SMTPConfig, notifications.Message) error {
		return nil
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	resp := postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"smtp_host":               "smtp.gmail.com",
		"smtp_port":               587,
		"smtp_tls":                "starttls",
		"smtp_user":               "apikey",
		"smtp_key":                "secret",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected key save 200, got %d", resp.StatusCode)
	}
	settings := decodeSettings(t, resp)
	if settings["smtp_key_set"] != true {
		t.Fatalf("expected smtp_key_set true, got %v", settings["smtp_key_set"])
	}

	// Switching to an IP-authenticated relay: blank username must clear the key.
	resp = postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"smtp_host":               "relay.example.com",
		"smtp_port":               25,
		"smtp_tls":                "starttls",
		"smtp_user":               "",
		"smtp_key":                "",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected no-auth 200, got %d", resp.StatusCode)
	}
	settings = decodeSettings(t, resp)
	if settings["smtp_key_set"] != false {
		t.Errorf("stored key was not cleared: %v", settings["smtp_key_set"])
	}
}

func TestGroupSettings_PartialUpdatePreservesOtherSections(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	h := newSMTPSettingsHandler(env, func(context.Context, notifications.SMTPConfig, notifications.Message) error {
		return nil
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	body := map[string]any{
		"notification_email_from": "karen@example.com",
		"notification_from_name":  "Kåren",
		"smtp_host":               "relay.example.com",
		"smtp_port":               25,
		"smtp_tls":                "starttls",
		"smtp_user":               "",
		"default_approval_level":  "low",
		"booking_role":            "trusted",
	}
	b, _ := json.Marshal(body)
	resp, _ := manager.Put("/api/v1/group-settings", bytes.NewReader(b))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Another section saves only its own field.
	b, _ = json.Marshal(map[string]any{"default_language": "en"})
	resp, _ = manager.Put("/api/v1/group-settings", bytes.NewReader(b))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on partial save, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp, _ = manager.Get("/api/v1/group-settings")
	settings := decodeSettings(t, resp)
	if settings["smtp_host"] != "relay.example.com" {
		t.Errorf("smtp_host was reset by a partial save: %v", settings["smtp_host"])
	}
	if settings["notification_from_name"] != "Kåren" {
		t.Errorf("notification_from_name was reset: %v", settings["notification_from_name"])
	}
	if settings["default_approval_level"] != "low" {
		t.Errorf("default_approval_level was reset: %v", settings["default_approval_level"])
	}
	if settings["booking_role"] != "trusted" {
		t.Errorf("booking_role was reset: %v", settings["booking_role"])
	}
	if settings["default_language"] != "en" {
		t.Errorf("default_language = %v", settings["default_language"])
	}
}

func TestSMTPSettings_ManagerOnlyAndDemoBlocked(t *testing.T) {
	t.Run("leader forbidden", func(t *testing.T) {
		env := testutil.SetupTestEnv(t)
		h := newSMTPSettingsHandler(env, func(context.Context, notifications.SMTPConfig, notifications.Message) error {
			return nil
		})
		mountSMTPSettings(env, h)
		resp := postSMTPTest(t, env.ClientAs("leader-yggdrasil"), map[string]any{"use_custom_smtp": false})
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", resp.StatusCode)
		}
		resp.Body.Close()
	})

	t.Run("demo forbidden", func(t *testing.T) {
		env := testutil.SetupTestEnv(t)
		h := newSMTPSettingsHandler(env, func(context.Context, notifications.SMTPConfig, notifications.Message) error {
			return nil
		})
		h.DemoMode = true
		mountSMTPSettings(env, h)
		resp := postSMTPTest(t, env.ClientAs("manager-equipment"), map[string]any{"use_custom_smtp": false})
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", resp.StatusCode)
		}
		resp.Body.Close()
	})
}

func TestSMTPSettings_InvalidSystemConfigReturns400(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("SMTP_DEFAULT_HOST", "system.example.com")
	t.Setenv("SMTP_DEFAULT_FROM", "")
	h := newSMTPSettingsHandler(env, func(context.Context, notifications.SMTPConfig, notifications.Message) error {
		t.Fatal("send must not run for an invalid system config")
		return nil
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	resp := postSMTPTest(t, manager, map[string]any{"use_custom_smtp": false})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp, _ = manager.Get("/api/v1/group-settings")
	settings := decodeSettings(t, resp)
	if settings["smtp_host"] != "" {
		t.Errorf("invalid system config was persisted as custom SMTP: %v", settings["smtp_host"])
	}
}

func TestGroupSettings_DemoRejectsSMTPPortOnly(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	h := newSMTPSettingsHandler(env, func(context.Context, notifications.SMTPConfig, notifications.Message) error {
		return nil
	})
	h.DemoMode = true
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	b, _ := json.Marshal(map[string]any{"smtp_port": 2525})
	resp, _ := manager.Put("/api/v1/group-settings", bytes.NewReader(b))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestGroupSettings_PartialUpdateIgnoresInvalidLegacySMTP(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	h := newSMTPSettingsHandler(env, func(context.Context, notifications.SMTPConfig, notifications.Message) error {
		return nil
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	if _, err := env.Pool.Exec(context.Background(), `
		INSERT INTO group_settings (group_id, notification_email_from)
		VALUES ('766', 'not-an-email')
		ON CONFLICT (group_id) DO UPDATE SET notification_email_from = 'not-an-email'`); err != nil {
		t.Fatalf("seed invalid legacy value: %v", err)
	}

	b, _ := json.Marshal(map[string]any{"default_language": "en"})
	resp, _ := manager.Put("/api/v1/group-settings", bytes.NewReader(b))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp, _ = manager.Get("/api/v1/group-settings")
	settings := decodeSettings(t, resp)
	if settings["notification_email_from"] != "not-an-email" {
		t.Errorf("untouched legacy sender was normalized or cleared: %v", settings["notification_email_from"])
	}
	if settings["default_language"] != "en" {
		t.Errorf("default_language = %v", settings["default_language"])
	}
}

func TestSMTPSettings_PreservesExistingKeyWhenOmitted(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	t.Setenv("SETTINGS_ENCRYPTION_KEY", strings.Repeat("0", 63)+"1")
	h := newSMTPSettingsHandler(env, func(context.Context, notifications.SMTPConfig, notifications.Message) error {
		return nil
	})
	mountSMTPSettings(env, h)
	manager := env.ClientAs("manager-equipment")

	resp := postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"smtp_host":               "smtp.example.com",
		"smtp_port":               587,
		"smtp_tls":                "starttls",
		"smtp_user":               "apikey",
		"smtp_key":                "secret-key",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	first := decodeSettings(t, resp)
	masked := first["smtp_key_masked"]

	// Omit smtp_key: the existing key must be decrypted and preserved.
	resp = postSMTPTest(t, manager, map[string]any{
		"use_custom_smtp":         true,
		"notification_email_from": "karen@example.com",
		"smtp_host":               "smtp.example.com",
		"smtp_port":               587,
		"smtp_tls":                "starttls",
		"smtp_user":               "apikey",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on key preserve, got %d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(raw), "secret-key") {
		t.Error("plaintext SMTP key leaked into the response")
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if settings["smtp_key_set"] != true {
		t.Errorf("expected preserved key, got smtp_key_set=%v", settings["smtp_key_set"])
	}
	if settings["smtp_key_masked"] != masked {
		t.Errorf("masked key changed: %v -> %v", masked, settings["smtp_key_masked"])
	}
}

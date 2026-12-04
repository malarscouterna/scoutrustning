package notifications

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

type fakeSettingsReader struct {
	gs  db.GroupSetting
	err error
}

func (f fakeSettingsReader) GetGroupSettings(context.Context, string) (db.GroupSetting, error) {
	return f.gs, f.err
}

func TestResolveConfig_GroupWithoutPasswordUsesCustomSMTP(t *testing.T) {
	t.Setenv("SMTP_DEFAULT_HOST", "system.example.com")
	t.Setenv("SMTP_DEFAULT_FROM", "system@example.com")

	n := &SMTPNotifier{Q: fakeSettingsReader{gs: db.GroupSetting{
		SmtpHost:              "relay.example.com",
		SmtpPort:              25,
		SmtpTls:               "starttls",
		SmtpUser:              "",
		NotificationEmailFrom: "karen@example.com",
		NotificationFromName:  "Kåren",
	}}}

	cfg, err := n.ResolveConfig(context.Background(), "766")
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if cfg.Host != "relay.example.com" || cfg.Port != 25 {
		t.Errorf("host/port = %s:%d", cfg.Host, cfg.Port)
	}
	if cfg.User != "" || cfg.Password != "" {
		t.Errorf("expected no auth for an IP relay, got user=%q password set=%v", cfg.User, cfg.Password != "")
	}
	if cfg.From != "karen@example.com" || cfg.FromName != "Kåren" {
		t.Errorf("from = %q / %q", cfg.FromName, cfg.From)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("no-auth config should validate: %v", err)
	}
}

func TestResolveConfig_GroupDecryptFailureDoesNotFallBack(t *testing.T) {
	t.Setenv("SETTINGS_ENCRYPTION_KEY", strings.Repeat("0", 63)+"1")

	n := &SMTPNotifier{Q: fakeSettingsReader{gs: db.GroupSetting{
		SmtpHost:         "relay.example.com",
		SmtpPort:         587,
		SmtpTls:          "starttls",
		SmtpUser:         "apikey",
		SmtpKeyEncrypted: []byte("not-valid-ciphertext"),
	}}}

	_, err := n.ResolveConfig(context.Background(), "766")
	if err == nil {
		t.Fatal("expected a decryption error")
	}
	if !strings.Contains(err.Error(), "decrypt") {
		t.Errorf("error = %v, want decrypt context", err)
	}
}

func TestResolveConfig_SystemFallback(t *testing.T) {
	t.Setenv("SMTP_DEFAULT_HOST", "system.example.com")
	t.Setenv("SMTP_DEFAULT_FROM", "system@example.com")
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "")
	t.Setenv("SMTP_DEFAULT_TLS", "starttls")

	n := &SMTPNotifier{Q: fakeSettingsReader{err: pgx.ErrNoRows}}
	cfg, err := n.ResolveConfig(context.Background(), "766")
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if cfg.From != "system@example.com" || cfg.FromName != DefaultFromName {
		t.Errorf("from = %q / %q", cfg.FromName, cfg.From)
	}
}

func TestSplitFrom(t *testing.T) {
	tests := []struct {
		name, raw, display string
		wantAddr, wantName string
	}{
		{"bare address", "a@example.com", "", "a@example.com", ""},
		{"formatted", "Kåren <a@example.com>", "", "a@example.com", "Kåren"},
		{"explicit name wins", "a@example.com", "Scoutrustning Notis", "a@example.com", "Scoutrustning Notis"},
		{"empty", "", "", "", ""},
	}
	for _, tt := range tests {
		addr, name := SplitFrom(tt.raw, tt.display)
		if addr != tt.wantAddr || name != tt.wantName {
			t.Errorf("%s: got %q / %q, want %q / %q", tt.name, addr, name, tt.wantAddr, tt.wantName)
		}
	}
}

func TestEffectiveSender(t *testing.T) {
	t.Setenv("SMTP_DEFAULT_HOST", "system.example.com")
	t.Setenv("SMTP_DEFAULT_FROM", "system@example.com")
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "")

	source, from, _ := EffectiveSender(db.GroupSetting{SmtpHost: "relay.example.com", NotificationEmailFrom: "karen@example.com"})
	if source != "custom" || from != "karen@example.com" {
		t.Errorf("custom: got %q / %q", source, from)
	}
	source, from, name := EffectiveSender(db.GroupSetting{})
	if source != "system" || from != "system@example.com" || name != DefaultFromName {
		t.Errorf("system: got %q / %q / %q", source, from, name)
	}
	t.Setenv("SMTP_DEFAULT_HOST", "")
	if source, _, _ := EffectiveSender(db.GroupSetting{}); source != "none" {
		t.Errorf("none: got %q", source)
	}
}

package notifications

import (
	"context"
	"errors"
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

	cfg, source, err := n.ResolveConfig(context.Background(), "766")
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if source != SMTPSourceCustom {
		t.Errorf("source = %q, want custom", source)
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

	_, source, err := n.ResolveConfig(context.Background(), "766")
	if err == nil {
		t.Fatal("expected a decryption error")
	}
	if source != SMTPSourceCustom {
		t.Errorf("source = %q, want custom", source)
	}
	if !strings.Contains(err.Error(), "decrypt") {
		t.Errorf("error = %v, want decrypt context", err)
	}
}

func TestResolveConfig_GroupWithoutSenderParsesSystemFrom(t *testing.T) {
	t.Setenv("SMTP_DEFAULT_FROM", "Scoutrustning Notis <system@example.com>")
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "")

	n := &SMTPNotifier{Q: fakeSettingsReader{gs: db.GroupSetting{
		SmtpHost: "relay.example.com",
		SmtpPort: 25,
		SmtpTls:  "starttls",
	}}}

	cfg, source, err := n.ResolveConfig(context.Background(), "766")
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if source != SMTPSourceCustom {
		t.Errorf("source = %q, want custom", source)
	}
	if cfg.From != "system@example.com" {
		t.Errorf("from = %q, want parsed system address", cfg.From)
	}
	if cfg.FromName != "Scoutrustning Notis" {
		t.Errorf("from name = %q, want embedded system name", cfg.FromName)
	}
}

func TestResolveConfig_SystemFallback(t *testing.T) {
	t.Setenv("SMTP_DEFAULT_HOST", "system.example.com")
	t.Setenv("SMTP_DEFAULT_FROM", "system@example.com")
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "")
	t.Setenv("SMTP_DEFAULT_TLS", "starttls")

	n := &SMTPNotifier{Q: fakeSettingsReader{err: pgx.ErrNoRows}}
	cfg, source, err := n.ResolveConfig(context.Background(), "766")
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if source != SMTPSourceSystem {
		t.Errorf("source = %q, want system", source)
	}
	if cfg.From != "system@example.com" || cfg.FromName != DefaultFromName {
		t.Errorf("from = %q / %q", cfg.FromName, cfg.From)
	}
}

func TestResolveConfig_DatabaseErrorIsReported(t *testing.T) {
	boom := errors.New("database unavailable")
	n := &SMTPNotifier{Q: fakeSettingsReader{err: boom}}
	if _, _, err := n.ResolveConfig(context.Background(), "766"); !errors.Is(err, boom) {
		t.Fatalf("expected database error, got %v", err)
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

func TestBuildMessageFromHeader(t *testing.T) {
	m, err := buildMessage(SMTPConfig{From: "karen@example.com", FromName: "Scoutrustning Notis"}, Message{
		To:      "leader@example.com",
		Subject: "Test",
		Body:    "<p>Hej</p>",
	})
	if err != nil {
		t.Fatalf("buildMessage: %v", err)
	}
	from := m.GetFrom()
	if len(from) != 1 {
		t.Fatalf("expected one From address, got %d", len(from))
	}
	if from[0].Name != "Scoutrustning Notis" || from[0].Address != "karen@example.com" {
		t.Errorf("from = %q <%s>", from[0].Name, from[0].Address)
	}
}

func TestSystemFromNameDefault(t *testing.T) {
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "")
	if got := SystemFromName(); got != DefaultFromName {
		t.Errorf("SystemFromName = %q, want %q", got, DefaultFromName)
	}
	t.Setenv("SMTP_DEFAULT_FROM_NAME", "Egen avsändare")
	if got := SystemFromName(); got != "Egen avsändare" {
		t.Errorf("SystemFromName = %q, want override", got)
	}
}

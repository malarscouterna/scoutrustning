package notifications

import (
	"context"
	"errors"
	"fmt"
	netmail "net/mail"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/wneessen/go-mail"

	"github.com/malarscouterna/scoutrustning/api/internal/crypto"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// DefaultFromName is the display name used when neither the group nor the
// deployment configures one. It keeps notification emails recognisable even
// when a relay only provides a bare sender address.
const DefaultFromName = "Scoutrustning Notis"

// SMTPConfig holds resolved SMTP settings for a single send. From is a bare
// address; FromName is optional and rendered as the display name.
type SMTPConfig struct {
	From     string
	FromName string
	Host     string
	Port     int
	TLS      string // "starttls" or "tls"
	User     string
	Password string
}

// Validate checks the minimum needed to attempt a send. It deliberately does
// not require a username/password: IP-authenticated relays have neither.
func (c SMTPConfig) Validate() error {
	if strings.TrimSpace(c.Host) == "" {
		return errors.New("SMTP host is not configured")
	}
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid SMTP port %d", c.Port)
	}
	if strings.TrimSpace(c.From) == "" {
		return errors.New("sender address is not configured")
	}
	if _, err := netmail.ParseAddress(c.From); err != nil {
		return fmt.Errorf("invalid sender address: %w", err)
	}
	if c.TLS != "starttls" && c.TLS != "tls" {
		return fmt.Errorf("invalid SMTP TLS mode %q", c.TLS)
	}
	if c.User != "" && c.Password == "" {
		return errors.New("SMTP username is set but no password is configured")
	}
	return nil
}

// groupSettingsReader is the subset of db.Queries needed to resolve a group's
// SMTP config, so the resolver can be tested without a database.
type groupSettingsReader interface {
	GetGroupSettings(ctx context.Context, groupID string) (db.GroupSetting, error)
}

// SMTPNotifier sends email via SMTP. It resolves config per-send from msg.GroupID:
// per-group settings take precedence over system env vars.
type SMTPNotifier struct {
	Q groupSettingsReader
}

func (s *SMTPNotifier) Send(ctx context.Context, msg Message) error {
	cfg, err := s.ResolveConfig(ctx, msg.GroupID)
	if err != nil {
		return fmt.Errorf("smtp: no config available: %w", err)
	}
	return SendWithConfig(ctx, cfg, msg)
}

// ResolveConfig returns the effective SMTP config for a group. A group with a
// custom host always uses that host, even when no password/key is stored
// (IP-authenticated relays). A decryption failure is reported instead of
// silently falling back to the system account.
func (s *SMTPNotifier) ResolveConfig(ctx context.Context, groupID string) (SMTPConfig, error) {
	if groupID != "" && s.Q != nil {
		gs, err := s.Q.GetGroupSettings(ctx, groupID)
		switch {
		case err == nil && strings.TrimSpace(gs.SmtpHost) != "":
			cfg := groupSMTPConfig(gs)
			if len(gs.SmtpKeyEncrypted) > 0 && cfg.User != "" {
				key, err := crypto.Decrypt(gs.SmtpKeyEncrypted)
				if err != nil {
					return SMTPConfig{}, fmt.Errorf("decrypt group SMTP password: %w", err)
				}
				cfg.Password = string(key)
			}
			return cfg, nil
		case err != nil && !errors.Is(err, pgx.ErrNoRows):
			return SMTPConfig{}, fmt.Errorf("load group SMTP settings: %w", err)
		}
	}

	return SystemSMTPConfig()
}

// EffectiveSender reports which SMTP config a group sends with ("custom",
// "system" or "none") and its sender, without decrypting any key. Display
// metadata for the settings page; sends go through ResolveConfig.
func EffectiveSender(gs db.GroupSetting) (source, from, name string) {
	if strings.TrimSpace(gs.SmtpHost) != "" {
		cfg := groupSMTPConfig(gs)
		return "custom", cfg.From, cfg.FromName
	}
	if cfg, err := SystemSMTPConfig(); err == nil {
		return "system", cfg.From, cfg.FromName
	}
	return "none", "", ""
}

// SystemSMTPConfig reads the deployment-wide fallback from SMTP_DEFAULT_*.
func SystemSMTPConfig() (SMTPConfig, error) {
	host := strings.TrimSpace(os.Getenv("SMTP_DEFAULT_HOST"))
	if host == "" {
		return SMTPConfig{}, errors.New("SMTP_DEFAULT_HOST not set")
	}
	port := 587
	if p, err := strconv.Atoi(os.Getenv("SMTP_DEFAULT_PORT")); err == nil {
		port = p
	}
	from, name := SplitFrom(os.Getenv("SMTP_DEFAULT_FROM"), os.Getenv("SMTP_DEFAULT_FROM_NAME"))
	if name == "" {
		name = SystemFromName()
	}
	tls := os.Getenv("SMTP_DEFAULT_TLS")
	if tls == "" {
		tls = "starttls"
	}
	return SMTPConfig{
		From:     from,
		FromName: name,
		Host:     host,
		Port:     port,
		TLS:      tls,
		User:     os.Getenv("SMTP_DEFAULT_USER"),
		Password: os.Getenv("SMTP_DEFAULT_KEY"),
	}, nil
}

func groupSMTPConfig(gs db.GroupSetting) SMTPConfig {
	from, name := SplitFrom(gs.NotificationEmailFrom, gs.NotificationFromName)
	if from == "" {
		sysFrom, sysName := SplitFrom(os.Getenv("SMTP_DEFAULT_FROM"), os.Getenv("SMTP_DEFAULT_FROM_NAME"))
		from = sysFrom
		if name == "" {
			name = sysName
		}
	}
	if name == "" {
		name = SystemFromName()
	}
	port := int(gs.SmtpPort)
	if port == 0 {
		port = 587
	}
	tls := gs.SmtpTls
	if tls == "" {
		tls = "starttls"
	}
	return SMTPConfig{
		From:     from,
		FromName: name,
		Host:     strings.TrimSpace(gs.SmtpHost),
		Port:     port,
		TLS:      tls,
		User:     gs.SmtpUser,
	}
}

// SystemFromName returns the deployment-level display name, defaulting to
// DefaultFromName so every deployment gets a recognisable sender.
func SystemFromName() string {
	if v := strings.TrimSpace(os.Getenv("SMTP_DEFAULT_FROM_NAME")); v != "" {
		return v
	}
	return DefaultFromName
}

// SplitFrom accepts either a bare address or an RFC 5322 "Name <address>"
// value and returns the bare address plus the display name. An explicit name
// argument wins over a name embedded in raw.
func SplitFrom(raw, name string) (address, displayName string) {
	raw = strings.TrimSpace(raw)
	name = strings.TrimSpace(name)
	if raw == "" {
		return "", name
	}
	if addr, err := netmail.ParseAddress(raw); err == nil {
		if name == "" {
			name = strings.TrimSpace(addr.Name)
		}
		return addr.Address, name
	}
	return raw, name
}

// SendWithConfig sends one message using an explicit config. It is used by
// normal sends after resolution and by the settings test endpoint, which must
// try the submitted config before persisting it.
func SendWithConfig(ctx context.Context, cfg SMTPConfig, msg Message) error {
	if err := cfg.Validate(); err != nil {
		return err
	}

	m, err := buildMessage(cfg, msg)
	if err != nil {
		return err
	}

	opts := []mail.Option{
		mail.WithPort(cfg.Port),
		mail.WithTimeout(10 * time.Second),
	}
	if cfg.TLS == "tls" {
		// "tls" means implicit TLS on the configured port (typically 465).
		opts = append(opts, mail.WithSSL())
	} else {
		// "starttls" upgrades opportunistically and falls back to plain text
		// for relays that do not advertise STARTTLS.
		opts = append(opts, mail.WithTLSPolicy(mail.TLSOpportunistic))
	}
	if cfg.User != "" {
		opts = append(opts,
			mail.WithSMTPAuth(mail.SMTPAuthPlain),
			mail.WithUsername(cfg.User),
			mail.WithPassword(cfg.Password),
		)
	} else {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthNoAuth))
	}
	c, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return err
	}
	return c.DialAndSendWithContext(ctx, m)
}

func buildMessage(cfg SMTPConfig, msg Message) (*mail.Msg, error) {
	m := mail.NewMsg()
	if cfg.FromName != "" {
		if err := m.FromFormat(cfg.FromName, cfg.From); err != nil {
			return nil, err
		}
	} else {
		if err := m.From(cfg.From); err != nil {
			return nil, err
		}
	}
	if err := m.To(msg.To); err != nil {
		return nil, err
	}
	m.Subject(msg.Subject)
	m.SetBodyString(mail.TypeTextHTML, msg.Body)
	if msg.TextBody != "" {
		m.AddAlternativeString(mail.TypeTextPlain, msg.TextBody)
	}
	if msg.MessageID != "" {
		m.SetMessageIDWithValue(msg.MessageID)
	}
	if msg.InReplyTo != "" {
		m.SetGenHeader("In-Reply-To", "<"+msg.InReplyTo+">")
		m.SetGenHeader("References", "<"+msg.InReplyTo+">")
	}
	return m, nil
}

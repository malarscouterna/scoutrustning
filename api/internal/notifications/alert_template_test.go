package notifications

import (
	"strings"
	"testing"
	"time"
)

func TestRenderDomainAlertEmail(t *testing.T) {
	checked := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	verified := checked.Add(-24 * time.Hour)

	htmlBody, textBody := RenderDomainAlertEmail(DomainAlertEmailData{
		BaseURL:        "https://custom.example",
		Scope:          "Mälarscouterna (766)",
		Status:         "failing",
		Error:          "health check returned 502 Bad Gateway",
		CheckedAt:      checked,
		LastVerifiedAt: verified,
		CheckCommand:   "set-group-base-url --org-id=766 --check",
	})

	for _, want := range []string{
		"Domain check failed: https://custom.example",
		"https://custom.example",
		"Mälarscouterna (766)",
		"health check returned 502 Bad Gateway",
		"2026-12-03 10:00 UTC",
		"2026-12-02 10:00 UTC",
		"set-group-base-url --org-id=766 --check",
		"once per day",
	} {
		if !strings.Contains(htmlBody, want) {
			t.Errorf("HTML body missing %q", want)
		}
		if !strings.Contains(textBody, want) {
			t.Errorf("text body missing %q", want)
		}
	}
}

func TestRenderDomainAlertEmailPrimary(t *testing.T) {
	htmlBody, textBody := RenderDomainAlertEmail(DomainAlertEmailData{
		BaseURL:   "https://app.example",
		Scope:     "Primary domain (APP_BASE_URL)",
		Status:    "failed",
		Error:     "dial tcp: lookup app.example: no such host",
		CheckedAt: time.Now().UTC(),
		Primary:   true,
	})
	if !strings.Contains(htmlBody, "system SMTP fallback") || !strings.Contains(textBody, "system SMTP fallback") {
		t.Error("primary alert should mention the system SMTP fallback")
	}
	if strings.Contains(htmlBody, "custom domain is not active") {
		t.Error("primary alert should not describe custom-domain fallback")
	}
}

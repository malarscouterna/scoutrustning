package notifications

import (
	"strings"
	"testing"
	"time"

	"github.com/malarscouterna/scoutrustning/api/internal/domains"
)

func TestRenderDomainAlertEmail(t *testing.T) {
	checked := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	alert := domains.Alert{
		BaseURL:        "https://custom.example",
		GroupID:        "766",
		GroupName:      "Mälarscouterna",
		OrgType:        "group",
		OrgID:          "766",
		Status:         "failed",
		Error:          "health check returned 502 Bad Gateway",
		CheckedAt:      checked,
		LastVerifiedAt: checked.Add(-24 * time.Hour),
	}

	htmlBody, textBody := RenderDomainAlertEmail(alert, "/app/server")
	for _, want := range []string{
		"https://custom.example", "Mälarscouterna", "health check returned 502 Bad Gateway",
		"2026-12-03 10:00 UTC", "2026-12-02 10:00 UTC", "set-group-base-url --org-type=group --org-id=766 --check",
	} {
		if !strings.Contains(htmlBody, want) || !strings.Contains(textBody, want) {
			t.Errorf("alert missing %q in html or text", want)
		}
	}

	alert.Primary = true
	htmlBody, textBody = RenderDomainAlertEmail(alert, "/app/server")
	for _, body := range []string{htmlBody, textBody} {
		if !strings.Contains(body, "https://custom.example") || strings.Contains(body, "set-group-base-url") {
			t.Error("primary alert should show the URL but no per-org check command")
		}
	}
}

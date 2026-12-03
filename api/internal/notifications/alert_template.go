package notifications

import (
	"fmt"
	"html"
	"strings"
	"time"
)

// DomainAlertEmailData holds the platform-admin alert sent when a previously
// working domain (or APP_BASE_URL) fails its reachability check.
type DomainAlertEmailData struct {
	BaseURL        string
	Scope          string
	Status         string
	Error          string
	CheckedAt      time.Time
	LastVerifiedAt time.Time
	// CheckCommand is offered for custom domains; empty for the primary domain.
	CheckCommand string
	Primary      bool
}

// DomainAlertSubject returns the internal/technical admin subject.
func DomainAlertSubject(baseURL string) string {
	return fmt.Sprintf("Domain check failed: %s", baseURL)
}

// RenderDomainAlertEmail renders the alert through the same generic shell as the
// group signup admin email. It deliberately contains no link to the failing
// domain: if the domain is down, that link is broken too.
func RenderDomainAlertEmail(d DomainAlertEmailData) (htmlOut, textOut string) {
	lastVerified := "never"
	switch {
	case d.Primary && d.LastVerifiedAt.IsZero():
		lastVerified = "not tracked for the primary domain"
	case !d.LastVerifiedAt.IsZero():
		lastVerified = d.LastVerifiedAt.UTC().Format("2006-01-02 15:04 UTC")
	}

	rows := []struct{ label, value string }{
		{"Domain", d.BaseURL},
		{"Scope", d.Scope},
		{"Status", d.Status},
		{"Error", d.Error},
		{"Checked at", d.CheckedAt.UTC().Format("2006-01-02 15:04 UTC")},
		{"Last successful check", lastVerified},
	}

	var body strings.Builder
	for _, row := range rows {
		body.WriteString("<strong>" + html.EscapeString(row.label) + ":</strong> " + html.EscapeString(row.value) + "<br>")
	}
	if d.CheckCommand != "" {
		body.WriteString("<br>After fixing DNS, TLS or the reverse proxy, run:<br><code style=\"background:#f1f5f9;padding:2px 6px;border-radius:4px;\">" +
			html.EscapeString(d.CheckCommand) + "</code><br>")
	}
	switch {
	case d.Primary:
		body.WriteString("<br>The primary domain is used for the app, OAuth and notification links. ")
		body.WriteString("This alert is sent through the system SMTP fallback.")
	case d.Status == "degraded":
		body.WriteString("<br>This custom domain is still used for notification links. ")
		body.WriteString("After three consecutive failed checks it will fall back to APP_BASE_URL.")
	default:
		body.WriteString("<br>Notification links keep using APP_BASE_URL while this custom domain is not active.")
	}
	body.WriteString(" This alert repeats at most once per day while the failure continues.")

	title := DomainAlertSubject(d.BaseURL)
	replacer := strings.NewReplacer(
		"EMAIL_TITLE", html.EscapeString(title),
		"EMAIL_BODY_HTML", body.String(),
	)
	htmlOut = replacer.Replace(joinTemplate)

	var text strings.Builder
	text.WriteString(title + "\n\n")
	for _, row := range rows {
		text.WriteString(row.label + ": " + row.value + "\n")
	}
	if d.CheckCommand != "" {
		text.WriteString("\nAfter fixing DNS, TLS or the reverse proxy, run:\n" + d.CheckCommand + "\n")
	}
	switch {
	case d.Primary:
		text.WriteString("\nThe primary domain is used for the app, OAuth and notification links. This alert is sent through the system SMTP fallback.\n")
	case d.Status == "degraded":
		text.WriteString("\nThis custom domain is still used for notification links. After three consecutive failed checks it will fall back to APP_BASE_URL.\n")
	default:
		text.WriteString("\nNotification links keep using APP_BASE_URL while this custom domain is not active.\n")
	}
	text.WriteString("This alert repeats at most once per day while the failure continues.\n")
	textOut = text.String()
	return
}

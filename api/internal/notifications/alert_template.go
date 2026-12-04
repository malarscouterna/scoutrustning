package notifications

import (
	"fmt"
	"html"
	"strings"

	"github.com/malarscouterna/scoutrustning/api/internal/domains"
)

// DomainAlertSubject returns the internal/technical admin subject.
func DomainAlertSubject(baseURL string) string {
	return "Domain check failed: " + baseURL
}

// RenderDomainAlertEmail renders the platform-admin alert sent when a
// previously working domain (or APP_BASE_URL) fails its reachability check.
// It uses the same generic shell as the group signup admin email and
// deliberately contains no link to the failing domain. serverBinary is the
// path used in the suggested re-check command.
func RenderDomainAlertEmail(a domains.Alert, serverBinary string) (htmlOut, textOut string) {
	scope := "Primary domain (APP_BASE_URL)"
	checkCmd := ""
	if !a.Primary {
		scope = "Organisation " + a.GroupID
		if a.GroupName != "" {
			scope = fmt.Sprintf("%s (%s)", a.GroupName, a.GroupID)
		}
		if a.OrgType != "" && a.OrgID != "" {
			checkCmd = fmt.Sprintf("docker compose exec api %s set-group-base-url --org-type=%s --org-id=%s --check",
				serverBinary, a.OrgType, a.OrgID)
		}
	}

	lastVerified := "never"
	switch {
	case a.Primary && a.LastVerifiedAt.IsZero():
		lastVerified = "not tracked for the primary domain"
	case !a.LastVerifiedAt.IsZero():
		lastVerified = a.LastVerifiedAt.UTC().Format("2006-01-02 15:04 UTC")
	}

	note := "Notification links keep using APP_BASE_URL while this custom domain is not active."
	switch {
	case a.Primary:
		note = "The primary domain is used for the app, OAuth and notification links. This alert is sent through the system SMTP fallback."
	case a.Status == "degraded":
		note = "This custom domain is still used for notification links. After three consecutive failed checks it will fall back to APP_BASE_URL."
	}
	note += " This alert repeats at most once per day while the failure continues."

	rows := [][2]string{
		{"Domain", a.BaseURL},
		{"Scope", scope},
		{"Status", a.Status},
		{"Error", a.Error},
		{"Checked at", a.CheckedAt.UTC().Format("2006-01-02 15:04 UTC")},
		{"Last successful check", lastVerified},
	}
	const fixHint = "After fixing DNS, TLS or the reverse proxy, run:"
	title := DomainAlertSubject(a.BaseURL)

	var body, text strings.Builder
	text.WriteString(title + "\n\n")
	for _, row := range rows {
		body.WriteString("<strong>" + html.EscapeString(row[0]) + ":</strong> " + html.EscapeString(row[1]) + "<br>")
		text.WriteString(row[0] + ": " + row[1] + "\n")
	}
	if checkCmd != "" {
		body.WriteString("<br>" + fixHint + "<br><code style=\"background:#f1f5f9;padding:2px 6px;border-radius:4px;\">" +
			html.EscapeString(checkCmd) + "</code><br>")
		text.WriteString("\n" + fixHint + "\n" + checkCmd + "\n")
	}
	body.WriteString("<br>" + html.EscapeString(note))
	text.WriteString("\n" + note + "\n")

	htmlOut = strings.NewReplacer(
		"EMAIL_TITLE", html.EscapeString(title),
		"EMAIL_BODY_HTML", body.String(),
	).Replace(joinTemplate)
	return htmlOut, text.String()
}

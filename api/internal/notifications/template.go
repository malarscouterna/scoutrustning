package notifications

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/domains"
	"github.com/malarscouterna/scoutrustning/api/internal/i18n"
)

//go:embed templates/booking.html
var bookingTemplate string

//go:embed templates/issue.html
var issueTemplate string

//go:embed templates/test.html
var testTemplate string

// eventStyle holds banner and CTA colors for a notification event.
type eventStyle struct {
	bannerBG string
	bannerFG string
	ctaBG    string
}

var eventStyles = map[string]eventStyle{
	EventBookingNeedsApproval:       {bannerBG: "#fef3c7", bannerFG: "#92400e", ctaBG: "#d97706"},
	EventBookingSubmittedNoApproval: {bannerBG: "#dcfce7", bannerFG: "#008236", ctaBG: "#008236"},
	EventBookingConfirmed:           {bannerBG: "#dcfce7", bannerFG: "#008236", ctaBG: "#008236"},
	EventBookingRejected:            {bannerBG: "#ffe2e2", bannerFG: "#c10007", ctaBG: "#374b5a"},
	EventBookingCancelled:           {bannerBG: "#e5e5e6", bannerFG: "#585a5c", ctaBG: "#374b5a"},
	EventBookingReminder:            {bannerBG: "#e6eeff", bannerFG: "#003660", ctaBG: "#003660"},
	EventBookingOverdue:             {bannerBG: "#ffe2e2", bannerFG: "#c10007", ctaBG: "#d97706"},
	EventBookingArchiveWarning:      {bannerBG: "#fef3c7", bannerFG: "#92400e", ctaBG: "#d97706"},
	EventBookingItemBlocked:         {bannerBG: "#ffe2e2", bannerFG: "#c10007", ctaBG: "#374b5a"},
	EventBookingItemsChanged:        {bannerBG: "#e6eeff", bannerFG: "#003660", ctaBG: "#003660"},
	EventBookingCommented:           {bannerBG: "#e6eeff", bannerFG: "#003660", ctaBG: "#003660"},
	EventIssueCreated:               {bannerBG: "#fef3c7", bannerFG: "#92400e", ctaBG: "#d97706"},
	EventIssueAssignedToMe:          {bannerBG: "#e6eeff", bannerFG: "#003660", ctaBG: "#003660"},
	EventIssueResolved:              {bannerBG: "#dcfce7", bannerFG: "#008236", ctaBG: "#008236"},
	EventIssueCommented:             {bannerBG: "#e6eeff", bannerFG: "#003660", ctaBG: "#003660"},
}

// statusBadge holds inline colors for booking status badges.
type badgeColors struct {
	bg string
	fg string
}

var bookingStatusBadge = map[string]badgeColors{
	"submitted": {bg: "#fef3c7", fg: "#92400e"},
	"confirmed": {bg: "#dcfce7", fg: "#008236"},
	"picked_up": {bg: "#d0e0ff", fg: "#003660"},
	"rejected":  {bg: "#ffe2e2", fg: "#c10007"},
	"cancelled": {bg: "#e5e5e6", fg: "#585a5c"},
	"approved":  {bg: "#d0e0ff", fg: "#003660"},
	"draft":     {bg: "#e5e5e6", fg: "#585a5c"},
	"returned":  {bg: "#e5e5e6", fg: "#585a5c"},
}

var issueSeverityBadge = map[string]badgeColors{
	"usable":   {bg: "#fef3c7", fg: "#92400e"},
	"unusable": {bg: "#ffe2e2", fg: "#c10007"},
	"missing":  {bg: "#ffe2e2", fg: "#c10007"},
}

var issueStatusBadge = map[string]badgeColors{
	"open":        {bg: "#e6eeff", fg: "#003660"},
	"in_progress": {bg: "#fef9c3", fg: "#854d0e"},
	"resolved":    {bg: "#dcfce7", fg: "#008236"},
	"archived":    {bg: "#e5e5e6", fg: "#585a5c"},
}

// BookingEmailData holds all values needed to render a booking email.
type BookingEmailData struct {
	Event         string
	Lang          string
	RecipientName string
	GroupName     string
	LogoURL       string // PNG URL for email header; empty if no logo configured
	BaseURL       string
	BookingID     pgtype.UUID
	StartDate     pgtype.Date
	EndDate       pgtype.Date
	Status        string
	TeamName      string // empty if personal or external
	Title         string
	Items         []db.ListBookingItemsRow
	Events        []db.ListBookingEventsRow
	// Changes is only set for EventBookingItemsChanged; when present the email
	// renders the add/remove diff instead of the full item list.
	Changes BookingItemChanges
	// ArchiveDeadline is only set for EventBookingArchiveWarning; interpolated into
	// the email intro as an absolute date/time rather than a live countdown.
	ArchiveDeadline pgtype.Timestamptz
	// BlockedItemName is only set for EventBookingItemBlocked; the name of the
	// item that couldn't be swapped to an equivalent unit, interpolated into
	// the email intro. Deliberately does not name the late/other booker - see
	// docs/implementation/delayed-return-swap.md decision 4.
	BlockedItemName string
	// OwnerName is the booker's name, shown where a booking has no team.
	OwnerName string
	// Note is what someone did or wrote in the action being notified.
	Note *BookingNote
	// CopyKey overrides the event in subject, banner, intro and button texts.
	CopyKey string
	// Compact leaves out items, title and history: only the Note matters.
	Compact bool
	// Outcome is a short follow-up in a manager thread; the chat opener carries the Note heading.
	Outcome bool
}

// BookingNote is a person's action or message, e.g. "Godkänd av X" plus the reason.
type BookingNote struct {
	Key       string // i18n key taking {name}
	ActorName string
	Message   string
}

func (n BookingNote) heading(lang string) string {
	return i18n.T(lang, n.Key, map[string]string{"name": n.ActorName})
}

// owner is who the booking is for: the team, otherwise the booker.
func (d BookingEmailData) owner() string {
	if d.TeamName != "" {
		return d.TeamName
	}
	return d.OwnerName
}

func (d BookingEmailData) copyKey() string {
	if d.CopyKey != "" {
		return d.CopyKey
	}
	return d.Event
}

func (d BookingEmailData) subject() string {
	subject := i18n.T(d.Lang, "email_subject_"+d.copyKey())
	if owner := d.owner(); owner != "" {
		subject = owner + ": " + subject
	}
	return subject
}

// IssueEmailData holds all values needed to render an issue email.
type IssueEmailData struct {
	Event         string
	Lang          string
	RecipientName string
	GroupName     string
	LogoURL       string // PNG URL for email header; empty if no logo configured
	BaseURL       string
	IssueID       pgtype.UUID
	Title         string
	Severity      string
	Status        string
	Description   string
	ReporterName  string
	Events        []db.ListIssueEventsRow
}

// bookingIntroKey returns the i18n key for a booking email's intro text. The archive
// warning has distinct copy for a still-in-draft booking ("submit it") vs. one already
// rejected ("resubmit it"), since those need different actions from the reader.
func bookingIntroKey(d BookingEmailData) string {
	if d.Outcome {
		return "email_intro_" + d.copyKey()
	}
	if d.Event == EventBookingArchiveWarning {
		return "email_intro_" + d.Event + "_" + d.Status
	}
	if d.Event == EventBookingRejected && d.ArchiveDeadline.Valid {
		return "email_intro_" + d.Event + "_with_deadline"
	}
	return "email_intro_" + d.copyKey()
}

func renderBookingEmail(d BookingEmailData) (htmlOut, textOut string) {
	style := eventStyles[d.Event]
	if d.CopyKey == copyChangesNeedApproval {
		style = eventStyles[EventBookingNeedsApproval]
	}
	statusBadge := bookingStatusBadge[d.Status]
	if statusBadge.bg == "" {
		statusBadge = badgeColors{bg: "#e5e5e6", fg: "#585a5c"}
	}

	start := formatDate(d.Lang, d.StartDate)
	end := formatDate(d.Lang, d.EndDate)
	bookingURL := d.BaseURL + "/bookings/" + uuidString(d.BookingID)

	teamLabel, teamBG, teamFG := teamBadge(d.Lang, d.TeamName, d.OwnerName)
	itemsHTML := buildItemsHTML(d.Lang, d.Items)
	itemsHeadingKey := "email_items_heading"
	titleBlock := buildTitleBlock(d.Lang, d.Title)
	eventsBlock := buildBookingEventsHTML(d.Lang, d.Events)
	if d.Event == EventBookingItemsChanged {
		// The diff email stays minimal: only the item changes, no full packing
		// list or comment history.
		itemsHTML = buildItemChangesHTML(d.Lang, d.Changes)
		itemsHeadingKey = "email_changes_heading"
		titleBlock = ""
		eventsBlock = ""
	}

	itemsHeading := i18n.T(d.Lang, itemsHeadingKey)
	if d.Compact {
		itemsHTML, itemsHeading, titleBlock, eventsBlock = "", "", "", ""
	}
	if d.Note != nil {
		titleBlock = buildNoteBlock(d.Lang, *d.Note) + titleBlock
	}

	bannerLabel := i18n.T(d.Lang, "email_banner_"+d.copyKey())
	if owner := d.owner(); owner != "" {
		bannerLabel = owner + ": " + bannerLabel
	}

	logoHdr := logoHeader(d.LogoURL, d.GroupName)
	replacer := strings.NewReplacer(
		"EMAIL_RECIPIENT_NAME", html.EscapeString(d.RecipientName),
		"EMAIL_LOGO_HEADER", logoHdr,
		"EMAIL_GROUP_NAME", html.EscapeString(d.GroupName),
		"EMAIL_BANNER_LABEL", html.EscapeString(bannerLabel),
		"EMAIL_BANNER_BG", style.bannerBG,
		"EMAIL_BANNER_FG", style.bannerFG,
		"EMAIL_INTRO", html.EscapeString(i18n.T(d.Lang, bookingIntroKey(d), map[string]string{"deadline": formatDateTime(d.Lang, d.ArchiveDeadline), "item_name": d.BlockedItemName})),
		"EMAIL_START_DATE", html.EscapeString(start),
		"EMAIL_END_DATE", html.EscapeString(end),
		"EMAIL_TEAM_LABEL", html.EscapeString(teamLabel),
		"EMAIL_TEAM_BG", teamBG,
		"EMAIL_TEAM_FG", teamFG,
		"EMAIL_STATUS", html.EscapeString(i18n.T(d.Lang, "booking_status_"+d.Status)),
		"EMAIL_STATUS_BG", statusBadge.bg,
		"EMAIL_STATUS_FG", statusBadge.fg,
		"EMAIL_ITEMS_HEADING", html.EscapeString(itemsHeading),
		"EMAIL_ITEMS_HTML", itemsHTML,
		"EMAIL_TITLE_BLOCK", titleBlock,
		"EMAIL_BOOKING_EVENTS_BLOCK", eventsBlock,
		"EMAIL_CTA_LABEL", html.EscapeString(i18n.T(d.Lang, "email_cta_"+d.copyKey())),
		"EMAIL_CTA_URL", bookingURL,
		"EMAIL_CTA_BG", style.ctaBG,
		"EMAIL_UNSUBSCRIBE_URL", d.BaseURL+"/settings/profile",
		"EMAIL_FOOTER_UNSUBSCRIBE", html.EscapeString(i18n.T(d.Lang, "email_footer_unsubscribe")),
	)

	htmlOut = replacer.Replace(bookingTemplate)
	textOut = buildBookingText(d, bannerLabel, start, end, teamLabel, bookingURL)
	return
}

func renderIssueEmail(d IssueEmailData) (htmlOut, textOut string) {
	style := eventStyles[d.Event]
	sevBadge := issueSeverityBadge[d.Severity]
	if sevBadge.bg == "" {
		sevBadge = badgeColors{bg: "#e5e5e6", fg: "#585a5c"}
	}
	stBadge := issueStatusBadge[d.Status]
	if stBadge.bg == "" {
		stBadge = badgeColors{bg: "#e5e5e6", fg: "#585a5c"}
	}

	issueURL := d.BaseURL + "/issues/" + uuidString(d.IssueID)
	desc := truncate(d.Description, 300)

	replacer := strings.NewReplacer(
		"EMAIL_RECIPIENT_NAME", html.EscapeString(d.RecipientName),
		"EMAIL_LOGO_HEADER", logoHeader(d.LogoURL, d.GroupName),
		"EMAIL_GROUP_NAME", html.EscapeString(d.GroupName),
		"EMAIL_BANNER_LABEL", html.EscapeString(i18n.T(d.Lang, "email_banner_"+d.Event)),
		"EMAIL_BANNER_BG", style.bannerBG,
		"EMAIL_BANNER_FG", style.bannerFG,
		"EMAIL_INTRO", html.EscapeString(i18n.T(d.Lang, "email_intro_"+d.Event)),
		"EMAIL_ISSUE_TITLE", html.EscapeString(d.Title),
		"EMAIL_SEVERITY", html.EscapeString(i18n.T(d.Lang, "issue_severity_"+d.Severity)),
		"EMAIL_SEVERITY_BG", sevBadge.bg,
		"EMAIL_SEVERITY_FG", sevBadge.fg,
		"EMAIL_ISSUE_STATUS", html.EscapeString(i18n.T(d.Lang, "issue_status_"+d.Status)),
		"EMAIL_ISSUE_STATUS_BG", stBadge.bg,
		"EMAIL_ISSUE_STATUS_FG", stBadge.fg,
		"EMAIL_DESCRIPTION", html.EscapeString(desc),
		"EMAIL_REPORTER_LINE", html.EscapeString(i18n.T(d.Lang, "email_reporter_line", map[string]string{"name": d.ReporterName})),
		"EMAIL_EVENTS_HTML", buildEventsHTML(d.Lang, d.Events),
		"EMAIL_EVENTS_HEADING", html.EscapeString(i18n.T(d.Lang, "email_events_heading")),
		"EMAIL_CTA_LABEL", html.EscapeString(i18n.T(d.Lang, "email_cta_"+d.Event)),
		"EMAIL_CTA_URL", issueURL,
		"EMAIL_CTA_BG", style.ctaBG,
		"EMAIL_UNSUBSCRIBE_URL", d.BaseURL+"/settings/profile",
		"EMAIL_FOOTER_UNSUBSCRIBE", html.EscapeString(i18n.T(d.Lang, "email_footer_unsubscribe")),
	)

	htmlOut = replacer.Replace(issueTemplate)
	textOut = buildIssueText(d, desc, issueURL)
	return
}

// RenderTestEmail renders the branded test notification email.
func RenderTestEmail(lang, recipientName, groupName, logoURL, baseURL string) (htmlOut, textOut string) {
	bodyText := i18n.T(lang, "notif_test_email")
	unsubLabel := i18n.T(lang, "email_footer_unsubscribe")
	bannerLabel := i18n.T(lang, "email_banner_test_email")
	ctaLabel := i18n.T(lang, "email_cta_open_settings")

	replacer := strings.NewReplacer(
		"EMAIL_RECIPIENT_NAME", html.EscapeString(recipientName),
		"EMAIL_LOGO_HEADER", logoHeader(logoURL, groupName),
		"EMAIL_GROUP_NAME", html.EscapeString(groupName),
		"EMAIL_BANNER_LABEL", html.EscapeString(bannerLabel),
		"EMAIL_BODY", html.EscapeString(bodyText),
		"EMAIL_CTA_URL", baseURL+"/settings/profile",
		"EMAIL_CTA_LABEL", html.EscapeString(ctaLabel),
		"EMAIL_UNSUBSCRIBE_URL", baseURL+"/settings/profile",
		"EMAIL_FOOTER_UNSUBSCRIBE", html.EscapeString(unsubLabel),
	)

	htmlOut = replacer.Replace(testTemplate)
	textOut = fmt.Sprintf("%s\n\n%s: %s/settings/profile", bodyText, unsubLabel, baseURL)
	return
}

// fetchBookingEmailData loads group name, team name, and items for a booking.
func fetchBookingEmailData(ctx context.Context, q *db.Queries, b db.Booking, event, lang, recipientName, baseURL string) BookingEmailData {
	group, _ := q.GetGroup(ctx, b.GroupID)

	// Per-group custom domain when verified and active; baseURL is the
	// deployment-wide APP_BASE_URL fallback.
	effectiveBaseURL := baseURL
	settings, settingsErr := q.GetGroupSettings(ctx, b.GroupID)
	if settingsErr == nil {
		effectiveBaseURL = domains.FromGroupSetting(settings).Effective(baseURL)
	}

	var teamName string
	if b.UsedByTeamID.Valid {
		if t, err := q.GetTeam(ctx, db.GetTeamParams{ID: b.UsedByTeamID, GroupID: b.GroupID}); err == nil {
			teamName = t.Name
		}
	}

	var ownerName string
	if u, err := q.GetUser(ctx, db.GetUserParams{ID: b.CreatedBy, GroupID: b.GroupID}); err == nil {
		ownerName = u.Name
	}

	items, _ := q.ListBookingItems(ctx, db.ListBookingItemsParams{BookingID: b.ID, GroupID: b.GroupID})
	events, _ := q.ListBookingEvents(ctx, db.ListBookingEventsParams{BookingID: b.ID, GroupID: b.GroupID})

	// The rejection email tells the recipient how long they have to resubmit before the
	// booking auto-archives (docs/implementation/pre-release.md "Booking auto-archive setting") - b.UpdatedAt
	// is already the fresh rejected-status timestamp by the time this runs (Reject sets it
	// before calling SendBookingRejected), so the deadline is exact, not an approximation.
	var archiveDeadline pgtype.Timestamptz
	if event == EventBookingRejected && settingsErr == nil && settings.RejectedArchiveDays > 0 {
		archiveDeadline = pgtype.Timestamptz{
			Time:  b.UpdatedAt.Time.AddDate(0, 0, int(settings.RejectedArchiveDays)),
			Valid: true,
		}
	}

	return BookingEmailData{
		Event:           event,
		Lang:            lang,
		RecipientName:   recipientName,
		GroupName:       group.Name,
		LogoURL:         GroupLogoURL(ctx, q, b.GroupID, effectiveBaseURL),
		BaseURL:         effectiveBaseURL,
		BookingID:       b.ID,
		StartDate:       b.StartDate,
		EndDate:         b.EndDate,
		Status:          b.Status,
		TeamName:        teamName,
		OwnerName:       ownerName,
		Title:           b.Title,
		Items:           items,
		Events:          events,
		ArchiveDeadline: archiveDeadline,
	}
}

// fetchIssueEmailData loads group name, reporter name, and event history for an issue.
func fetchIssueEmailData(ctx context.Context, q *db.Queries, issue db.IssueReport, event, lang, recipientName, baseURL string) IssueEmailData {
	group, _ := q.GetGroup(ctx, issue.GroupID)

	effectiveBaseURL := baseURL
	if settings, err := q.GetGroupSettings(ctx, issue.GroupID); err == nil {
		effectiveBaseURL = domains.FromGroupSetting(settings).Effective(baseURL)
	}

	var reporterName string
	if u, err := q.GetUser(ctx, db.GetUserParams{ID: issue.ReporterID, GroupID: issue.GroupID}); err == nil {
		reporterName = u.Name
	}

	allEvents, _ := q.ListIssueEvents(ctx, db.ListIssueEventsParams{IssueID: issue.ID, GroupID: issue.GroupID})
	// The first event is the creation comment, which duplicates issue.Description shown in the card above.
	// Skip it so the history section only shows subsequent activity.
	events := allEvents
	if len(allEvents) > 0 && allEvents[0].EventType == "comment" && allEvents[0].Description == issue.Description {
		events = allEvents[1:]
	}

	return IssueEmailData{
		Event:         event,
		Lang:          lang,
		RecipientName: recipientName,
		GroupName:     group.Name,
		LogoURL:       GroupLogoURL(ctx, q, issue.GroupID, effectiveBaseURL),
		BaseURL:       effectiveBaseURL,
		IssueID:       issue.ID,
		Title:         issue.Title,
		Severity:      issue.Severity,
		Status:        issue.Status,
		Description:   issue.Description,
		ReporterName:  reporterName,
		Events:        events,
	}
}

// --- Helpers ---

// GroupLogoURL returns the absolute PNG logo URL for a group, or empty string if none set.
func GroupLogoURL(ctx context.Context, q *db.Queries, groupID, baseURL string) string {
	fileID, err := q.GetGroupLogoFileID(ctx, groupID)
	if err != nil || !fileID.Valid {
		return ""
	}
	return baseURL + "/api/v1/public/groups/" + groupID + "/logo.png"
}

// logoHeader returns an <img> tag for the logo (email PNG variant) when logoURL is set,
// or the HTML-escaped group name otherwise. Substituted into EMAIL_LOGO_HEADER.
func logoHeader(logoURL, groupName string) string {
	if logoURL == "" {
		return html.EscapeString(groupName)
	}
	return `<img src="` + html.EscapeString(logoURL) + `" style="height:50px;max-width:280px;display:block;" alt="` + html.EscapeString(groupName) + `">`
}

func formatDate(lang string, d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	t := d.Time
	if lang == "en" {
		return fmt.Sprintf("%d %s %d", t.Day(), t.Month().String()[:3], t.Year())
	}
	months := []string{"jan", "feb", "mar", "apr", "maj", "jun", "jul", "aug", "sep", "okt", "nov", "dec"}
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year())
}

// formatDateTime formats an absolute deadline (day + time), used instead of a live
// countdown in emails since a decaying "X hours left" number goes stale by the time
// the recipient reads it.
func formatDateTime(lang string, ts pgtype.Timestamptz) string {
	if !ts.Valid {
		return ""
	}
	return fmt.Sprintf("%s %02d:%02d", formatDate(lang, pgtype.Date{Time: ts.Time, Valid: true}), ts.Time.Hour(), ts.Time.Minute())
}

func uuidString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func teamBadge(lang, teamName, ownerName string) (label, bg, fg string) {
	if teamName != "" {
		return teamName, "#e6eeff", "#003660"
	}
	if ownerName != "" {
		return ownerName, "#e5e5e6", "#585a5c"
	}
	return i18n.T(lang, "email_personal_booking"), "#e5e5e6", "#585a5c"
}

func buildNoteBlock(lang string, note BookingNote) string {
	message := ""
	if note.Message != "" {
		message = `<br><span style="color:#608199">` + html.EscapeString(note.Message) + `</span>`
	}
	return fmt.Sprintf(
		`<div style="padding-top:16px;border-top:1px solid #d7e4f0;margin-top:8px"><span style="font-weight:600;color:#374b5a">%s</span>%s</div>`,
		html.EscapeString(note.heading(lang)), message,
	)
}

// articleStatusBadge returns inline-style colors for an article status badge, matching BookingItemsList.svelte.
var articleStatusBadge = map[string]badgeColors{
	"ok":                {"#dcfce7", "#008236"},
	"reported_usable":   {"#fef3c7", "#c2410c"},
	"reported_unusable": {"#ffe2e2", "#c10007"},
	"incoming":          {"#e6eeff", "#003660"},
	"under_repair":      {"#f4f4f5", "#52525b"},
	"lost":              {"#ffe2e2", "#c10007"},
	"archived":          {"#f4f4f5", "#52525b"},
}

// itemGroup holds the items sharing a commercial name within a location.
type itemGroup struct {
	commercialName      string
	individuallyTracked bool
	items               []db.ListBookingItemsRow
}

// itemName is the product name an item is listed under, or the article's own
// name when it has no product name.
func itemName(it db.ListBookingItemsRow) string {
	if it.CommercialName != "" {
		return it.CommercialName
	}
	return it.CommonName
}

// buildItemsHTML renders the booking item list as card-style HTML, mirroring BookingItemsList.svelte.
// Layout: location label → per-commercial-name card (neutral header + rows).
// For individually tracked: one row per item showing common_name + place.
// For quantity tracked: colored status badge rows with counts.
func buildItemsHTML(lang string, items []db.ListBookingItemsRow) string {
	if len(items) == 0 {
		return ""
	}

	// Build location → groups structure, preserving DB order.
	type locKey = string
	var locOrder []string
	locGroups := map[locKey][]*itemGroup{}
	groupIndex := map[string]*itemGroup{} // key = commercialName+"||"+locationName

	for i := range items {
		it := &items[i]
		name := itemName(*it)
		gKey := name + "||" + it.LocationName
		g, ok := groupIndex[gKey]
		if !ok {
			g = &itemGroup{commercialName: name, individuallyTracked: it.IndividuallyTracked}
			groupIndex[gKey] = g
			if _, seen := locGroups[it.LocationName]; !seen {
				locOrder = append(locOrder, it.LocationName)
			}
			locGroups[it.LocationName] = append(locGroups[it.LocationName], g)
		}
		g.items = append(g.items, *it)
	}

	var b strings.Builder
	for li, loc := range locOrder {
		if li > 0 {
			b.WriteString(`<div style="height:12px"></div>`)
		}
		// Location header
		fmt.Fprintf(&b,
			`<div style="font-size:11px;font-weight:700;color:#608199;text-transform:uppercase;letter-spacing:0.06em;margin-bottom:4px">%s</div>`,
			html.EscapeString(loc),
		)
		for _, g := range locGroups[loc] {
			count := len(g.items)
			// Card
			b.WriteString(`<table width="100%" cellpadding="0" cellspacing="0" style="border:1px solid #d7e4f0;margin-bottom:6px;border-collapse:collapse">`)
			// Card header
			fmt.Fprintf(&b,
				`<tr><td style="background:#f0f4f8;padding:6px 10px;font-weight:600;color:#131d24;font-size:14px">%s`+
					`<span style="float:right;color:#608199;font-size:13px;font-weight:400">%d st</span></td></tr>`,
				html.EscapeString(g.commercialName), count,
			)
			if g.individuallyTracked {
				for j, it := range g.items {
					borderStyle := ""
					if j > 0 {
						borderStyle = "border-top:1px solid #eef2f7;"
					}
					commonName := html.EscapeString(it.CommonName)
					place := ""
					if it.Place != "" {
						place = fmt.Sprintf(`<span style="color:#608199;margin-left:10px;font-size:13px">%s</span>`, html.EscapeString(it.Place))
					}
					fmt.Fprintf(&b,
						`<tr><td style="padding:5px 10px;font-size:14px;%s">%s%s</td></tr>`,
						borderStyle, commonName, place,
					)
				}
			} else {
				// Group by article_status
				statusCount := map[string]int{}
				var statusOrder []string
				for _, it := range g.items {
					if _, seen := statusCount[it.ArticleStatus]; !seen {
						statusOrder = append(statusOrder, it.ArticleStatus)
					}
					statusCount[it.ArticleStatus]++
				}
				b.WriteString(`<tr><td style="padding:7px 10px">`)
				for si, st := range statusOrder {
					if si > 0 {
						b.WriteString(" ")
					}
					colors, ok := articleStatusBadge[st]
					if !ok {
						colors = badgeColors{bg: "#f4f4f5", fg: "#52525b"}
					}
					label := i18n.T(lang, "article_status_"+st)
					fmt.Fprintf(&b,
						`<span style="background:%s;color:%s;font-size:12px;padding:2px 7px;border-radius:4px">&times;%d %s</span>`,
						colors.bg, colors.fg, statusCount[st], html.EscapeString(label),
					)
				}
				b.WriteString(`</td></tr>`)
			}
			b.WriteString(`</table>`)
		}
	}
	return b.String()
}

// buildItemChangesHTML renders the submitted item diff as compact cards:
// one row per item type, grouped into added and removed sections.
func buildItemChangesHTML(lang string, changes BookingItemChanges) string {
	if changes.IsEmpty() {
		return ""
	}

	var b strings.Builder
	writeSection := func(headingKey, headingColor string, items []ItemChange) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&b,
			`<div style="font-size:11px;font-weight:700;color:%s;text-transform:uppercase;letter-spacing:0.06em;margin-bottom:4px">%s</div>`,
			headingColor, html.EscapeString(i18n.T(lang, headingKey)),
		)
		for _, it := range items {
			location := ""
			if it.LocationName != "" {
				location = fmt.Sprintf(
					`<span style="color:#608199;font-size:13px;margin-left:8px">%s</span>`,
					html.EscapeString(it.LocationName),
				)
			}
			fmt.Fprintf(&b,
				`<table width="100%%" cellpadding="0" cellspacing="0" style="border:1px solid #d7e4f0;margin-bottom:6px;border-collapse:collapse">`+
					`<tr><td style="padding:6px 10px;font-size:14px;color:#131d24">%s%s`+
					`<span style="float:right;color:#608199;font-size:13px;font-weight:400">%d st</span></td></tr></table>`,
				html.EscapeString(it.CommercialName), location, it.Count,
			)
		}
		b.WriteString(`<div style="height:10px"></div>`)
	}

	writeSection("email_changes_added_heading", "#008236", changes.Added)
	writeSection("email_changes_removed_heading", "#c10007", changes.Removed)
	return b.String()
}

// buildEventsHTML renders the issue event history as HTML.
func buildEventsHTML(lang string, events []db.ListIssueEventsRow) string {
	if len(events) == 0 {
		return ""
	}
	var b strings.Builder
	for _, ev := range events {
		var ts string
		if ev.CreatedAt.Valid {
			ts = ev.CreatedAt.Time.Format("2 jan 2006 15:04")
		}
		header := fmt.Sprintf(
			`<span style="color:#608199;font-size:12px">%s &mdash; %s</span>`,
			html.EscapeString(ts),
			html.EscapeString(ev.ActorName),
		)

		var label string
		switch ev.EventType {
		case "comment":
			label = ""
		default:
			label = i18n.T(lang, "issue_event_type_"+ev.EventType)
			if label == "issue_event_type_"+ev.EventType {
				label = ev.EventType // fallback to raw value
			}
			label = `<span style="font-size:13px;font-style:italic;color:#374b5a">` + html.EscapeString(label) + `</span><br>`
		}

		b.WriteString(header)
		b.WriteString("<br>")
		if label != "" {
			b.WriteString(label)
		}
		if ev.Description != "" {
			b.WriteString(html.EscapeString(ev.Description))
			b.WriteString("<br>")
		}
		b.WriteString("<br>")
	}
	return strings.TrimSuffix(b.String(), "<br>")
}

// buildTitleBlock renders the booking title section as a self-contained HTML block, or empty string.
func buildTitleBlock(lang, title string) string {
	if title == "" {
		return ""
	}
	heading := html.EscapeString(i18n.T(lang, "email_booking_title_heading"))
	return fmt.Sprintf(
		`<div style="padding-top:16px;border-top:1px solid #d7e4f0;margin-top:8px"><span style="font-weight:600;color:#374b5a">%s</span><br><span style="color:#608199">%s</span></div>`,
		heading, html.EscapeString(title),
	)
}

// eventActor names who is behind a booking event: the system for automatic
// actions (metadata "system"), otherwise the acting user.
func eventActor(lang string, ev db.ListBookingEventsRow) string {
	var metadata struct {
		System bool `json:"system"`
	}
	if json.Unmarshal(ev.Metadata, &metadata) == nil && metadata.System {
		return i18n.T(lang, "page_booking_system_actor")
	}
	return ev.ActorName
}

// hasNotes reports whether events contains at least one user-written note.
func hasNotes(events []db.ListBookingEventsRow) bool {
	for _, ev := range events {
		if ev.EventType == "note" {
			return true
		}
	}
	return false
}

// buildBookingEventsHTML renders the full booking event thread block (heading + events) as HTML,
// or empty string when there are no user notes.
func buildBookingEventsHTML(lang string, events []db.ListBookingEventsRow) string {
	if !hasNotes(events) {
		return ""
	}
	heading := html.EscapeString(i18n.T(lang, "email_booking_events_heading"))
	var b strings.Builder
	fmt.Fprintf(&b,
		`<div style="padding-top:16px;border-top:1px solid #d7e4f0;margin-top:8px"><span style="font-weight:600;color:#374b5a">%s</span></div>`,
		heading,
	)
	for _, ev := range events {
		var ts string
		if ev.CreatedAt.Valid {
			ts = ev.CreatedAt.Time.Format("2 jan 2006 15:04")
		}
		header := fmt.Sprintf(
			`<span style="color:#608199;font-size:12px">%s &mdash; %s</span>`,
			html.EscapeString(ts),
			html.EscapeString(eventActor(lang, ev)),
		)
		b.WriteString(header)
		b.WriteString("<br>")
		if ev.EventType == "note" {
			b.WriteString(html.EscapeString(ev.Message))
			b.WriteString("<br>")
		} else {
			label := i18n.T(lang, "page_booking_event_"+ev.EventType)
			if label == "page_booking_event_"+ev.EventType {
				label = ev.EventType
			}
			fmt.Fprintf(&b,
				`<span style="font-size:13px;font-style:italic;color:#374b5a">%s</span><br>`,
				html.EscapeString(label),
			)
			if ev.Message != "" {
				b.WriteString(html.EscapeString(ev.Message))
				b.WriteString("<br>")
			}
		}
		b.WriteString("<br>")
	}
	return strings.TrimSuffix(b.String(), "<br>")
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "..."
}

// buildBookingText constructs the plain-text version of a booking email.
func buildBookingText(d BookingEmailData, bannerLabel, start, end, teamLabel, bookingURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", bannerLabel)
	fmt.Fprintf(&b, "Hej %s,\n\n", d.RecipientName)
	fmt.Fprintf(&b, "%s\n\n", i18n.T(d.Lang, bookingIntroKey(d), map[string]string{"deadline": formatDateTime(d.Lang, d.ArchiveDeadline), "item_name": d.BlockedItemName}))
	if d.Note != nil {
		fmt.Fprintf(&b, "%s\n", d.Note.heading(d.Lang))
		if d.Note.Message != "" {
			fmt.Fprintf(&b, "%s\n", d.Note.Message)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%s - %s\n", start, end)
	fmt.Fprintf(&b, "%s  |  %s\n\n", teamLabel, i18n.T(d.Lang, "booking_status_"+d.Status))
	if d.Compact {
		// Only the note above.
	} else if d.Event == EventBookingItemsChanged {
		fmt.Fprintf(&b, "%s\n", i18n.T(d.Lang, "email_changes_heading"))
		writeChangesTextSection(&b, d.Lang, "email_changes_added_heading", d.Changes.Added)
		writeChangesTextSection(&b, d.Lang, "email_changes_removed_heading", d.Changes.Removed)
		b.WriteString("\n")
	} else if len(d.Items) > 0 {
		fmt.Fprintf(&b, "%s\n", i18n.T(d.Lang, "email_items_heading"))
		curLoc := ""
		for _, it := range d.Items {
			if it.LocationName != curLoc {
				curLoc = it.LocationName
				fmt.Fprintf(&b, "  [%s]\n", it.LocationName)
			}
			if it.IndividuallyTracked {
				name := itemName(it)
				if it.CommercialName != "" && it.CommonName != "" {
					name += " – " + it.CommonName
				}
				if it.Place != "" {
					name += " (" + it.Place + ")"
				}
				fmt.Fprintf(&b, "  - %s\n", name)
			} else {
				fmt.Fprintf(&b, "  - %s\n", itemName(it))
			}
		}
		b.WriteString("\n")
	}
	if !d.Compact && d.Event != EventBookingItemsChanged && d.Title != "" {
		fmt.Fprintf(&b, "%s\n%s\n\n", i18n.T(d.Lang, "email_booking_title_heading"), d.Title)
	}
	if !d.Compact && d.Event != EventBookingItemsChanged && hasNotes(d.Events) {
		fmt.Fprintf(&b, "%s\n", i18n.T(d.Lang, "email_booking_events_heading"))
		for _, ev := range d.Events {
			var ts string
			if ev.CreatedAt.Valid {
				ts = ev.CreatedAt.Time.Format("2 jan 2006 15:04")
			}
			if ev.EventType == "note" {
				fmt.Fprintf(&b, "  %s — %s\n  %s\n\n", ts, ev.ActorName, ev.Message)
			} else {
				label := i18n.T(d.Lang, "page_booking_event_"+ev.EventType)
				fmt.Fprintf(&b, "  %s — %s: %s\n", ts, eventActor(d.Lang, ev), label)
				if ev.Message != "" {
					fmt.Fprintf(&b, "  %s\n", ev.Message)
				}
				b.WriteString("\n")
			}
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%s: %s\n\n", i18n.T(d.Lang, "email_cta_"+d.copyKey()), bookingURL)
	fmt.Fprintf(&b, "---\n%s\n%s: %s\n", d.GroupName, i18n.T(d.Lang, "email_footer_unsubscribe"), d.BaseURL+"/settings/profile")
	return b.String()
}

// BookingOpenerText returns a compact GChat opener for a booking event.
// Uses <URL|text> syntax so Google Chat renders the title as a clickable link.
func BookingOpenerText(d BookingEmailData) string {
	prefix := d.owner()
	if prefix == "" {
		prefix = d.GroupName
	}
	heading := "Bokning för"
	if d.Event == EventBookingItemsChanged {
		heading = "Bokning uppdaterad för"
	}
	bookingURL := d.BaseURL + "/bookings/" + uuidString(d.BookingID)
	link := fmt.Sprintf("<%s|%s %s - %s–%s>", bookingURL, heading, prefix, formatDate(d.Lang, d.StartDate), formatDate(d.Lang, d.EndDate))
	if d.Outcome && d.Note != nil {
		return link + " · " + d.Note.heading(d.Lang)
	}
	return fmt.Sprintf("%s · %d artiklar · %s", link, len(d.Items), i18n.T(d.Lang, "booking_status_"+d.Status))
}

// BookingDetailText returns the GChat detail reply for a booking: the note, then
// the items or item changes. The link is in the opener; no need to repeat it here.
func BookingDetailText(d BookingEmailData) string {
	var b strings.Builder
	if d.Outcome {
		if d.Note != nil {
			b.WriteString(d.Note.Message)
		}
		return b.String()
	}
	if d.Note != nil {
		fmt.Fprintf(&b, "*%s*\n", d.Note.heading(d.Lang))
		if d.Note.Message != "" {
			fmt.Fprintf(&b, "%s\n", d.Note.Message)
		}
		b.WriteString("\n")
	}
	if d.Compact {
		return strings.TrimRight(b.String(), "\n")
	}
	if d.Event == EventBookingItemsChanged {
		writeGChatChangesSection(&b, d.Lang, "email_changes_added_heading", d.Changes.Added)
		writeGChatChangesSection(&b, d.Lang, "email_changes_removed_heading", d.Changes.Removed)
		return strings.TrimRight(b.String(), "\n")
	}
	if len(d.Items) > 0 {
		curLoc := ""
		for _, it := range d.Items {
			if it.LocationName != curLoc {
				curLoc = it.LocationName
				fmt.Fprintf(&b, "[%s]\n", it.LocationName)
			}
			if it.IndividuallyTracked {
				name := itemName(it)
				if it.CommercialName != "" && it.CommonName != "" {
					name += " – " + it.CommonName
				}
				if it.Place != "" {
					name += " (" + it.Place + ")"
				}
				fmt.Fprintf(&b, "• %s\n", name)
			} else {
				fmt.Fprintf(&b, "• %s\n", itemName(it))
			}
		}
	}
	if d.Title != "" {
		fmt.Fprintf(&b, "\n_%s_\n", d.Title)
	}
	if d.Event == EventBookingRejected && d.ArchiveDeadline.Valid {
		fmt.Fprintf(&b, "\n⏰ Skicka in igen innan %s, annars arkiveras bokningen automatiskt.\n", formatDateTime(d.Lang, d.ArchiveDeadline))
	}
	return b.String()
}

// writeChangesTextSection writes one added/removed section of a plain-text diff.
func writeChangesTextSection(b *strings.Builder, lang, headingKey string, items []ItemChange) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "%s\n", i18n.T(lang, headingKey))
	curLoc := ""
	for _, it := range items {
		if it.LocationName != curLoc {
			curLoc = it.LocationName
			if curLoc != "" {
				fmt.Fprintf(b, "  [%s]\n", curLoc)
			}
		}
		fmt.Fprintf(b, "  - %s ×%d\n", it.CommercialName, it.Count)
	}
}

func writeGChatChangesSection(b *strings.Builder, lang, headingKey string, items []ItemChange) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "%s:\n", i18n.T(lang, headingKey))
	curLoc := ""
	for _, it := range items {
		if it.LocationName != curLoc {
			curLoc = it.LocationName
			if curLoc != "" {
				fmt.Fprintf(b, "[%s]\n", curLoc)
			}
		}
		fmt.Fprintf(b, "• %s ×%d\n", it.CommercialName, it.Count)
	}
	b.WriteString("\n")
}

// IssueDetailText returns the GChat detail reply for an issue — reporter + description + history.
// The link is in the opener; no need to repeat it here.
func IssueDetailText(d IssueEmailData) string {
	var b strings.Builder
	if d.ReporterName != "" {
		fmt.Fprintf(&b, "Rapporterat av %s\n", d.ReporterName)
	}
	if d.Description != "" {
		fmt.Fprintf(&b, "%s\n", truncate(d.Description, 300))
	}
	if len(d.Events) > 0 {
		b.WriteString("\n")
		for _, ev := range d.Events {
			var ts string
			if ev.CreatedAt.Valid {
				ts = ev.CreatedAt.Time.Format("2 jan 15:04")
			}
			if ev.EventType == "comment" {
				fmt.Fprintf(&b, "%s — %s\n_%s_\n", ts, ev.ActorName, ev.Description)
			} else {
				label := i18n.T(d.Lang, "issue_event_type_"+ev.EventType)
				fmt.Fprintf(&b, "%s — %s: %s\n", ts, ev.ActorName, label)
			}
		}
	}
	return b.String()
}

// IssueOpenerText returns a compact GChat opener for an issue event.
// Uses <URL|text> syntax so Google Chat renders the title as a clickable link.
func IssueOpenerText(d IssueEmailData) string {
	severity := i18n.T(d.Lang, "issue_severity_"+d.Severity)
	status := i18n.T(d.Lang, "issue_status_"+d.Status)
	issueURL := d.BaseURL + "/issues/" + uuidString(d.IssueID)
	return fmt.Sprintf("<%s|Ärende: %s> · %s · %s", issueURL, d.Title, severity, status)
}

// buildIssueText constructs the plain-text version of an issue email.
func buildIssueText(d IssueEmailData, desc, issueURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", i18n.T(d.Lang, "email_banner_"+d.Event))
	fmt.Fprintf(&b, "Hej %s,\n\n", d.RecipientName)
	fmt.Fprintf(&b, "%s\n\n", i18n.T(d.Lang, "email_intro_"+d.Event))
	fmt.Fprintf(&b, "%s\n", d.Title)
	fmt.Fprintf(&b, "%s  |  %s\n\n", i18n.T(d.Lang, "issue_severity_"+d.Severity), i18n.T(d.Lang, "issue_status_"+d.Status))
	if desc != "" {
		fmt.Fprintf(&b, "%s\n\n", desc)
	}
	fmt.Fprintf(&b, "%s\n\n", i18n.T(d.Lang, "email_reporter_line", map[string]string{"name": d.ReporterName}))
	if len(d.Events) > 0 {
		fmt.Fprintf(&b, "%s\n", i18n.T(d.Lang, "email_events_heading"))
		for _, ev := range d.Events {
			var ts string
			if ev.CreatedAt.Valid {
				ts = ev.CreatedAt.Time.Format("2 jan 2006 15:04")
			}
			if ev.EventType == "comment" {
				fmt.Fprintf(&b, "  %s — %s\n  %s\n\n", ts, ev.ActorName, ev.Description)
			} else {
				label := i18n.T(d.Lang, "issue_event_type_"+ev.EventType)
				fmt.Fprintf(&b, "  %s — %s: %s\n", ts, ev.ActorName, label)
				if ev.Description != "" {
					fmt.Fprintf(&b, "  %s\n", ev.Description)
				}
				b.WriteString("\n")
			}
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%s: %s\n\n", i18n.T(d.Lang, "email_cta_"+d.Event), issueURL)
	fmt.Fprintf(&b, "---\n%s\n%s: %s\n", d.GroupName, i18n.T(d.Lang, "email_footer_unsubscribe"), d.BaseURL+"/settings/profile")
	return b.String()
}

package notifications

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/i18n"
)

// recipient is a minimal view of a user needed to send a notification.
type recipient struct {
	id             string
	name           string
	email          string
	notifEmail     string // override for personal delivery; empty = use email
	lang           string
	maxAccessLevel string
	notifPrefs     []byte
	teamIDs        []pgtype.UUID
}

// deliveryEmail returns the address to use for personal notifications.
func (r recipient) deliveryEmail() string {
	if r.notifEmail != "" {
		return r.notifEmail
	}
	return r.email
}

func langOrDefault(v pgtype.Text) string {
	if v.Valid {
		return v.String
	}
	return "sv"
}

func fromGetGroupManagersRow(r db.GetGroupManagersRow) recipient {
	return recipient{id: r.ID, name: r.Name, email: r.Email, notifEmail: r.NotificationEmail.String, lang: langOrDefault(r.Language), maxAccessLevel: r.MaxAccessLevel, notifPrefs: r.NotificationPrefs, teamIDs: r.TeamIds}
}

func fromGetTeamMembersRow(r db.GetTeamMembersWithEmailsRow) recipient {
	return recipient{id: r.ID, name: r.Name, email: r.Email, notifEmail: r.NotificationEmail.String, lang: langOrDefault(r.Language), maxAccessLevel: r.MaxAccessLevel, notifPrefs: r.NotificationPrefs, teamIDs: r.TeamIds}
}

func fromGetUserRow(r db.User) recipient {
	return recipient{id: r.ID, name: r.Name, email: r.Email, notifEmail: r.NotificationEmail.String, lang: langOrDefault(r.Language), maxAccessLevel: r.MaxAccessLevel, notifPrefs: r.NotificationPrefs, teamIDs: r.TeamIds}
}

// bookingCreator fetches the booking creator as a recipient.
func bookingCreator(ctx context.Context, q *db.Queries, groupID, createdBy string) (recipient, bool) {
	u, err := q.GetUser(ctx, db.GetUserParams{ID: createdBy, GroupID: groupID})
	if err != nil {
		return recipient{}, false
	}
	return fromGetUserRow(u), true
}

// teamMembers fetches all users whose team_ids include the given team.
func teamMembers(ctx context.Context, q *db.Queries, groupID string, teamID pgtype.UUID) []recipient {
	if !teamID.Valid {
		return nil
	}
	rows, err := q.GetTeamMembersWithEmails(ctx, db.GetTeamMembersWithEmailsParams{GroupID: groupID, TeamID: teamID})
	if err != nil {
		return nil
	}
	out := make([]recipient, len(rows))
	for i, r := range rows {
		out[i] = fromGetTeamMembersRow(r)
	}
	return out
}

// groupManagers fetches all manager users in the group.
func groupManagers(ctx context.Context, q *db.Queries, groupID string) []recipient {
	rows, err := q.GetGroupManagers(ctx, groupID)
	if err != nil {
		return nil
	}
	out := make([]recipient, len(rows))
	for i, r := range rows {
		out[i] = fromGetGroupManagersRow(r)
	}
	return out
}

// bookingRecipients returns the creator and all team members for a booking, deduped.
func bookingRecipients(ctx context.Context, q *db.Queries, groupID, createdBy string, teamID pgtype.UUID) []recipient {
	var out []recipient
	if creator, ok := bookingCreator(ctx, q, groupID, createdBy); ok {
		out = append(out, creator)
	}
	out = append(out, teamMembers(ctx, q, groupID, teamID)...)
	return dedup(out)
}

// containsChannel reports whether ch appears in the channels slice.
func containsChannel(channels []string, ch string) bool {
	for _, c := range channels {
		if c == ch {
			return true
		}
	}
	return false
}

// dedup removes duplicate user IDs from a recipient list.
func dedup(recipients []recipient) []recipient {
	seen := make(map[string]bool, len(recipients))
	out := recipients[:0]
	for _, r := range recipients {
		if !seen[r.id] {
			seen[r.id] = true
			out = append(out, r)
		}
	}
	return out
}

// managerTeamIDs returns every manager-level team in the group.
func managerTeamIDs(ctx context.Context, q *db.Queries, groupID string) []pgtype.UUID {
	ids, err := q.ListManagerTeams(ctx, groupID)
	if err != nil {
		slog.Error("notifications: list manager teams failed", "group", groupID, "error", err)
		return nil
	}
	return ids
}

// bookingMsg builds a Message for a booking event for a specific recipient.
func bookingMsg(ctx context.Context, q *db.Queries, b db.Booking, event, baseURL string, r recipient) Message {
	data := fetchBookingEmailData(ctx, q, b, event, r.lang, r.name, baseURL)
	htmlBody, textBody := renderBookingEmail(data)
	subject := i18n.T(r.lang, "email_subject_"+event)
	if data.TeamName != "" {
		subject = data.TeamName + ": " + subject
	}
	return Message{
		To:       r.deliveryEmail(),
		Subject:  subject,
		Body:     htmlBody,
		TextBody: textBody,
	}
}

// archiveWarningMsg builds the booking_archive_warning email, which additionally interpolates
// the exact archive deadline (not a live countdown - email clients can't run JS, and a number
// like "23 hours left" goes stale the moment the recipient doesn't read it immediately).
func archiveWarningMsg(ctx context.Context, q *db.Queries, b db.Booking, deadline pgtype.Timestamptz, baseURL string, r recipient) Message {
	data := fetchBookingEmailData(ctx, q, b, EventBookingArchiveWarning, r.lang, r.name, baseURL)
	data.ArchiveDeadline = deadline
	htmlBody, textBody := renderBookingEmail(data)
	subject := i18n.T(r.lang, "email_subject_"+EventBookingArchiveWarning)
	if data.TeamName != "" {
		subject = data.TeamName + ": " + subject
	}
	return Message{
		To:       r.deliveryEmail(),
		Subject:  subject,
		Body:     htmlBody,
		TextBody: textBody,
	}
}

// bookingBroadcastTexts returns the GChat opener and detail text for a booking broadcast.
func bookingBroadcastTexts(ctx context.Context, q *db.Queries, b db.Booking, event, baseURL string) (opener, detail string) {
	data := fetchBookingEmailData(ctx, q, b, event, "sv", "", baseURL)
	return BookingOpenerText(data), BookingDetailText(data)
}

// bookingChangesMsg builds the minimal email for a submitted item diff.
func bookingChangesMsg(ctx context.Context, q *db.Queries, b db.Booking, changes BookingItemChanges, baseURL string, r recipient) Message {
	data := fetchBookingEmailData(ctx, q, b, EventBookingItemsChanged, r.lang, r.name, baseURL)
	data.Changes = changes
	data.Items = nil
	data.Events = nil
	htmlBody, textBody := renderBookingEmail(data)
	subject := i18n.T(r.lang, "email_subject_"+EventBookingItemsChanged)
	if data.TeamName != "" {
		subject = data.TeamName + ": " + subject
	}
	return Message{
		To:       r.deliveryEmail(),
		Subject:  subject,
		Body:     htmlBody,
		TextBody: textBody,
	}
}

// bookingChangesTexts returns the GChat opener and detail text for a submitted item diff.
func bookingChangesTexts(ctx context.Context, q *db.Queries, b db.Booking, changes BookingItemChanges, baseURL string) (opener, detail string) {
	data := fetchBookingEmailData(ctx, q, b, EventBookingItemsChanged, "sv", "", baseURL)
	data.Changes = changes
	return bookingChangesOpenerText(data), bookingChangesDetailText(data)
}

// bookingItemBlockedMsg builds the booking_item_blocked email, which additionally
// interpolates the name of the item that couldn't be swapped - the affected item's
// name only, never the other (late) booker (docs/implementation/delayed-return-swap.md decision 4).
func bookingItemBlockedMsg(ctx context.Context, q *db.Queries, b db.Booking, itemName, baseURL string, r recipient) Message {
	data := fetchBookingEmailData(ctx, q, b, EventBookingItemBlocked, r.lang, r.name, baseURL)
	data.BlockedItemName = itemName
	htmlBody, textBody := renderBookingEmail(data)
	subject := i18n.T(r.lang, "email_subject_"+EventBookingItemBlocked)
	if data.TeamName != "" {
		subject = data.TeamName + ": " + subject
	}
	return Message{
		To:       r.deliveryEmail(),
		Subject:  subject,
		Body:     htmlBody,
		TextBody: textBody,
	}
}

func bookingItemBlockedBroadcastTexts(ctx context.Context, q *db.Queries, b db.Booking, itemName, baseURL string) (opener, detail string) {
	data := fetchBookingEmailData(ctx, q, b, EventBookingItemBlocked, "sv", "", baseURL)
	data.BlockedItemName = itemName
	return BookingOpenerText(data), BookingDetailText(data)
}

// SendBookingItemBlocked notifies a waiting booking that one of its items couldn't be
// silently swapped to an equivalent unit (docs/implementation/delayed-return-swap.md decision 4) - the
// article it's waiting on is unavailable and no substitute was found. Broadcasts to the
// booking's team channels and sends a personal email to the booking's creator only (not
// the full team roster) - deduped on blockedItemID, not the booking's own ID, since a
// booking can have more than one item blocked over time and each needs its own
// notification_log entry.
func SendBookingItemBlocked(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, blockedItemID pgtype.UUID, itemName, baseURL string) {
	var creator []recipient
	if r, ok := bookingCreator(ctx, q, b.GroupID, b.CreatedBy); ok {
		creator = append(creator, r)
	}
	d := newDelivery(q, n, gn, b.GroupID, blockedItemID, "booking_item_"+formatUUID(blockedItemID))
	d.send(ctx, audience{
		event:      EventBookingItemBlocked,
		teams:      []pgtype.UUID{b.UsedByTeamID},
		recipients: creator,
		once:       true,
		msg:        func(r recipient) Message { return bookingItemBlockedMsg(ctx, q, b, itemName, baseURL, r) },
		texts:      func() (string, string) { return bookingItemBlockedBroadcastTexts(ctx, q, b, itemName, baseURL) },
	})
}

// issueMsg builds a Message for an issue event for a specific recipient.
func issueMsg(ctx context.Context, q *db.Queries, issue db.IssueReport, event, baseURL string, r recipient) Message {
	data := fetchIssueEmailData(ctx, q, issue, event, r.lang, r.name, baseURL)
	htmlBody, textBody := renderIssueEmail(data)
	return Message{
		To:       r.deliveryEmail(),
		Subject:  i18n.T(r.lang, "email_subject_"+event, map[string]string{"title": issue.Title}),
		Body:     htmlBody,
		TextBody: textBody,
	}
}

// bookingThreadKey returns the thread key for a booking entity.
func bookingThreadKey(b db.Booking) string {
	return "booking_" + formatUUID(b.ID)
}

// issueThreadKey returns the thread key for an issue entity.
func issueThreadKey(issue db.IssueReport) string {
	return "issue_" + formatUUID(issue.ID)
}

// --- Booking events ---

// bookingDelivery collects the sends for one booking action.
func bookingDelivery(q *db.Queries, n, gn Notifier, b db.Booking) *delivery {
	return newDelivery(q, n, gn, b.GroupID, b.ID, bookingThreadKey(b))
}

// managerAudience addresses every manager team and every manager.
func managerAudience(ctx context.Context, q *db.Queries, b db.Booking, event string, msg func(recipient) Message, texts func() (string, string)) audience {
	return audience{
		event:      event,
		teams:      managerTeamIDs(ctx, q, b.GroupID),
		recipients: groupManagers(ctx, q, b.GroupID),
		msg:        msg,
		texts:      texts,
	}
}

// teamAudience addresses the booking's team, its members and the booking creator.
func teamAudience(ctx context.Context, q *db.Queries, b db.Booking, event string, msg func(recipient) Message, texts func() (string, string)) audience {
	return audience{
		event:      event,
		teams:      []pgtype.UUID{b.UsedByTeamID},
		recipients: bookingRecipients(ctx, q, b.GroupID, b.CreatedBy, b.UsedByTeamID),
		msg:        msg,
		texts:      texts,
	}
}

func bookingBuilders(ctx context.Context, q *db.Queries, b db.Booking, event, baseURL string) (func(recipient) Message, func() (string, string)) {
	return func(r recipient) Message { return bookingMsg(ctx, q, b, event, baseURL, r) },
		func() (string, string) { return bookingBroadcastTexts(ctx, q, b, event, baseURL) }
}

func changesBuilders(ctx context.Context, q *db.Queries, b db.Booking, changes BookingItemChanges, baseURL string) (func(recipient) Message, func() (string, string)) {
	return func(r recipient) Message { return bookingChangesMsg(ctx, q, b, changes, baseURL, r) },
		func() (string, string) { return bookingChangesTexts(ctx, q, b, changes, baseURL) }
}

func SendBookingNeedsApproval(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, baseURL string) {
	msg, texts := bookingBuilders(ctx, q, b, EventBookingNeedsApproval, baseURL)
	bookingDelivery(q, n, gn, b).send(ctx, managerAudience(ctx, q, b, EventBookingNeedsApproval, msg, texts))
}

func SendBookingSubmittedNoApproval(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, baseURL string) {
	msg, texts := bookingBuilders(ctx, q, b, EventBookingSubmittedNoApproval, baseURL)
	bookingDelivery(q, n, gn, b).send(ctx, managerAudience(ctx, q, b, EventBookingSubmittedNoApproval, msg, texts))
}

func SendBookingConfirmed(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, baseURL string) {
	msg, texts := bookingBuilders(ctx, q, b, EventBookingConfirmed, baseURL)
	bookingDelivery(q, n, gn, b).send(ctx, teamAudience(ctx, q, b, EventBookingConfirmed, msg, texts))
}

func SendBookingRejected(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, baseURL string) {
	msg, texts := bookingBuilders(ctx, q, b, EventBookingRejected, baseURL)
	a := teamAudience(ctx, q, b, EventBookingRejected, msg, texts)
	// Personally, a rejection only concerns the creator.
	a.recipients = nil
	if r, ok := bookingCreator(ctx, q, b.GroupID, b.CreatedBy); ok {
		a.recipients = []recipient{r}
	}
	bookingDelivery(q, n, gn, b).send(ctx, a)
}

func SendBookingCancelled(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, baseURL string) {
	msg, texts := bookingBuilders(ctx, q, b, EventBookingCancelled, baseURL)
	bookingDelivery(q, n, gn, b).send(ctx, teamAudience(ctx, q, b, EventBookingCancelled, msg, texts))
}

// SendBookingItemsChangedToManagers sends the submitted item diff to the same
// audience the submission itself notified: the manager teams and managers.
func SendBookingItemsChangedToManagers(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, changes BookingItemChanges, baseURL string) {
	msg, texts := changesBuilders(ctx, q, b, changes, baseURL)
	bookingDelivery(q, n, gn, b).send(ctx, managerAudience(ctx, q, b, EventBookingItemsChanged, msg, texts))
}

// SendBookingItemsChangedToTeam sends the submitted item diff to the booking's
// team: broadcast channels plus creator and team members.
func SendBookingItemsChangedToTeam(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, changes BookingItemChanges, baseURL string) {
	msg, texts := changesBuilders(ctx, q, b, changes, baseURL)
	bookingDelivery(q, n, gn, b).send(ctx, teamAudience(ctx, q, b, EventBookingItemsChanged, msg, texts))
}

// --- Issue events ---

func sendIssue(ctx context.Context, q *db.Queries, n, gn Notifier, issue db.IssueReport, event, baseURL string, recipients []recipient) {
	d := newDelivery(q, n, gn, issue.GroupID, issue.ID, issueThreadKey(issue))
	d.send(ctx, audience{
		event:      event,
		teams:      managerTeamIDs(ctx, q, issue.GroupID),
		recipients: recipients,
		msg:        func(r recipient) Message { return issueMsg(ctx, q, issue, event, baseURL, r) },
		texts: func() (string, string) {
			data := fetchIssueEmailData(ctx, q, issue, event, "sv", "", baseURL)
			return IssueOpenerText(data), IssueDetailText(data)
		},
	})
}

func SendIssueCreated(ctx context.Context, q *db.Queries, n, gn Notifier, issue db.IssueReport, baseURL string) {
	sendIssue(ctx, q, n, gn, issue, EventIssueCreated, baseURL, groupManagers(ctx, q, issue.GroupID))
}

func SendIssueAssignedToMe(ctx context.Context, q *db.Queries, n Notifier, issue db.IssueReport, assigneeID, baseURL string) {
	u, err := q.GetUser(ctx, db.GetUserParams{ID: assigneeID, GroupID: issue.GroupID})
	if err != nil {
		return
	}
	r := fromGetUserRow(u)
	d := newDelivery(q, n, NoopNotifier{}, issue.GroupID, issue.ID, issueThreadKey(issue))
	d.send(ctx, audience{
		event:      EventIssueAssignedToMe,
		recipients: []recipient{r},
		msg:        func(r recipient) Message { return issueMsg(ctx, q, issue, EventIssueAssignedToMe, baseURL, r) },
	})
}

func SendIssueResolved(ctx context.Context, q *db.Queries, n, gn Notifier, issue db.IssueReport, baseURL string) {
	sendIssue(ctx, q, n, gn, issue, EventIssueResolved, baseURL, issueParticipants(ctx, q, issue))
}

func SendIssueCommented(ctx context.Context, q *db.Queries, n, gn Notifier, issue db.IssueReport, baseURL string) {
	sendIssue(ctx, q, n, gn, issue, EventIssueCommented, baseURL, issueParticipants(ctx, q, issue))
}

// issueParticipants returns the issue's reporter and assignees.
func issueParticipants(ctx context.Context, q *db.Queries, issue db.IssueReport) []recipient {
	var out []recipient
	if u, err := q.GetUser(ctx, db.GetUserParams{ID: issue.ReporterID, GroupID: issue.GroupID}); err == nil {
		out = append(out, fromGetUserRow(u))
	}
	assignees, _ := q.ListIssueAssignees(ctx, db.ListIssueAssigneesParams{IssueID: issue.ID, GroupID: issue.GroupID})
	for _, a := range assignees {
		if u, err := q.GetUser(ctx, db.GetUserParams{ID: a.UserID, GroupID: issue.GroupID}); err == nil {
			out = append(out, fromGetUserRow(u))
		}
	}
	return dedup(out)
}

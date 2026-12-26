package notifications

import (
	"context"
	"log/slog"
	"slices"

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

// bookingOption adjusts the data a booking notification is rendered from.
type bookingOption func(*BookingEmailData)

func withNote(note *BookingNote) bookingOption {
	return func(d *BookingEmailData) { d.Note = note }
}

func withChanges(changes BookingItemChanges) bookingOption {
	return func(d *BookingEmailData) { d.Changes = changes }
}

// bookingBuilders returns the email and chat builders for one booking event.
func bookingBuilders(ctx context.Context, q *db.Queries, b db.Booking, event, baseURL string, opts ...bookingOption) (func(recipient) Message, func() (string, string)) {
	data := func(lang, name string) BookingEmailData {
		d := fetchBookingEmailData(ctx, q, b, event, lang, name, baseURL)
		for _, opt := range opts {
			opt(&d)
		}
		return d
	}
	msg := func(r recipient) Message {
		d := data(r.lang, r.name)
		htmlBody, textBody := renderBookingEmail(d)
		return Message{To: r.deliveryEmail(), Subject: d.subject(), Body: htmlBody, TextBody: textBody}
	}
	texts := func() (string, string) {
		d := data("sv", "")
		return BookingOpenerText(d), BookingDetailText(d)
	}
	return msg, texts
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
	msg, texts := bookingBuilders(ctx, q, b, EventBookingItemBlocked, baseURL,
		func(d *BookingEmailData) { d.BlockedItemName = itemName })
	d := newDelivery(q, n, gn, b.GroupID, blockedItemID, "booking_item_"+formatUUID(blockedItemID))
	d.send(ctx, audience{
		event:      EventBookingItemBlocked,
		teams:      []pgtype.UUID{b.UsedByTeamID},
		recipients: creator,
		once:       true,
		msg:        msg,
		texts:      texts,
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

// copyChangesNeedApproval selects the texts for a resubmit that needs approval.
const copyChangesNeedApproval = "booking_changes_need_approval"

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

// Submission describes one submit of a booking.
type Submission struct {
	NeedsApproval bool
	// Changes since the previous submission; empty on a first submission.
	Changes BookingItemChanges
	ActorID string
	Message string
}

// SendBookingSubmitted sends one message per audience for a submit. A resubmit
// with item changes sends the changes instead of the full booking.
func SendBookingSubmitted(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, sub Submission, baseURL string) {
	defer lockBooking(b.ID)()
	var note *BookingNote
	if sub.Message != "" {
		note = bookingNote(ctx, q, b.GroupID, "notif_note_submitted", sub.ActorID, sub.Message)
	}
	opts := []bookingOption{withNote(note)}
	d := bookingDelivery(q, n, gn, b)

	switch {
	case sub.NeedsApproval:
		event := EventBookingNeedsApproval
		if !sub.Changes.IsEmpty() {
			event = EventBookingItemsChanged
			opts = append(opts, withChanges(sub.Changes), func(d *BookingEmailData) { d.CopyKey = copyChangesNeedApproval })
		}
		msg, texts := bookingBuilders(ctx, q, b, event, baseURL, opts...)
		d.send(ctx, managerAudience(ctx, q, b, EventBookingNeedsApproval, msg, texts))
	case !sub.Changes.IsEmpty():
		msg, texts := bookingBuilders(ctx, q, b, EventBookingItemsChanged, baseURL, append(opts, withChanges(sub.Changes))...)
		a := teamAudience(ctx, q, b, EventBookingItemsChanged, msg, texts)
		a.teams = append(a.teams, managerTeamIDs(ctx, q, b.GroupID)...)
		a.recipients = dedup(append(a.recipients, groupManagers(ctx, q, b.GroupID)...))
		d.send(ctx, a)
	default:
		msg, texts := bookingBuilders(ctx, q, b, EventBookingConfirmed, baseURL, opts...)
		d.send(ctx, teamAudience(ctx, q, b, EventBookingConfirmed, msg, texts))
		msg, texts = bookingBuilders(ctx, q, b, EventBookingSubmittedNoApproval, baseURL, opts...)
		d.send(ctx, managerAudience(ctx, q, b, EventBookingSubmittedNoApproval, msg, texts))
	}
}

func bookingNote(ctx context.Context, q *db.Queries, groupID, key, actorID, message string) *BookingNote {
	note := &BookingNote{Key: key, ActorName: actorID, Message: message}
	if u, err := q.GetUser(ctx, db.GetUserParams{ID: actorID, GroupID: groupID}); err == nil {
		note.ActorName = u.Name
	}
	return note
}

// sendOutcome tells the managers who heard about a booking how it ended: in the
// thread of each manager team that has one, and by mail to the managers who were
// mailed the request. outcome is "approved", "rejected" or "cancelled".
func sendOutcome(ctx context.Context, q *db.Queries, d *delivery, b db.Booking, event, outcome, actorID string, note *BookingNote, baseURL string) {
	var teams []pgtype.UUID
	for _, id := range managerTeamIDs(ctx, q, b.GroupID) {
		if d.hasThread(ctx, id) {
			teams = append(teams, id)
		}
	}
	var managers []recipient
	for _, r := range groupManagers(ctx, q, b.GroupID) {
		if r.id != actorID && d.sentBefore(ctx, audience{event: EventBookingNeedsApproval}, r.id, "email") {
			managers = append(managers, r)
		}
	}
	msg, texts := bookingBuilders(ctx, q, b, event, baseURL, withNote(note), func(data *BookingEmailData) {
		data.Compact, data.Outcome = true, true
		data.CopyKey = "booking_outcome_" + outcome
	})
	// Personal mail follows the preference for the request it answers.
	d.send(ctx, audience{event: EventBookingNeedsApproval, teams: teams, recipients: managers, followUp: true, msg: msg, texts: texts})
}

func SendBookingApproved(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, actorID, message, baseURL string) {
	defer lockBooking(b.ID)()
	note := bookingNote(ctx, q, b.GroupID, "notif_note_approved", actorID, message)
	d := bookingDelivery(q, n, gn, b)
	msg, texts := bookingBuilders(ctx, q, b, EventBookingConfirmed, baseURL, withNote(note))
	d.send(ctx, teamAudience(ctx, q, b, EventBookingConfirmed, msg, texts))
	sendOutcome(ctx, q, d, b, EventBookingConfirmed, "approved", actorID, note, baseURL)
}

func SendBookingRejected(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, actorID, message, baseURL string) {
	defer lockBooking(b.ID)()
	note := bookingNote(ctx, q, b.GroupID, "notif_note_rejected", actorID, message)
	d := bookingDelivery(q, n, gn, b)
	msg, texts := bookingBuilders(ctx, q, b, EventBookingRejected, baseURL, withNote(note))
	a := teamAudience(ctx, q, b, EventBookingRejected, msg, texts)
	// Personally, a rejection only concerns the creator.
	a.recipients = nil
	if r, ok := bookingCreator(ctx, q, b.GroupID, b.CreatedBy); ok {
		a.recipients = []recipient{r}
	}
	d.send(ctx, a)
	sendOutcome(ctx, q, d, b, EventBookingRejected, "rejected", actorID, note, baseURL)
}

func SendBookingCancelled(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, actorID, baseURL string) {
	defer lockBooking(b.ID)()
	note := bookingNote(ctx, q, b.GroupID, "notif_note_cancelled", actorID, "")
	d := bookingDelivery(q, n, gn, b)
	msg, texts := bookingBuilders(ctx, q, b, EventBookingCancelled, baseURL, withNote(note))
	d.send(ctx, teamAudience(ctx, q, b, EventBookingCancelled, msg, texts))
	sendOutcome(ctx, q, d, b, EventBookingCancelled, "cancelled", actorID, note, baseURL)
}

// SendBookingCommented passes a comment on to the booking team and, while the
// booking awaits approval, the managers. The author gets no email.
func SendBookingCommented(ctx context.Context, q *db.Queries, n, gn Notifier, b db.Booking, actorID, message, baseURL string) {
	defer lockBooking(b.ID)()
	note := bookingNote(ctx, q, b.GroupID, "notif_note_comment", actorID, message)
	msg, texts := bookingBuilders(ctx, q, b, EventBookingCommented, baseURL, withNote(note),
		func(d *BookingEmailData) { d.Compact = true })
	a := teamAudience(ctx, q, b, EventBookingCommented, msg, texts)
	if b.Status == "submitted" {
		a.teams = append(a.teams, managerTeamIDs(ctx, q, b.GroupID)...)
		a.recipients = dedup(append(a.recipients, groupManagers(ctx, q, b.GroupID)...))
	}
	a.recipients = slices.DeleteFunc(a.recipients, func(r recipient) bool { return r.id == actorID })
	bookingDelivery(q, n, gn, b).send(ctx, a)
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

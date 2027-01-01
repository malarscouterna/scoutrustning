package notifications

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// audience is who should hear about one event: teams through their shared
// channels and people through personal email.
type audience struct {
	event      string
	teams      []pgtype.UUID
	recipients []recipient
	// followUp answers a thread that already exists, so it is posted whatever the
	// event's shared-channel toggle says.
	followUp bool
	// once skips anything notification_log says was already sent, for events
	// discovered by polling.
	once bool
	// onceSince limits once to sends from that time on, for an event that is due
	// again when its deadline moves. Zero counts every earlier send.
	onceSince pgtype.Timestamptz
	// msg builds the email; shared mailboxes get it with an empty recipient.
	msg func(r recipient) Message
	// texts builds the chat opener and detail.
	texts func() (opener, detail string)
}

// delivery collects the sends for one action on one entity. A mailbox, chat
// space or person reached once is not reached again by a later audience.
type delivery struct {
	q         *db.Queries
	n, gn     Notifier
	groupID   string
	entityID  pgtype.UUID
	threadKey string

	mailboxes map[string]bool
	spaces    map[string]bool
	people    map[string]bool
}

func newDelivery(q *db.Queries, n, gn Notifier, groupID string, entityID pgtype.UUID, threadKey string) *delivery {
	return &delivery{
		q: q, n: n, gn: gn, groupID: groupID, entityID: entityID, threadKey: threadKey,
		mailboxes: map[string]bool{}, spaces: map[string]bool{}, people: map[string]bool{},
	}
}

// send notifies the audience's shared channels first, then its people. A personal
// email governed by "prefer shared channel" is skipped only when a shared channel
// of a team the person belongs to actually got this event.
func (d *delivery) send(ctx context.Context, a audience) {
	settings := map[pgtype.UUID]dispatchSettings{}
	reached := map[pgtype.UUID]bool{}

	var broadcastMsg *Message
	var opener, detail string
	textsBuilt := false

	for _, teamID := range a.teams {
		if !teamID.Valid {
			continue
		}
		ds := loadDispatchSettings(ctx, d.q, d.groupID, formatUUID(teamID))
		settings[teamID] = ds
		if !a.followUp && !isGruppkanalEnabled(ds, a.event) {
			continue
		}

		if addr := ds.team.NotificationEmail; addr != "" && slices.Contains(ds.effective, "email") {
			key := strings.ToLower(addr)
			switch {
			case d.mailboxes[key]:
				reached[teamID] = true
			case a.once && d.sentBefore(ctx, a, "broadcast:"+formatUUID(teamID), "email"):
				d.mailboxes[key] = true
				reached[teamID] = true
			default:
				if broadcastMsg == nil {
					m := a.msg(recipient{lang: "sv"})
					broadcastMsg = &m
				}
				if d.broadcastEmail(ctx, a.event, teamID, addr, *broadcastMsg) {
					d.mailboxes[key] = true
					reached[teamID] = true
				}
			}
		}

		if space := ds.team.GchatSpaceID; space != "" && slices.Contains(ds.effective, "gchat") {
			switch {
			case d.spaces[space]:
				reached[teamID] = true
			case a.once && d.sentBefore(ctx, a, "gchat:"+formatUUID(teamID), "gchat"):
				d.spaces[space] = true
				reached[teamID] = true
			default:
				if !textsBuilt {
					opener, detail = a.texts()
					textsBuilt = true
				}
				if d.broadcastGChat(ctx, a.event, teamID, space, opener, detail) {
					d.spaces[space] = true
					reached[teamID] = true
				}
			}
		}
	}

	noTeam := loadDispatchSettings(ctx, d.q, d.groupID, "")
	for _, r := range a.recipients {
		if d.people[r.id] {
			continue
		}
		// Team defaults apply only to the person's own teams. With several, the
		// most talkative one wins, so that one team's "never" cannot mute what
		// someone hears in another role.
		var policy PersonalEmailPolicy
		for _, teamID := range a.teams {
			if ds, ok := settings[teamID]; ok && slices.Contains(r.teamIDs, teamID) {
				p := resolvePersonalEmailPolicy(ctx, d.q, ds, r.id, d.groupID, a.event)
				if policy == "" || policyRank(p) > policyRank(policy) {
					policy = p
				}
			}
		}
		if policy == "" {
			policy = resolvePersonalEmailPolicy(ctx, d.q, noTeam, r.id, d.groupID, a.event)
		}
		if policy == PolicyNever {
			continue
		}
		covered := slices.ContainsFunc(r.teamIDs, func(id pgtype.UUID) bool { return reached[id] })
		if policy == PolicyIfNoBroadcast && (covered || d.mailboxes[strings.ToLower(r.deliveryEmail())]) {
			d.people[r.id] = true
			continue
		}
		d.people[r.id] = true
		if a.once && d.sentBefore(ctx, a, r.id, "email") {
			continue
		}
		d.personalEmail(ctx, a.event, r, a.msg(r))
	}
}

// hasThread reports whether a team's shared channels have heard about this entity.
func (d *delivery) hasThread(ctx context.Context, teamID pgtype.UUID) bool {
	found, err := d.q.HasSharedThread(ctx, db.HasSharedThreadParams{
		GroupID: d.groupID, EntityID: d.entityID,
		EmailUserID: "broadcast:" + formatUUID(teamID), GchatUserID: "gchat:" + formatUUID(teamID),
	})
	if err != nil {
		slog.Error("notification log lookup failed", "error", err)
		return false
	}
	return found
}

func policyRank(p PersonalEmailPolicy) int {
	switch p {
	case PolicyAlways:
		return 2
	case PolicyIfNoBroadcast:
		return 1
	}
	return 0
}

func (d *delivery) sentBefore(ctx context.Context, a audience, userID, channel string) bool {
	sent, err := d.q.HasNotificationBeenSent(ctx, db.HasNotificationBeenSentParams{
		EntityID: d.entityID, EventType: a.event, UserID: userID, Channel: channel, Since: a.onceSince,
	})
	if err != nil {
		slog.Error("notification log lookup failed", "event", a.event, "error", err)
		return true // better silent than repeating on every poll
	}
	return sent
}

func (d *delivery) log(ctx context.Context, event, userID, channel string, sendErr error, messageID string) {
	status, errStr := "sent", ""
	if sendErr != nil {
		status, errStr = "failed", sendErr.Error()
	}
	_ = d.q.LogNotification(ctx, db.LogNotificationParams{
		GroupID:   d.groupID,
		UserID:    userID,
		EventType: event,
		EntityID:  d.entityID,
		Channel:   channel,
		Status:    status,
		Error:     pgtype.Text{String: errStr, Valid: errStr != ""},
		ThreadKey: pgtype.Text{String: d.threadKey, Valid: d.threadKey != ""},
		MessageID: pgtype.Text{String: messageID, Valid: messageID != ""},
	})
}

// personalEmail sends m to r, threaded on earlier mail about the same entity.
func (d *delivery) personalEmail(ctx context.Context, event string, r recipient, m Message) {
	m.GroupID = d.groupID
	prior, err := d.q.GetThreadMessageID(ctx, db.GetThreadMessageIDParams{
		ThreadKey: pgtype.Text{String: d.threadKey, Valid: true},
		UserID:    r.id,
		Channel:   "email",
	})
	if err == nil && prior.Valid {
		m.InReplyTo = prior.String
	} else {
		suffix := r.id
		if len(suffix) > 8 {
			suffix = suffix[:8]
		}
		m.MessageID = d.threadKey + "-" + suffix + "@notification"
	}
	sendErr := d.n.Send(ctx, m)
	if sendErr != nil {
		slog.Error("notification send failed", "event", event, "member_id", r.id, "to", r.deliveryEmail(), "error", sendErr)
	}
	d.log(ctx, event, r.id, "email", sendErr, m.MessageID)
}

// broadcastEmail sends one email to a team's shared address. Each team has its
// own email thread, logged under the sentinel user_id "broadcast:<teamID>".
func (d *delivery) broadcastEmail(ctx context.Context, event string, teamID pgtype.UUID, addr string, m Message) bool {
	sentinel := "broadcast:" + formatUUID(teamID)
	prior, _ := d.q.GetBroadcastThreadMessageID(ctx, db.GetBroadcastThreadMessageIDParams{
		GroupID:   d.groupID,
		ThreadKey: pgtype.Text{String: d.threadKey, Valid: true},
		Channel:   "email",
		UserID:    sentinel,
	})
	m.To = addr
	m.GroupID = d.groupID
	if prior.Valid {
		m.InReplyTo = prior.String
	} else {
		m.MessageID = d.threadKey + "-" + formatUUID(teamID)[:8] + "-broadcast@notification"
	}
	sendErr := d.n.Send(ctx, m)
	if sendErr != nil {
		slog.Error("broadcast notification failed", "event", event, "team_id", formatUUID(teamID), "to", addr, "error", sendErr)
	}
	d.log(ctx, event, sentinel, "email", sendErr, m.MessageID)
	return sendErr == nil
}

// broadcastGChat posts an opener and detail to a team's chat space, logged under
// the sentinel user_id "gchat:<teamID>".
func (d *delivery) broadcastGChat(ctx context.Context, event string, teamID pgtype.UUID, space, opener, detail string) bool {
	if gcn, ok := d.gn.(*GChatNotifier); ok && gcn.LabelTeam {
		// Dev mode: fetch team name to distinguish messages from different teams in the same space.
		if team, err := d.q.GetTeam(ctx, db.GetTeamParams{ID: teamID, GroupID: d.groupID}); err == nil {
			opener = "*" + team.Name + "*  " + opener
		}
	}
	sentinel := "gchat:" + formatUUID(teamID)

	if pn, ok := d.gn.(PairedNotifier); ok {
		openerErr, detailErr := pn.SendPaired(ctx, d.groupID, space, opener, detail, d.threadKey)
		if openerErr != nil {
			slog.Error("gchat broadcast opener failed", "event", event, "space", space, "error", openerErr)
		}
		if detailErr != nil {
			slog.Error("gchat broadcast detail failed", "event", event, "space", space, "error", detailErr)
		}
		d.log(ctx, event, sentinel, "gchat", openerErr, "")
		if openerErr == nil && detailErr != nil {
			// The opener is logged as sent so it is not posted again; the message
			// still did not get through.
			d.log(ctx, event, sentinel, "gchat", detailErr, "")
		}
		return openerErr == nil && detailErr == nil
	}

	// Fallback for notifiers that don't support paired sends (e.g. CapturingNotifier in tests).
	delivered := true
	for _, text := range []string{opener, detail} {
		if text == "" {
			continue
		}
		sendErr := d.gn.Send(ctx, Message{GroupID: d.groupID, To: space, Subject: text, ThreadKey: d.threadKey})
		if sendErr != nil {
			slog.Error("gchat broadcast failed", "event", event, "space", space, "error", sendErr)
		}
		delivered = delivered && sendErr == nil
		d.log(ctx, event, sentinel, "gchat", sendErr, "")
	}
	return delivered
}

package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// Texts the server itself writes on a submitted event.
const teamChangeNeedsApprovalMessage = "Bokning behöver godkännande efter byte av avdelning"

var itemCountOnlyMessage = regexp.MustCompile(`^\d+ föremål$`)

// hasTypedMessage reports whether the event carries text a person wrote. A
// submission stores the typed message in front of the item count.
func hasTypedMessage(eventType, message string) bool {
	if message == "" {
		return false
	}
	switch eventType {
	case "note", "approved", "rejected":
		return true
	case "submitted":
		return message != teamChangeNeedsApprovalMessage && message != mergeNeedsApprovalMessage && !itemCountOnlyMessage.MatchString(message)
	}
	return false
}

// logBookingEvent records an action in the booking thread. Failures are logged
// only: recording the history must never fail the action itself.
func (h *BookingHandler) logBookingEvent(ctx context.Context, groupID string, bookingID pgtype.UUID, actorID, eventType, message string, metadata any) {
	raw := []byte("{}")
	if metadata != nil {
		raw, _ = json.Marshal(metadata)
	}
	if _, err := h.Q.CreateBookingEvent(ctx, db.CreateBookingEventParams{
		GroupID: groupID, BookingID: bookingID, ActorID: actorID,
		EventType: eventType, Message: message, Metadata: raw,
	}); err != nil {
		slog.Error("failed to log booking event", "booking_id", formatUUID(bookingID), "event_type", eventType, "error", err)
	}
}

// logBookingEdits records a change of dates and a change of title, team or
// external borrower, comparing the booking before the edit with the new values.
func (h *BookingHandler) logBookingEdits(ctx context.Context, actorID string, before db.GetBookingRow, after db.UpdateBookingParams) {
	const day = "2006-01-02"
	if !after.StartDate.Time.Equal(before.StartDate.Time) || !after.EndDate.Time.Equal(before.EndDate.Time) {
		h.logBookingEvent(ctx, after.GroupID, after.ID, actorID, "dates_changed",
			fmt.Sprintf("%s - %s → %s - %s",
				before.StartDate.Time.Format(day), before.EndDate.Time.Format(day),
				after.StartDate.Time.Format(day), after.EndDate.Time.Format(day)), nil)
	}

	var parts []string
	change := func(label, from, to string) {
		if from == "" {
			from = "-"
		}
		if to == "" {
			to = "-"
		}
		parts = append(parts, fmt.Sprintf("%s: %s → %s", label, from, to))
	}
	if after.Title != before.Title {
		change("Titel", before.Title, after.Title)
	}
	if after.UsedByTeamID != before.UsedByTeamID {
		var newName string
		if after.UsedByTeamID.Valid {
			team, err := h.Q.GetTeamByID(ctx, db.GetTeamByIDParams{ID: after.UsedByTeamID, GroupID: after.GroupID})
			if err == nil {
				newName = team.Name
			}
		}
		change("Enhet", before.TeamName.String, newName)
	}
	if after.UsedByExternal.String != before.UsedByExternal.String {
		change("Extern låntagare", before.UsedByExternal.String, after.UsedByExternal.String)
	}
	// Contact details are not repeated in the thread.
	if after.UsedByExternalContact.String != before.UsedByExternalContact.String {
		parts = append(parts, "Kontaktuppgifter för extern låntagare ändrade")
	}
	if len(parts) > 0 {
		h.logBookingEvent(ctx, after.GroupID, after.ID, actorID, "details_changed", strings.Join(parts, ", "), nil)
	}
}

// returnMarkMergeWindow mirrors itemsChangedMergeWindow: marking several items
// during one return gives one thread entry.
const returnMarkMergeWindow = 10 * time.Minute

// returnMark is one item marked as delayed, damaged or missing.
type returnMark struct {
	ItemID             string `json:"item_id"`
	Name               string `json:"name"`
	Status             string `json:"status"`
	ExpectedReturnDate string `json:"expected_return_date,omitempty"`
}

// returnMarkedMetadata is stored on a return_marked event.
type returnMarkedMetadata struct {
	Items []returnMark `json:"items"`
}

var returnMarkLabels = []struct{ status, label string }{
	{"delayed", "Försenat"},
	{"reported_usable", "Trasigt men användbart"},
	{"reported_unusable", "Obrukbart"},
	{"missing", "Saknas"},
}

func returnMarkedMessage(marks []returnMark) string {
	var groups []string
	for _, l := range returnMarkLabels {
		var names []string
		for _, mark := range marks {
			if mark.Status != l.status {
				continue
			}
			name := mark.Name
			if mark.ExpectedReturnDate != "" {
				name += " (beräknas " + mark.ExpectedReturnDate + ")"
			}
			names = append(names, name)
		}
		if len(names) > 0 {
			groups = append(groups, l.label+": "+strings.Join(names, ", "))
		}
	}
	return strings.Join(groups, "; ")
}

// logReturnMarkedEvent merges into the latest booking_events row if it is a
// return_marked event from the same actor within returnMarkMergeWindow,
// otherwise creates a new event. A new mark on an item replaces its earlier one.
func (h *BookingHandler) logReturnMarkedEvent(ctx context.Context, groupID string, bookingID pgtype.UUID, actorID string, mark returnMark) {
	latest, err := h.Q.GetLatestBookingEvent(ctx, db.GetLatestBookingEventParams{
		BookingID: bookingID, GroupID: groupID,
	})
	if err != nil || latest.EventType != "return_marked" || latest.ActorID != actorID ||
		time.Since(latest.CreatedAt.Time) >= returnMarkMergeWindow {
		metadata := returnMarkedMetadata{Items: []returnMark{mark}}
		h.logBookingEvent(ctx, groupID, bookingID, actorID, "return_marked", returnMarkedMessage(metadata.Items), metadata)
		return
	}

	var metadata returnMarkedMetadata
	json.Unmarshal(latest.Metadata, &metadata) //nolint:errcheck
	replaced := false
	for i := range metadata.Items {
		if metadata.Items[i].ItemID == mark.ItemID {
			metadata.Items[i], replaced = mark, true
		}
	}
	if !replaced {
		metadata.Items = append(metadata.Items, mark)
	}
	raw, _ := json.Marshal(metadata)
	if _, err := h.Q.UpdateBookingEventMessage(ctx, db.UpdateBookingEventMessageParams{
		ID: latest.ID, GroupID: groupID,
		Message: returnMarkedMessage(metadata.Items), Metadata: raw,
	}); err != nil {
		slog.Error("failed to update booking return event", "booking_id", formatUUID(bookingID), "error", err)
	}
}

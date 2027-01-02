package handler

import (
	"maps"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

// channelState describes one shared channel of a team. Failure is the
// jsonb {at, error} of the latest delivery when that one failed, else null.
type channelState struct {
	Connected bool `json:"connected"`
	Used      bool `json:"used"`
	Failure   any  `json:"failure"`
}

func newChannelState(channel string, connected bool, effective []string, failure any) channelState {
	if !connected {
		return channelState{}
	}
	return channelState{Connected: true, Used: slices.Contains(effective, channel), Failure: failure}
}

type teamOverview struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	Type           string       `json:"type"`
	AccessLevel    string       `json:"access_level"`
	MembersCanBook bool         `json:"members_can_book"`
	ClaimMappings  any          `json:"claim_mappings"`
	MemberCount    int64        `json:"member_count"`
	Email          channelState `json:"email"`
	Gchat          channelState `json:"gchat"`
}

// memberFilter limits members to the seeded personas in demo mode, so that
// visitors never see a real member.
func (h *TeamHandler) memberFilter() (all bool, ids []string) {
	return !h.DemoMode, slices.Collect(maps.Keys(h.PersonaIDs))
}

// GET /teams/overview - equipment managers only.
func (h *TeamHandler) Overview(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	all, ids := h.memberFilter()
	rows, err := h.Q.ListTeamsOverview(r.Context(), db.ListTeamsOverviewParams{
		GroupID: claims.GroupID, AllUsers: all, PersonaIds: ids,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list teams")
		return
	}
	result := make([]teamOverview, 0, len(rows))
	for _, t := range rows {
		effective := notifications.EffectiveGruppkanalChannels(t.GruppkanalChannels, t.DefaultGruppkanalChannels)
		result = append(result, teamOverview{
			ID:             formatUUID(t.ID),
			Name:           t.Name,
			Type:           t.Type,
			AccessLevel:    t.AccessLevel,
			MembersCanBook: t.MembersCanBook,
			ClaimMappings:  t.ClaimMappings,
			MemberCount:    t.MemberCount,
			Email:          newChannelState("email", t.NotificationEmail.String != "", effective, t.EmailFailure),
			Gchat:          newChannelState("gchat", t.GchatSpaceID.String != "", effective, t.GchatFailure),
		})
	}
	WriteJSON(w, http.StatusOK, result)
}

// GET /teams/{id}/members - equipment managers only.
func (h *TeamHandler) Members(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := h.Q.GetTeam(r.Context(), db.GetTeamParams{ID: id, GroupID: claims.GroupID}); err != nil {
		WriteError(w, http.StatusNotFound, "team not found")
		return
	}
	all, ids := h.memberFilter()
	rows, err := h.Q.ListTeamMembers(r.Context(), db.ListTeamMembersParams{
		ID: id, GroupID: claims.GroupID, AllUsers: all, PersonaIds: ids,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list members")
		return
	}
	type member struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		Picture    *string `json:"picture"`
		MemberOnly bool    `json:"member_only"`
	}
	result := make([]member, 0, len(rows))
	for _, u := range rows {
		m := member{ID: u.ID, Name: u.Name, MemberOnly: u.MemberOnly}
		if u.Picture.String != "" {
			m.Picture = &u.Picture.String
		}
		result = append(result, m)
	}
	WriteJSON(w, http.StatusOK, result)
}

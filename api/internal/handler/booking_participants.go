package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// isPrimaryTeamMember reports whether the caller belongs (by team name) to the
// booking's "used by" team.
func (h *BookingHandler) isPrimaryTeamMember(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	if !b.UsedByTeamID.Valid {
		return false
	}
	team, err := h.Q.GetTeamByID(ctx, db.GetTeamByIDParams{
		ID: b.UsedByTeamID, GroupID: claims.GroupID,
	})
	if err != nil {
		return false
	}
	for _, t := range claims.Teams {
		if t.TeamName == team.Name {
			return true
		}
	}
	return false
}

// participantRole returns the caller's explicit participant role on a booking
// ("editor" or "viewer"), or "" when they are not a participant. A direct user
// row and a team row both count; editor wins over viewer.
func (h *BookingHandler) participantRole(ctx context.Context, claims auth.Claims, bookingID pgtype.UUID) string {
	role, err := h.Q.GetBookingParticipantRole(ctx, db.GetBookingParticipantRoleParams{
		BookingID: bookingID,
		GroupID:   claims.GroupID,
		UserID:    claims.MemberID,
		TeamNames: claims.TeamNames(),
	})
	if err != nil {
		return ""
	}
	return role
}

// canManageBooking covers owners, equipment managers and members of the
// booking's primary team. Participants never qualify - only these three may
// manage participants or cancel the booking.
func (h *BookingHandler) canManageBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	if claims.MemberID == b.CreatedBy {
		return true
	}
	if claims.IsManager() {
		return true
	}
	return h.isPrimaryTeamMember(ctx, claims, b)
}

// canViewBooking is canViewBookingAs with the participant role looked up.
func (h *BookingHandler) canViewBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	return h.canViewBookingAs(ctx, claims, b, h.participantRole(ctx, claims, b.ID))
}

func (h *BookingHandler) canViewBookingAs(ctx context.Context, claims auth.Claims, b bookingAccess, role string) bool {
	return h.canManageBooking(ctx, claims, b) || role != ""
}

// canEditBooking allows owners, managers, primary-team members and participants
// with the editor role.
func (h *BookingHandler) canEditBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	if h.canManageBooking(ctx, claims, b) {
		return true
	}
	return h.participantRole(ctx, claims, b.ID) == "editor"
}

// callerRole describes the caller's relationship to the booking for the detail
// response: owner, manager (equipment manager or primary-team member), editor,
// viewer, or "" when they have no access.
func (h *BookingHandler) callerRole(ctx context.Context, claims auth.Claims, b bookingAccess, participantRole string) string {
	switch {
	case claims.MemberID == b.CreatedBy:
		return "owner"
	case claims.IsManager():
		return "manager"
	case h.isPrimaryTeamMember(ctx, claims, b):
		return "manager"
	case participantRole == "editor":
		return "editor"
	case participantRole != "":
		return "viewer"
	default:
		return ""
	}
}

// bookingParticipantResponse is the API shape of one participant row. User and
// team details are flattened, with the irrelevant half left null.
type bookingParticipantResponse struct {
	ID                    string  `json:"id"`
	UserID                *string `json:"user_id"`
	TeamID                *string `json:"team_id"`
	Name                  string  `json:"name"`
	Picture               *string `json:"picture"`
	Email                 *string `json:"email"`
	TeamName              *string `json:"team_name"`
	TeamType              *string `json:"team_type"`
	TeamNotificationEmail *string `json:"team_notification_email"`
	Role                  string  `json:"role"`
}

func bookingParticipantResponses(rows []db.ListBookingParticipantsRow) []bookingParticipantResponse {
	result := make([]bookingParticipantResponse, 0, len(rows))
	for _, p := range rows {
		resp := bookingParticipantResponse{
			ID:   formatUUID(p.ID),
			Role: p.Role,
		}
		if p.UserID.Valid {
			userID := p.UserID.String
			resp.UserID = &userID
			resp.Name = p.UserName.String
			if p.UserPicture.Valid {
				picture := p.UserPicture.String
				resp.Picture = &picture
			}
			if p.UserEmail.Valid {
				email := p.UserEmail.String
				resp.Email = &email
			}
		}
		if p.TeamID.Valid {
			teamID := formatUUID(p.TeamID)
			resp.TeamID = &teamID
			resp.Name = p.TeamName.String
			teamName := p.TeamName.String
			resp.TeamName = &teamName
			teamType := p.TeamType.String
			resp.TeamType = &teamType
			if p.TeamNotificationEmail.Valid {
				email := p.TeamNotificationEmail.String
				resp.TeamNotificationEmail = &email
			}
		}
		result = append(result, resp)
	}
	return result
}

// writeParticipants responds with the booking's current participant list.
func (h *BookingHandler) writeParticipants(w http.ResponseWriter, r *http.Request, claims auth.Claims, bookingID pgtype.UUID, status int) {
	rows, err := h.Q.ListBookingParticipants(r.Context(), db.ListBookingParticipantsParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		slog.Error("failed to list booking participants", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list booking participants")
		return
	}
	WriteJSON(w, status, bookingParticipantResponses(rows))
}

// AddParticipant links a user or a team to a booking as editor or viewer.
func (h *BookingHandler) AddParticipant(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canManageBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	var req struct {
		UserID *string `json:"user_id"`
		TeamID *string `json:"team_id"`
		Role   string  `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Role != "editor" && req.Role != "viewer" {
		WriteError(w, http.StatusBadRequest, "booking_participant_invalid_role")
		return
	}

	hasUser := req.UserID != nil && strings.TrimSpace(*req.UserID) != ""
	hasTeam := req.TeamID != nil && strings.TrimSpace(*req.TeamID) != ""
	if hasUser == hasTeam {
		WriteError(w, http.StatusBadRequest, "booking_participant_invalid_target")
		return
	}

	params := db.CreateBookingParticipantParams{
		GroupID:   claims.GroupID,
		BookingID: bookingID,
		Role:      req.Role,
		CreatedBy: claims.MemberID,
	}

	if hasUser {
		userID := *req.UserID
		if userID == booking.CreatedBy {
			WriteError(w, http.StatusBadRequest, "booking_participant_redundant_target")
			return
		}
		if _, err := h.Q.GetUser(r.Context(), db.GetUserParams{ID: userID, GroupID: claims.GroupID}); err != nil {
			WriteError(w, http.StatusBadRequest, "booking_participant_invalid_target")
			return
		}
		params.UserID = pgtype.Text{String: userID, Valid: true}
	} else {
		teamID, err := parseUUID(*req.TeamID)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "booking_participant_invalid_target")
			return
		}
		if booking.UsedByTeamID.Valid && teamID == booking.UsedByTeamID {
			WriteError(w, http.StatusBadRequest, "booking_participant_redundant_target")
			return
		}
		if _, err := h.Q.GetTeamByID(r.Context(), db.GetTeamByIDParams{ID: teamID, GroupID: claims.GroupID}); err != nil {
			WriteError(w, http.StatusBadRequest, "booking_participant_invalid_target")
			return
		}
		params.TeamID = teamID
	}

	if _, err := h.Q.CreateBookingParticipant(r.Context(), params); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			WriteError(w, http.StatusConflict, "booking_participant_duplicate")
			return
		}
		slog.Error("failed to add booking participant", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to add booking participant")
		return
	}

	h.writeParticipants(w, r, claims, bookingID, http.StatusCreated)
}

// RemoveParticipant unlinks a participant from a booking.
func (h *BookingHandler) RemoveParticipant(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	participantID, err := parseUUID(chi.URLParam(r, "participantId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid participant id")
		return
	}

	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !h.canManageBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	removed, err := h.Q.DeleteBookingParticipant(r.Context(), db.DeleteBookingParticipantParams{
		ID: participantID, BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		slog.Error("failed to remove booking participant", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to remove booking participant")
		return
	}
	if removed == 0 {
		WriteError(w, http.StatusNotFound, "booking_participant_not_found")
		return
	}

	h.writeParticipants(w, r, claims, bookingID, http.StatusOK)
}

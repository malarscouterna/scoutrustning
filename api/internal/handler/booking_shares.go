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

// sharePermission returns the caller's effective permission on a booking
// ("edit" or "view"), or "" when the booking is not shared with them. A direct
// user share and a team share both count; edit wins over view.
func (h *BookingHandler) sharePermission(ctx context.Context, claims auth.Claims, bookingID pgtype.UUID) string {
	permission, err := h.Q.GetBookingSharePermission(ctx, db.GetBookingSharePermissionParams{
		BookingID: bookingID,
		GroupID:   claims.GroupID,
		UserID:    claims.MemberID,
		TeamNames: claims.TeamNames(),
	})
	if err != nil {
		return ""
	}
	return permission
}

// canManageBooking covers owners, equipment managers and members of the
// booking's primary team. Shared users never qualify - only these three may
// manage shares or cancel the booking.
func (h *BookingHandler) canManageBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	if claims.MemberID == b.CreatedBy {
		return true
	}
	if claims.IsManager() {
		return true
	}
	return h.isPrimaryTeamMember(ctx, claims, b)
}

// canViewBooking is canViewBookingAs with the share permission looked up.
func (h *BookingHandler) canViewBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	return h.canViewBookingAs(ctx, claims, b, h.sharePermission(ctx, claims, b.ID))
}

func (h *BookingHandler) canViewBookingAs(ctx context.Context, claims auth.Claims, b bookingAccess, permission string) bool {
	return h.canManageBooking(ctx, claims, b) || permission != ""
}

// canEditBooking allows owners, managers, primary-team members and shares with
// the edit permission.
func (h *BookingHandler) canEditBooking(ctx context.Context, claims auth.Claims, b bookingAccess) bool {
	if h.canManageBooking(ctx, claims, b) {
		return true
	}
	return h.sharePermission(ctx, claims, b.ID) == "edit"
}

// callerAccess describes the caller's relationship to the booking for the
// detail response: owner, manager (equipment manager or primary-team member),
// edit, view, or "" when they have no access.
func (h *BookingHandler) callerAccess(ctx context.Context, claims auth.Claims, b bookingAccess, sharePermission string) string {
	switch {
	case claims.MemberID == b.CreatedBy:
		return "owner"
	case claims.IsManager():
		return "manager"
	case h.isPrimaryTeamMember(ctx, claims, b):
		return "manager"
	case sharePermission == "edit":
		return "edit"
	case sharePermission != "":
		return "view"
	default:
		return ""
	}
}

// bookingShareResponse is the API shape of one share row. User and team details
// are flattened, with the irrelevant half left null.
type bookingShareResponse struct {
	ID                    string  `json:"id"`
	UserID                *string `json:"user_id"`
	TeamID                *string `json:"team_id"`
	Name                  string  `json:"name"`
	Picture               *string `json:"picture"`
	Email                 *string `json:"email"`
	TeamName              *string `json:"team_name"`
	TeamType              *string `json:"team_type"`
	TeamNotificationEmail *string `json:"team_notification_email"`
	Permission            string  `json:"permission"`
}

func bookingShareResponses(rows []db.ListBookingSharesRow) []bookingShareResponse {
	result := make([]bookingShareResponse, 0, len(rows))
	for _, s := range rows {
		resp := bookingShareResponse{
			ID:         formatUUID(s.ID),
			Permission: s.Permission,
		}
		if s.UserID.Valid {
			userID := s.UserID.String
			resp.UserID = &userID
			resp.Name = s.UserName.String
			if s.UserPicture.Valid {
				picture := s.UserPicture.String
				resp.Picture = &picture
			}
			if s.UserEmail.Valid {
				email := s.UserEmail.String
				resp.Email = &email
			}
		}
		if s.TeamID.Valid {
			teamID := formatUUID(s.TeamID)
			resp.TeamID = &teamID
			resp.Name = s.TeamName.String
			teamName := s.TeamName.String
			resp.TeamName = &teamName
			teamType := s.TeamType.String
			resp.TeamType = &teamType
			if s.TeamNotificationEmail.Valid {
				email := s.TeamNotificationEmail.String
				resp.TeamNotificationEmail = &email
			}
		}
		result = append(result, resp)
	}
	return result
}

// writeShares responds with the booking's current share list.
func (h *BookingHandler) writeShares(w http.ResponseWriter, r *http.Request, claims auth.Claims, bookingID pgtype.UUID, status int) {
	rows, err := h.Q.ListBookingShares(r.Context(), db.ListBookingSharesParams{
		BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		slog.Error("failed to list booking shares", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list booking shares")
		return
	}
	WriteJSON(w, status, bookingShareResponses(rows))
}

// AddShare shares a booking with a user or a team, with edit or view permission.
func (h *BookingHandler) AddShare(w http.ResponseWriter, r *http.Request) {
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
		UserID     *string `json:"user_id"`
		TeamID     *string `json:"team_id"`
		Permission string  `json:"permission"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Permission != "edit" && req.Permission != "view" {
		WriteError(w, http.StatusBadRequest, "booking_share_invalid_permission")
		return
	}

	hasUser := req.UserID != nil && strings.TrimSpace(*req.UserID) != ""
	hasTeam := req.TeamID != nil && strings.TrimSpace(*req.TeamID) != ""
	if hasUser == hasTeam {
		WriteError(w, http.StatusBadRequest, "booking_share_invalid_target")
		return
	}

	params := db.CreateBookingShareParams{
		GroupID:    claims.GroupID,
		BookingID:  bookingID,
		Permission: req.Permission,
		CreatedBy:  claims.MemberID,
	}

	if hasUser {
		userID := *req.UserID
		if userID == booking.CreatedBy {
			WriteError(w, http.StatusBadRequest, "booking_share_redundant_target")
			return
		}
		if _, err := h.Q.GetUser(r.Context(), db.GetUserParams{ID: userID, GroupID: claims.GroupID}); err != nil {
			WriteError(w, http.StatusBadRequest, "booking_share_invalid_target")
			return
		}
		params.UserID = pgtype.Text{String: userID, Valid: true}
	} else {
		teamID, err := parseUUID(*req.TeamID)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "booking_share_invalid_target")
			return
		}
		if booking.UsedByTeamID.Valid && teamID == booking.UsedByTeamID {
			WriteError(w, http.StatusBadRequest, "booking_share_redundant_target")
			return
		}
		if _, err := h.Q.GetTeamByID(r.Context(), db.GetTeamByIDParams{ID: teamID, GroupID: claims.GroupID}); err != nil {
			WriteError(w, http.StatusBadRequest, "booking_share_invalid_target")
			return
		}
		params.TeamID = teamID
	}

	if _, err := h.Q.CreateBookingShare(r.Context(), params); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			WriteError(w, http.StatusConflict, "booking_share_duplicate")
			return
		}
		slog.Error("failed to add booking share", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to add booking share")
		return
	}

	h.writeShares(w, r, claims, bookingID, http.StatusCreated)
}

// RemoveShare removes a share from a booking.
func (h *BookingHandler) RemoveShare(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	bookingID, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	shareID, err := parseUUID(chi.URLParam(r, "shareId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid share id")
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

	removed, err := h.Q.DeleteBookingShare(r.Context(), db.DeleteBookingShareParams{
		ID: shareID, BookingID: bookingID, GroupID: claims.GroupID,
	})
	if err != nil {
		slog.Error("failed to remove booking share", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to remove booking share")
		return
	}
	if removed == 0 {
		WriteError(w, http.StatusNotFound, "booking_share_not_found")
		return
	}

	h.writeShares(w, r, claims, bookingID, http.StatusOK)
}

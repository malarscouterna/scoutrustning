package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// Reasons reported for a package line that could not be added in full.
const (
	applyReasonStale        = "stale"
	applyReasonAvailability = "insufficient_availability"
	// applyReasonApproval: the booking is already picked up, which is never
	// reopened for approval, so articles that need approval are not added.
	applyReasonApproval = "requires_approval"
)

type applyPackageLineResult struct {
	CommercialName string `json:"commercial_name"`
	LocationName   string `json:"location_name"`
	Requested      int    `json:"requested"`
	Added          int    `json:"added"`
	// Reason is empty when the line was added in full.
	Reason string `json:"reason"`
}

type applyPackageResponse struct {
	// Added is the total number of articles added to the booking.
	Added int                      `json:"added"`
	Items []applyPackageLineResult `json:"items"`
}

// ApplyPackage adds a package's lines to a booking. It is additive: quantities
// sum with what the booking already holds. Lines that are stale or have fewer
// free articles than requested are added as far as possible and reported, never
// dropped silently. Everything runs in one transaction and counts as a single
// item change (one reopen, one items_changed event). Applies are serialised per
// group with a transaction-scoped advisory lock, so concurrent applies neither
// collide on the same booking nor take the same articles.
func (h *BookingHandler) ApplyPackage(w http.ResponseWriter, r *http.Request) {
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
	if !h.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !isEditable(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	var req struct {
		PackageID string `json:"package_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	packageID, err := parseUUID(req.PackageID)
	if err != nil || !packageID.Valid {
		WriteError(w, http.StatusBadRequest, "package_id required")
		return
	}
	pkg, err := h.Q.GetPackage(r.Context(), db.GetPackageParams{
		ID: packageID, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "package not found")
		return
	}
	if pkg.Archived {
		WriteError(w, http.StatusConflict, "package_archived")
		return
	}

	tx, err := h.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to apply package")
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	// A copy of the handler whose queries run inside the transaction, so the
	// shared add-items path is atomic without changing its signatures.
	txh := *h
	txh.Q = h.Q.WithTx(tx)

	if err := txh.Q.LockGroupForPackageApply(r.Context(), claims.GroupID); err != nil {
		slog.Error("failed to lock for package apply", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to apply package")
		return
	}
	// The booking may have changed while waiting for the lock.
	booking, err = txh.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return
	}
	if !txh.canEditBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !isEditable(booking.Status) {
		WriteError(w, http.StatusBadRequest, "booking is not editable")
		return
	}

	lines, err := txh.Q.ListPackageItems(r.Context(), db.ListPackageItemsParams{
		GroupID: claims.GroupID, PackageIds: []pgtype.UUID{pkg.ID},
	})
	if err != nil {
		slog.Error("failed to load package items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to apply package")
		return
	}
	available, err := txh.availableForNewItems(r.Context(), claims.GroupID, booking)
	if err != nil {
		slog.Error("failed to check availability", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to check availability")
		return
	}

	// Lines are unique per (product type, location), so their article sets are
	// disjoint and one availability snapshot serves every line.
	resp := applyPackageResponse{Items: make([]applyPackageLineResult, 0, len(lines))}
	var toAdd []db.AvailableArticlesExcludingBookingRow
	for _, line := range lines {
		inLine := func(a db.AvailableArticlesExcludingBookingRow) bool {
			return a.LocationID == line.LocationID && linkScopeKey(a.CommercialName, a.CommonName) == line.CommercialName
		}
		// A picked-up booking is never reopened, so nothing needing approval
		// may be added to it (the rule the add-item sheet applies to everyone).
		eligible := inLine
		if booking.Status == "picked_up" {
			eligible = func(a db.AvailableArticlesExcludingBookingRow) bool {
				return inLine(a) && a.ApprovalLevel == "none"
			}
		}
		picked := pickAvailable(available, eligible, int(line.Quantity))
		result := applyPackageLineResult{
			CommercialName: line.CommercialName,
			LocationName:   line.LocationName,
			Requested:      int(line.Quantity),
			Added:          len(picked),
		}
		switch {
		case line.AvailableArticles == 0:
			result.Reason = applyReasonStale
		case len(picked) < int(line.Quantity):
			result.Reason = applyReasonAvailability
			if len(pickAvailable(available, inLine, int(line.Quantity))) > len(picked) {
				result.Reason = applyReasonApproval
			}
		}
		toAdd = append(toAdd, picked...)
		resp.Items = append(resp.Items, result)
	}
	resp.Added = len(toAdd)

	if len(toAdd) > 0 {
		if _, err := txh.addArticlesToBooking(r.Context(), claims, &booking, toAdd); err != nil {
			slog.Error("failed to add package items", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to apply package")
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to apply package")
		return
	}
	WriteJSON(w, http.StatusOK, resp)
}

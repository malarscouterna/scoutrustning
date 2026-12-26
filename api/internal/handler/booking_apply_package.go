package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"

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
// dropped silently. Everything runs in one transaction holding the group's
// assignment lock (see booking_assignment.go) and counts as a single item
// change (one reopen, one items_changed event).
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
		// MissingOnly adds only what the booking is short of, instead of the
		// lines' full quantities.
		MissingOnly bool `json:"missing_only"`
		// CommercialName and LocationID limit the call to one line.
		CommercialName string `json:"commercial_name"`
		LocationID     string `json:"location_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var onlyLocation pgtype.UUID
	if req.CommercialName != "" || req.LocationID != "" {
		onlyLocation, err = parseUUID(req.LocationID)
		if err != nil || !onlyLocation.Valid || req.CommercialName == "" {
			WriteError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	pkg, ok := h.usablePackage(w, r, claims, req.PackageID)
	if !ok {
		return
	}

	txh, tx, booking, ok := h.lockBookingForAssignment(w, r, claims, bookingID)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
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
	if onlyLocation.Valid {
		lines = slices.DeleteFunc(lines, func(l db.ListPackageItemsRow) bool {
			return l.CommercialName != req.CommercialName || l.LocationID != onlyLocation
		})
	}
	if req.MissingOnly {
		// Counted under the lock, so a repeated request adds nothing twice.
		items, err := txh.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{
			BookingID: bookingID, GroupID: claims.GroupID,
		})
		if err != nil {
			slog.Error("failed to list booking items", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to apply package")
			return
		}
		booked := map[packageLineKey]int{}
		for _, line := range bookingLines(items) {
			booked[line.key] = line.quantity
		}
		for i := range lines {
			have := booked[packageLineKey{name: lines[i].CommercialName, location: lines[i].LocationID}]
			lines[i].Quantity = max(lines[i].Quantity-int32(have), 0)
		}
		lines = slices.DeleteFunc(lines, func(l db.ListPackageItemsRow) bool { return l.Quantity == 0 })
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
		if _, err := txh.addArticlesToBooking(r.Context(), claims, &booking, toAdd, duringPickup(r, booking.Status)); err != nil {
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

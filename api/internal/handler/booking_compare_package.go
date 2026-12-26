package handler

import (
	"cmp"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// bookingLine is what a booking holds of one product type at one location.
type bookingLine struct {
	key          packageLineKey
	locationName string
	quantity     int
}

// bookingLines counts a booking's items per (product type, location), the grain
// of a package line. Items not picked up are not part of it.
func bookingLines(items []db.ListBookingItemsRow) []bookingLine {
	var lines []bookingLine
	index := map[packageLineKey]int{}
	for _, item := range items {
		if item.PickupStatus.String == "not_picked_up" {
			continue
		}
		key := packageLineKey{name: linkScopeKey(item.CommercialName, item.CommonName), location: item.LocationID}
		i, ok := index[key]
		if !ok {
			i = len(lines)
			index[key] = i
			lines = append(lines, bookingLine{key: key, locationName: item.LocationName})
		}
		lines[i].quantity++
	}
	return lines
}

type compareLine struct {
	CommercialName string `json:"commercial_name"`
	LocationID     string `json:"location_id"`
	LocationName   string `json:"location_name"`
	Booked         int    `json:"booked"`
	InPackage      int    `json:"in_package"`
	// Stale marks a package line no article matches any more.
	Stale bool `json:"stale"`
}

type compareResponse struct {
	// Missing lines are in the package only, Extra ones in the booking only,
	// and Differing ones in both with different quantities.
	Missing   []compareLine `json:"missing"`
	Extra     []compareLine `json:"extra"`
	Differing []compareLine `json:"differing"`
	Matching  int           `json:"matching"`
}

func compareLines(booked []bookingLine, pkg []db.ListPackageItemsRow) compareResponse {
	out := compareResponse{Missing: []compareLine{}, Extra: []compareLine{}, Differing: []compareLine{}}
	rest := make(map[packageLineKey]bookingLine, len(booked))
	for _, line := range booked {
		rest[line.key] = line
	}
	for _, row := range pkg {
		key := packageLineKey{name: row.CommercialName, location: row.LocationID}
		have := rest[key].quantity
		delete(rest, key)
		line := compareLine{
			CommercialName: row.CommercialName, LocationID: formatUUID(row.LocationID), LocationName: row.LocationName,
			Booked: have, InPackage: int(row.Quantity), Stale: row.AvailableArticles == 0,
		}
		switch {
		case have == 0:
			out.Missing = append(out.Missing, line)
		case have != int(row.Quantity):
			out.Differing = append(out.Differing, line)
		default:
			out.Matching++
		}
	}
	for _, line := range rest {
		out.Extra = append(out.Extra, compareLine{
			CommercialName: line.key.name, LocationID: formatUUID(line.key.location),
			LocationName: line.locationName, Booked: line.quantity,
		})
	}
	slices.SortFunc(out.Extra, func(a, b compareLine) int {
		return cmp.Or(strings.Compare(a.CommercialName, b.CommercialName), strings.Compare(a.LocationName, b.LocationName))
	})
	return out
}

// ComparePackage reports how a booking differs from a package. Read only.
func (h *BookingHandler) ComparePackage(w http.ResponseWriter, r *http.Request) {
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
	if !h.canViewBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	pkg, ok := h.usablePackage(w, r, claims, r.URL.Query().Get("package_id"))
	if !ok {
		return
	}
	items, err := h.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{BookingID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		slog.Error("failed to list booking items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to compare package")
		return
	}
	lines, err := h.Q.ListPackageItems(r.Context(), db.ListPackageItemsParams{GroupID: claims.GroupID, PackageIds: []pgtype.UUID{pkg.ID}})
	if err != nil {
		slog.Error("failed to load package items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to compare package")
		return
	}
	WriteJSON(w, http.StatusOK, compareLines(bookingLines(items), lines))
}

// usablePackage loads a package the caller may see and use: visible to them and
// not archived. It writes the error response on failure.
func (h *BookingHandler) usablePackage(w http.ResponseWriter, r *http.Request, claims auth.Claims, rawID string) (db.Package, bool) {
	id, err := parseUUID(rawID)
	if err != nil || !id.Valid {
		WriteError(w, http.StatusBadRequest, "package_id required")
		return db.Package{}, false
	}
	pkg, err := h.Q.GetPackage(r.Context(), db.GetPackageParams{
		ID: id, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "package not found")
		return db.Package{}, false
	}
	if pkg.Archived {
		WriteError(w, http.StatusConflict, "package_archived")
		return db.Package{}, false
	}
	return pkg, true
}

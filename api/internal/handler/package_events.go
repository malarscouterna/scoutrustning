package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// packageEventLine is the detail of an item_added, item_removed or
// item_quantity_changed event. The location name is kept as it was, so the
// history stays readable if the location changes.
type packageEventLine struct {
	CommercialName string `json:"commercial_name"`
	LocationID     string `json:"location_id"`
	LocationName   string `json:"location_name"`
	Quantity       int32  `json:"quantity"`
	OldQuantity    int32  `json:"old_quantity,omitempty"`
}

// packageEvent is one history entry waiting to be written.
type packageEvent struct {
	eventType string
	detail    any
}

// packageChanges lists the history entries for an update of a package. The
// line slices are nil when the update left the lines alone.
func packageChanges(before, after db.Package, oldLines, newLines []db.ListPackageItemsRow) []packageEvent {
	var events []packageEvent
	if after.Name != before.Name {
		events = append(events, packageEvent{"renamed", map[string]string{"from": before.Name, "to": after.Name}})
	}
	if after.Visibility != before.Visibility {
		events = append(events, packageEvent{"visibility_changed", map[string]string{"from": before.Visibility, "to": after.Visibility}})
	}

	line := func(row db.ListPackageItemsRow) packageEventLine {
		return packageEventLine{
			CommercialName: row.CommercialName,
			LocationID:     formatUUID(row.LocationID),
			LocationName:   row.LocationName,
			Quantity:       row.Quantity,
		}
	}
	old := make(map[packageLineKey]db.ListPackageItemsRow, len(oldLines))
	for _, row := range oldLines {
		old[packageLineKey{name: row.CommercialName, location: row.LocationID}] = row
	}
	for _, row := range newLines {
		key := packageLineKey{name: row.CommercialName, location: row.LocationID}
		previous, existed := old[key]
		delete(old, key)
		switch {
		case !existed:
			events = append(events, packageEvent{"item_added", line(row)})
		case previous.Quantity != row.Quantity:
			detail := line(row)
			detail.OldQuantity = previous.Quantity
			events = append(events, packageEvent{"item_quantity_changed", detail})
		}
	}
	// What is left was removed; keep the stored line order.
	for _, row := range oldLines {
		if _, removed := old[packageLineKey{name: row.CommercialName, location: row.LocationID}]; removed {
			events = append(events, packageEvent{"item_removed", line(row)})
		}
	}

	if after.Archived != before.Archived {
		eventType := "unarchived"
		if after.Archived {
			eventType = "archived"
		}
		events = append(events, packageEvent{eventType, struct{}{}})
	}
	return events
}

// logPackageEvents writes history entries. q is bound to the transaction of
// the change, so the history never disagrees with the package.
func logPackageEvents(r *http.Request, q *db.Queries, claims auth.Claims, pkg db.Package, events ...packageEvent) error {
	for _, e := range events {
		detail, err := json.Marshal(e.detail)
		if err != nil {
			return err
		}
		if err := q.CreatePackageEvent(r.Context(), db.CreatePackageEventParams{
			GroupID: claims.GroupID, PackageID: pkg.ID, UserID: claims.MemberID,
			EventType: e.eventType, Detail: detail,
		}); err != nil {
			return err
		}
	}
	return nil
}

type packageEventResponse struct {
	ID          string          `json:"id"`
	UserID      string          `json:"user_id"`
	UserName    string          `json:"user_name"`
	UserPicture *string         `json:"user_picture"`
	EventType   string          `json:"event_type"`
	Detail      json.RawMessage `json:"detail"`
	CreatedAt   time.Time       `json:"created_at"`
}

// Events returns a package's edit history to those who manage packages.
func (h *PackageHandler) Events(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	if !h.canManage(r, claims) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	pkg, err := h.Q.GetPackage(r.Context(), db.GetPackageParams{
		ID: id, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "package not found")
		return
	}
	rows, err := h.Q.ListPackageEvents(r.Context(), db.ListPackageEventsParams{GroupID: claims.GroupID, PackageID: pkg.ID})
	if err != nil {
		slog.Error("failed to list package events", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list events")
		return
	}
	out := make([]packageEventResponse, 0, len(rows))
	for _, row := range rows {
		var picture *string
		if row.UserPicture.Valid {
			picture = &row.UserPicture.String
		}
		out = append(out, packageEventResponse{
			ID: formatUUID(row.ID), UserID: row.UserID, UserName: row.UserName, UserPicture: picture,
			EventType: row.EventType, Detail: row.Detail, CreatedAt: row.CreatedAt.Time,
		})
	}
	WriteJSON(w, http.StatusOK, out)
}

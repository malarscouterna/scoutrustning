package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

const (
	maxPackageNameLen      = 200
	maxPackageDescLen      = 2000
	maxPackageItems        = 200
	maxPackageItemQuantity = 999
	maxPackageTags         = 10
	maxPackageTagLen       = 40
)

// accessLevels lists the access levels from lowest to highest.
var accessLevels = []string{auth.AccessView, auth.AccessBook, auth.AccessTrusted, auth.AccessManager}

// PackageHandler serves equipment packages: preconfigured sets of equipment
// lines (product type + location + quantity) that can be applied to a booking.
type PackageHandler struct {
	Q     *db.Queries
	Pool  *pgxpool.Pool
	Perms *PermissionCache
	// ImageDir holds the product image files used for package covers.
	ImageDir string
}

func (h *PackageHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Get("/catalog", h.Catalog)
	r.Post("/", h.Create)
	r.Get("/{id}", h.Get)
	r.Get("/{id}/events", h.Events)
	r.Put("/{id}", h.Update)
	r.Delete("/{id}", h.Delete)
	r.Post("/{id}/image", h.UploadImage)
	r.Post("/{id}/image/from-shared", h.ImageFromShared)
	r.Delete("/{id}/image", h.DeleteImage)
	return r
}

type packageItemResponse struct {
	ID                string `json:"id"`
	CommercialName    string `json:"commercial_name"`
	LocationID        string `json:"location_id"`
	LocationName      string `json:"location_name"`
	Quantity          int32  `json:"quantity"`
	AvailableArticles int32  `json:"available_articles"`
	Stale             bool   `json:"stale"`
}

type packageImageResponse struct {
	ID          string `json:"id"`
	FileID      string `json:"file_id"`
	Format      string `json:"format"`
	Title       string `json:"title"`
	Attribution string `json:"attribution"`
}

type packageResponse struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Visibility  string                `json:"visibility"`
	Archived    bool                  `json:"archived"`
	Tags        []string              `json:"tags"`
	Image       *packageImageResponse `json:"image"`
	CreatedBy   *string               `json:"created_by"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
	Items       []packageItemResponse `json:"items"`
}

type packageItemRequest struct {
	CommercialName string `json:"commercial_name"`
	LocationID     string `json:"location_id"`
	Quantity       int    `json:"quantity"`
}

// packageRequest is the whole package as sent on create and update. On update
// an omitted visibility, archived or items keeps the stored value; an empty
// items array removes every line.
type packageRequest struct {
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Visibility  *string               `json:"visibility"`
	Archived    *bool                 `json:"archived"`
	Tags        *[]string             `json:"tags"`
	Items       *[]packageItemRequest `json:"items"`
	// FromBookingID, on create only, fills the lines from a booking instead
	// of Items.
	FromBookingID string `json:"from_booking_id"`
}

// visibleLevels returns the package visibility levels a caller with the given
// access level may see.
func visibleLevels(maxAccess string) []string {
	var levels []string
	for _, level := range accessLevels {
		if auth.AccessAtLeast(maxAccess, level) {
			levels = append(levels, level)
		}
	}
	return levels
}

func (h *PackageHandler) canManage(r *http.Request, claims auth.Claims) bool {
	return auth.AccessAtLeast(claims.MaxAccess, h.Perms.Get(r, claims.GroupID).PackageManage)
}

// managedPackageID checks that the caller may manage packages and reads the
// package id from the URL. It writes the error response on failure.
func (h *PackageHandler) managedPackageID(w http.ResponseWriter, r *http.Request) (auth.Claims, pgtype.UUID, bool) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	if !h.canManage(r, claims) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return claims, pgtype.UUID{}, false
	}
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return claims, pgtype.UUID{}, false
	}
	return claims, id, true
}

// visiblePackage loads a package the caller's access level may see.
func visiblePackage(ctx context.Context, q *db.Queries, claims auth.Claims, id pgtype.UUID) (db.Package, error) {
	return q.GetPackage(ctx, db.GetPackageParams{
		ID: id, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
}

func packageItemResponses(rows []db.ListPackageItemsRow) []packageItemResponse {
	items := make([]packageItemResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, packageItemResponse{
			ID:                formatUUID(row.ID),
			CommercialName:    row.CommercialName,
			LocationID:        formatUUID(row.LocationID),
			LocationName:      row.LocationName,
			Quantity:          row.Quantity,
			AvailableArticles: row.AvailableArticles,
			Stale:             row.AvailableArticles == 0,
		})
	}
	return items
}

// packageResponses builds the API shape for the packages with one query for
// all their lines.
func packageResponses(r *http.Request, q *db.Queries, groupID string, pkgs []db.Package) ([]packageResponse, error) {
	ids := make([]pgtype.UUID, len(pkgs))
	for i, p := range pkgs {
		ids[i] = p.ID
	}
	rows, err := q.ListPackageItems(r.Context(), db.ListPackageItemsParams{GroupID: groupID, PackageIds: ids})
	if err != nil {
		return nil, err
	}
	imageRows, err := q.ListPackageImages(r.Context(), db.ListPackageImagesParams{GroupID: groupID, PackageIds: ids})
	if err != nil {
		return nil, err
	}
	images := make(map[pgtype.UUID]*packageImageResponse, len(imageRows))
	for _, row := range imageRows {
		images[row.PackageID] = &packageImageResponse{
			ID:          formatUUID(row.ImageID),
			FileID:      formatUUID(row.FileID),
			Format:      row.Format,
			Title:       row.Title,
			Attribution: row.Attribution,
		}
	}
	byPackage := make(map[pgtype.UUID][]db.ListPackageItemsRow, len(pkgs))
	for _, row := range rows {
		byPackage[row.PackageID] = append(byPackage[row.PackageID], row)
	}
	out := make([]packageResponse, 0, len(pkgs))
	for _, p := range pkgs {
		var createdBy *string
		if p.CreatedBy.Valid {
			createdBy = &p.CreatedBy.String
		}
		tags := p.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, packageResponse{
			ID:          formatUUID(p.ID),
			Tags:        tags,
			Image:       images[p.ID],
			Name:        p.Name,
			Description: p.Description,
			Visibility:  p.Visibility,
			Archived:    p.Archived,
			CreatedBy:   createdBy,
			CreatedAt:   p.CreatedAt.Time,
			UpdatedAt:   p.UpdatedAt.Time,
			Items:       packageItemResponses(byPackage[p.ID]),
		})
	}
	return out, nil
}

func (h *PackageHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	includeArchived := r.URL.Query().Get("include_archived") == "true" && h.canManage(r, claims)

	pkgs, err := h.Q.ListPackages(r.Context(), db.ListPackagesParams{
		GroupID:         claims.GroupID,
		Visibilities:    visibleLevels(claims.MaxAccess),
		IncludeArchived: includeArchived,
	})
	if err != nil {
		slog.Error("failed to list packages", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list packages")
		return
	}
	out, err := packageResponses(r, h.Q, claims.GroupID, pkgs)
	if err != nil {
		slog.Error("failed to list package items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list packages")
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PackageHandler) Get(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	pkg, err := visiblePackage(r.Context(), h.Q, claims, id)
	if err != nil || (pkg.Archived && !h.canManage(r, claims)) {
		WriteError(w, http.StatusNotFound, "package not found")
		return
	}
	out, err := packageResponses(r, h.Q, claims.GroupID, []db.Package{pkg})
	if err != nil {
		slog.Error("failed to load package items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to load package")
		return
	}
	WriteJSON(w, http.StatusOK, out[0])
}

// packageLines is a validated, parsed items payload as parallel arrays.
type packageLines struct {
	names      []string
	locationID []pgtype.UUID
	quantities []int32
}

func (l packageLines) key(i int) packageLineKey {
	return packageLineKey{name: l.names[i], location: l.locationID[i]}
}

type packageLineKey struct {
	name     string
	location pgtype.UUID
}

// parsePackageLines validates the shape of the submitted lines. It returns an
// error key for the response when a line is malformed.
func parsePackageLines(items []packageItemRequest) (packageLines, string) {
	if len(items) > maxPackageItems {
		return packageLines{}, "too_many_items"
	}
	lines := packageLines{
		names:      make([]string, 0, len(items)),
		locationID: make([]pgtype.UUID, 0, len(items)),
		quantities: make([]int32, 0, len(items)),
	}
	seen := make(map[packageLineKey]bool, len(items))
	for _, item := range items {
		if item.CommercialName == "" {
			return packageLines{}, "commercial_name_required"
		}
		loc, err := parseUUID(item.LocationID)
		if err != nil || !loc.Valid {
			return packageLines{}, "invalid_location_id"
		}
		if item.Quantity < 1 || item.Quantity > maxPackageItemQuantity {
			return packageLines{}, "invalid_quantity"
		}
		key := packageLineKey{name: item.CommercialName, location: loc}
		if seen[key] {
			return packageLines{}, "duplicate_item"
		}
		seen[key] = true
		lines.names = append(lines.names, item.CommercialName)
		lines.locationID = append(lines.locationID, loc)
		lines.quantities = append(lines.quantities, int32(item.Quantity))
	}
	return lines, ""
}

// validateNewLines checks that every line not in `existing` matches at least
// one non-archived article in the caller's group. Lines that are already part
// of the package are not rechecked, so a package whose articles were archived
// since can still be saved. It writes the error response and returns false on
// failure.
func (h *PackageHandler) validateNewLines(w http.ResponseWriter, r *http.Request, q *db.Queries, groupID string, lines packageLines, existing map[packageLineKey]bool) (ok bool) {
	var names []string
	var locations []pgtype.UUID
	for i := range lines.names {
		if existing[lines.key(i)] {
			continue
		}
		names = append(names, lines.names[i])
		locations = append(locations, lines.locationID[i])
	}
	if len(names) == 0 {
		return true
	}
	found, err := q.ExistingArticleGroups(r.Context(), db.ExistingArticleGroupsParams{
		GroupID: groupID, Names: names, LocationIds: locations,
	})
	if err != nil {
		slog.Error("failed to check package lines", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to save package")
		return false
	}
	have := make(map[packageLineKey]bool, len(found))
	for _, f := range found {
		have[packageLineKey{name: f.CommercialName, location: f.LocationID}] = true
	}
	for i := range names {
		if !have[packageLineKey{name: names[i], location: locations[i]}] {
			WriteErrorWithParams(w, http.StatusBadRequest, "unknown_article_group", map[string]string{
				"commercial_name": names[i], "location_id": formatUUID(locations[i]),
			})
			return false
		}
	}
	return true
}

// validateVisibility checks that a requested visibility is valid and not above
// the caller's own access level. It writes the error response on failure.
func validateVisibility(w http.ResponseWriter, claims auth.Claims, visibility string) bool {
	if !validAccessLevel(visibility) {
		WriteError(w, http.StatusBadRequest, "invalid_visibility")
		return false
	}
	if !auth.AccessAtLeast(claims.MaxAccess, visibility) {
		WriteError(w, http.StatusForbidden, "visibility_above_access")
		return false
	}
	return true
}

// validateTextFields trims and checks name and description. It writes the
// error response and returns false on failure.
func validateTextFields(w http.ResponseWriter, req *packageRequest) bool {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if req.Name == "" {
		WriteError(w, http.StatusBadRequest, "name_required")
		return false
	}
	if utf8.RuneCountInString(req.Name) > maxPackageNameLen {
		WriteError(w, http.StatusBadRequest, "name_too_long")
		return false
	}
	if utf8.RuneCountInString(req.Description) > maxPackageDescLen {
		WriteError(w, http.StatusBadRequest, "description_too_long")
		return false
	}
	return true
}

func (h *PackageHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	if !h.canManage(r, claims) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	var req packageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !validateTextFields(w, &req) {
		return
	}
	visibility := auth.AccessBook
	if req.Visibility != nil {
		visibility = *req.Visibility
	}
	if !validateVisibility(w, claims, visibility) {
		return
	}
	var lines packageLines
	if req.Items != nil {
		if req.FromBookingID != "" {
			WriteError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		var errKey string
		if lines, errKey = parsePackageLines(*req.Items); errKey != "" {
			WriteError(w, http.StatusBadRequest, errKey)
			return
		}
	}
	// Lines taken from a booking come from its articles, so they need no
	// check against the catalogue: a product archived since is flagged stale.
	existing := map[packageLineKey]bool{}
	if req.FromBookingID != "" {
		var ok bool
		if lines, ok = h.linesFromBooking(w, r, claims, req.FromBookingID); !ok {
			return
		}
		for i := range lines.names {
			existing[lines.key(i)] = true
		}
	}
	tags := []string{}
	if req.Tags != nil {
		var errKey string
		if tags, errKey = normalizeTags(*req.Tags); errKey != "" {
			WriteError(w, http.StatusBadRequest, errKey)
			return
		}
	}

	tx, err := h.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to save package")
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	q := h.Q.WithTx(tx)

	if !h.validateNewLines(w, r, q, claims.GroupID, lines, existing) {
		return
	}
	pkg, err := q.CreatePackage(r.Context(), db.CreatePackageParams{
		GroupID:     claims.GroupID,
		Name:        req.Name,
		Description: req.Description,
		Tags:        tags,
		Visibility:  visibility,
		CreatedBy:   pgtype.Text{String: claims.MemberID, Valid: true},
	})
	if err != nil {
		slog.Error("failed to create package", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to create package")
		return
	}
	if err := h.saveLines(r, q, claims.GroupID, pkg.ID, lines); err != nil {
		slog.Error("failed to save package lines", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to create package")
		return
	}
	if err := logPackageEvents(r, q, claims, pkg, packageEvent{"created", map[string]string{"name": pkg.Name}}); err != nil {
		slog.Error("failed to log package event", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to create package")
		return
	}
	out, err := packageResponses(r, q, claims.GroupID, []db.Package{pkg})
	if err != nil {
		slog.Error("failed to load package items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to create package")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to create package")
		return
	}
	WriteJSON(w, http.StatusCreated, out[0])
}

// linesFromBooking turns a booking the caller may view into package lines: one
// per (product type, location), counting its items. Items not picked up are
// left out. It writes the error response and returns false on failure.
func (h *PackageHandler) linesFromBooking(w http.ResponseWriter, r *http.Request, claims auth.Claims, rawID string) (packageLines, bool) {
	var lines packageLines
	bookingID, err := parseUUID(rawID)
	if err != nil || !bookingID.Valid {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return lines, false
	}
	booking, err := h.Q.GetBooking(r.Context(), db.GetBookingParams{ID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		WriteError(w, http.StatusNotFound, "booking not found")
		return lines, false
	}
	bookings := &BookingHandler{Q: h.Q, Perms: h.Perms}
	if !bookings.canViewBooking(r.Context(), claims, accessFromGetBookingRow(booking)) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return lines, false
	}
	items, err := h.Q.ListBookingItems(r.Context(), db.ListBookingItemsParams{BookingID: bookingID, GroupID: claims.GroupID})
	if err != nil {
		slog.Error("failed to list booking items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to create package")
		return lines, false
	}
	for _, line := range bookingLines(items) {
		lines.names = append(lines.names, line.key.name)
		lines.locationID = append(lines.locationID, line.key.location)
		lines.quantities = append(lines.quantities, int32(min(line.quantity, maxPackageItemQuantity)))
	}
	switch {
	case len(lines.names) == 0:
		WriteError(w, http.StatusBadRequest, "booking_has_no_items")
		return lines, false
	case len(lines.names) > maxPackageItems:
		WriteError(w, http.StatusBadRequest, "too_many_items")
		return lines, false
	}
	return lines, true
}

// saveLines makes the package's lines exactly the given set.
func (h *PackageHandler) saveLines(r *http.Request, q *db.Queries, groupID string, packageID pgtype.UUID, lines packageLines) error {
	names, locations := lines.names, lines.locationID
	if names == nil {
		names, locations = []string{}, []pgtype.UUID{}
	}
	if err := q.DeletePackageItemsNotIn(r.Context(), db.DeletePackageItemsNotInParams{
		GroupID: groupID, PackageID: packageID, Names: names, LocationIds: locations,
	}); err != nil {
		return err
	}
	if len(names) == 0 {
		return nil
	}
	return q.UpsertPackageItems(r.Context(), db.UpsertPackageItemsParams{
		GroupID: groupID, PackageID: packageID,
		Names: names, LocationIds: locations, Quantities: lines.quantities,
	})
}

func (h *PackageHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, id, ok := h.managedPackageID(w, r)
	if !ok {
		return
	}
	var req packageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !validateTextFields(w, &req) {
		return
	}
	var lines packageLines
	if req.Items != nil {
		var errKey string
		if lines, errKey = parsePackageLines(*req.Items); errKey != "" {
			WriteError(w, http.StatusBadRequest, errKey)
			return
		}
	}
	var newTags []string
	if req.Tags != nil {
		var errKey string
		if newTags, errKey = normalizeTags(*req.Tags); errKey != "" {
			WriteError(w, http.StatusBadRequest, errKey)
			return
		}
	}

	tx, err := h.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to save package")
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	q := h.Q.WithTx(tx)

	pkg, err := q.GetPackageForUpdate(r.Context(), db.GetPackageForUpdateParams{
		ID: id, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "package not found")
		return
	}
	if err != nil {
		slog.Error("failed to load package", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to save package")
		return
	}
	// Checked after the lookup so a package the caller cannot see stays a 404.
	if req.Visibility != nil && !validateVisibility(w, claims, *req.Visibility) {
		return
	}

	var oldLines, newLines []db.ListPackageItemsRow
	if req.Items != nil {
		lineParams := db.ListPackageItemsParams{GroupID: claims.GroupID, PackageIds: []pgtype.UUID{pkg.ID}}
		current, err := q.ListPackageItems(r.Context(), lineParams)
		if err != nil {
			slog.Error("failed to load package items", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to save package")
			return
		}
		existing := make(map[packageLineKey]bool, len(current))
		for _, row := range current {
			existing[packageLineKey{name: row.CommercialName, location: row.LocationID}] = true
		}
		if !h.validateNewLines(w, r, q, claims.GroupID, lines, existing) {
			return
		}
		if err := h.saveLines(r, q, claims.GroupID, pkg.ID, lines); err != nil {
			slog.Error("failed to save package lines", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to save package")
			return
		}
		oldLines = current
		if newLines, err = q.ListPackageItems(r.Context(), lineParams); err != nil {
			slog.Error("failed to load package items", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to save package")
			return
		}
	}

	params := db.UpdatePackageParams{
		ID: pkg.ID, GroupID: claims.GroupID,
		Name: req.Name, Description: req.Description,
		Visibility: pkg.Visibility, Archived: pkg.Archived, Tags: pkg.Tags,
	}
	if req.Tags != nil {
		params.Tags = newTags
	}
	if req.Visibility != nil {
		params.Visibility = *req.Visibility
	}
	if req.Archived != nil {
		params.Archived = *req.Archived
	}
	updated, err := q.UpdatePackage(r.Context(), params)
	if err != nil {
		slog.Error("failed to update package", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to save package")
		return
	}
	if err := logPackageEvents(r, q, claims, updated, packageChanges(pkg, updated, oldLines, newLines)...); err != nil {
		slog.Error("failed to log package event", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to save package")
		return
	}
	out, err := packageResponses(r, q, claims.GroupID, []db.Package{updated})
	if err != nil {
		slog.Error("failed to load package items", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to save package")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to save package")
		return
	}
	WriteJSON(w, http.StatusOK, out[0])
}

// Delete permanently removes an archived package, its lines and its cover.
func (h *PackageHandler) Delete(w http.ResponseWriter, r *http.Request) {
	claims, id, ok := h.managedPackageID(w, r)
	if !ok {
		return
	}

	tx, err := h.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to delete package")
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	q := h.Q.WithTx(tx)

	pkg, err := q.GetPackageForUpdate(r.Context(), db.GetPackageForUpdateParams{
		ID: id, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "package not found")
		return
	}
	if !pkg.Archived {
		WriteError(w, http.StatusConflict, "package_not_archived")
		return
	}
	if err := q.DeletePackage(r.Context(), db.DeletePackageParams{ID: pkg.ID, GroupID: claims.GroupID}); err != nil {
		slog.Error("failed to delete package", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to delete package")
		return
	}
	orphan, err := h.removeCoverRow(r.Context(), q, claims.GroupID, pkg.ImageID)
	if err != nil {
		slog.Error("failed to delete package cover", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to delete package")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to delete package")
		return
	}
	h.deleteOrphanedFiles(orphan)
	w.WriteHeader(http.StatusNoContent)
}

// normalizeTags trims, collapses whitespace, drops empty tags and removes
// case-insensitive duplicates, keeping the first spelling. It returns an error
// key when there are too many tags or one is too long (counted in characters).
func normalizeTags(in []string) ([]string, string) {
	tags := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		tag := strings.Join(strings.Fields(raw), " ")
		if tag == "" || seen[strings.ToLower(tag)] {
			continue
		}
		seen[strings.ToLower(tag)] = true
		tags = append(tags, tag)
	}
	if len(tags) > maxPackageTags {
		return nil, "too_many_tags"
	}
	for _, tag := range tags {
		if utf8.RuneCountInString(tag) > maxPackageTagLen {
			return nil, "tag_too_long"
		}
	}
	return tags, ""
}

// movePackageLines makes package lines follow a product type rename or a move
// to another location, like applyLinkScopeChange does for links. Lines are per
// location, so a line only moves once no non-archived article remains under
// the old (product type, location); otherwise the remaining copies keep it.
// When the package already has a line for the new key the two are merged by
// summing quantities, capped at the maximum.
func movePackageLines(ctx context.Context, q *db.Queries, groupID, oldScope string, oldLocation pgtype.UUID, newScope string, newLocation pgtype.UUID) error {
	if oldScope == "" || newScope == "" || (oldScope == newScope && oldLocation == newLocation) {
		return nil
	}
	inUse, err := q.ArticleGroupInUse(ctx, db.ArticleGroupInUseParams{
		GroupID: groupID, LocationID: oldLocation, ScopeKey: oldScope,
	})
	if err != nil || inUse {
		return err
	}
	if err := q.MergePackageItemsIntoExisting(ctx, db.MergePackageItemsIntoExistingParams{
		GroupID: groupID, OldName: oldScope, OldLocationID: oldLocation,
		NewName: newScope, NewLocationID: newLocation, MaxQuantity: maxPackageItemQuantity,
	}); err != nil {
		return err
	}
	if err := q.DeleteMergedPackageItems(ctx, db.DeleteMergedPackageItemsParams{
		GroupID: groupID, OldName: oldScope, OldLocationID: oldLocation,
		NewName: newScope, NewLocationID: newLocation,
	}); err != nil {
		return err
	}
	return q.MovePackageItems(ctx, db.MovePackageItemsParams{
		GroupID: groupID, OldName: oldScope, OldLocationID: oldLocation,
		NewName: newScope, NewLocationID: newLocation,
	})
}

// packageLineMoves collects the (product type, location) changes of a bulk
// article update so package lines can follow them once, after every article has
// been updated. A line moves only when all copies of its old key (which no
// longer has a non-archived article) went to the same new key; when they ended
// up in several places the line stays where it is.
type packageLineMoves struct {
	order []packageLineKey
	dests map[packageLineKey]map[packageLineKey]bool
}

func (m *packageLineMoves) add(oldScope string, oldLocation pgtype.UUID, newScope string, newLocation pgtype.UUID) {
	if m.dests == nil {
		m.dests = map[packageLineKey]map[packageLineKey]bool{}
	}
	oldKey := packageLineKey{name: oldScope, location: oldLocation}
	if m.dests[oldKey] == nil {
		m.dests[oldKey] = map[packageLineKey]bool{}
		m.order = append(m.order, oldKey)
	}
	m.dests[oldKey][packageLineKey{name: newScope, location: newLocation}] = true
}

// apply calls movePackageLines once per distinct old key that has a single
// destination. Run it after all the updates, in the same transaction.
func (m *packageLineMoves) apply(ctx context.Context, q *db.Queries, groupID string) error {
	for _, oldKey := range m.order {
		dests := m.dests[oldKey]
		if len(dests) != 1 {
			continue
		}
		for newKey := range dests {
			if err := movePackageLines(ctx, q, groupID, oldKey.name, oldKey.location, newKey.name, newKey.location); err != nil {
				return err
			}
		}
	}
	return nil
}

type packageCatalogEntry struct {
	CommercialName string `json:"commercial_name"`
	LocationID     string `json:"location_id"`
	LocationName   string `json:"location_name"`
	CategoryName   string `json:"category_name"`
	ArticleCount   int32  `json:"article_count"`
}

// Catalog lists every product type + location group with at least one
// non-archived article, independent of dates, so the package editor can offer
// exactly the lines that create and update accept.
func (h *PackageHandler) Catalog(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	if !h.canManage(r, claims) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	rows, err := h.Q.ListPackageCatalog(r.Context(), claims.GroupID)
	if err != nil {
		slog.Error("failed to list package catalog", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to list catalog")
		return
	}
	out := make([]packageCatalogEntry, 0, len(rows))
	for _, row := range rows {
		out = append(out, packageCatalogEntry{
			CommercialName: row.CommercialName,
			LocationID:     formatUUID(row.LocationID),
			LocationName:   row.LocationName,
			CategoryName:   row.CategoryName,
			ArticleCount:   row.ArticleCount,
		})
	}
	WriteJSON(w, http.StatusOK, out)
}

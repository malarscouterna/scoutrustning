package handler

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// CSV round-trip support: one parser shared by the preview and confirm
// endpoints, plus the import-compatible export. See
// docs/implementation/csv-roundtrip.md.

// csvExportHeader is the canonical import contract. The export writes exactly
// these columns (plus a BOM) so the file can be edited and re-imported.
var csvExportHeader = []string{
	"commercial_name",
	"common_name",
	"count",
	"description",
	"instructions",
	"manager_notes",
	"location",
	"place",
	"tags",
	"requires_approval",
	"individually_tracked",
}

// csvArticleFields is the normalized representation of one CSV row. It is also
// the shape the frontend sends back on confirm.
type csvArticleFields struct {
	CommercialName      string `json:"commercial_name"`
	CommonName          string `json:"common_name"`
	Count               int    `json:"count"`
	Description         string `json:"description"`
	Instructions        string `json:"instructions"`
	ManagerNotes        string `json:"manager_notes"`
	Location            string `json:"location"`
	Place               string `json:"place"`
	Tags                string `json:"tags"`
	RequiresApproval    string `json:"requires_approval"`
	IndividuallyTracked bool   `json:"individually_tracked"`
}

// csvArticleRow is one parsed data row. Error is a row-level parse error key
// (empty when the row parsed cleanly).
type csvArticleRow struct {
	RowNumber int
	Fields    csvArticleFields
	Error     string
}

// parseArticleCSV parses and normalizes every data row from r. It only returns
// an error when the header cannot be read; row-level problems become rows with
// Error set so preview can report them individually.
func parseArticleCSV(r io.Reader) ([]csvArticleRow, error) {
	reader := csv.NewReader(r)
	header, err := reader.Read()
	if err != nil {
		return nil, err
	}

	colIdx := map[string]int{}
	for i, col := range header {
		// The export writes a UTF-8 BOM so Excel decodes it correctly. Strip it
		// before normalizing the header, otherwise the first column becomes
		// "\ufeffcommercial_name" and a re-imported export loses that field.
		col = strings.TrimPrefix(col, "\ufeff")
		key := strings.ToLower(strings.TrimSpace(col))
		// Strip Haikuniq-style wrapping like `"cf: ...,type:text"`
		if strings.HasPrefix(key, "cf: ") {
			key = strings.TrimPrefix(key, "cf: ")
			if j := strings.Index(key, ","); j >= 0 {
				key = key[:j]
			}
		}
		colIdx[key] = i
	}
	col := func(record []string, name string) string {
		if i, ok := colIdx[name]; ok && i < len(record) {
			return strings.TrimSpace(record[i])
		}
		return ""
	}
	// colAny prefers the canonical column and falls back to legacy names
	// (old Mälarscouterna exports used "title"/"titelgrupp").
	colAny := func(record []string, names ...string) string {
		for _, name := range names {
			if v := col(record, name); v != "" {
				return v
			}
		}
		return ""
	}

	rows := []csvArticleRow{}
	rowNumber := 1
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		rowNumber++
		if err != nil {
			line := rowNumber
			var parseErr *csv.ParseError
			if errors.As(err, &parseErr) && parseErr.Line > 0 {
				line = parseErr.Line
			}
			rows = append(rows, csvArticleRow{RowNumber: line, Error: "invalid_csv_row"})
			continue
		}
		// Defensive: a BOM without a header row would land in the first data
		// cell. Strip it there too so values are not silently prefixed.
		if len(record) > 0 {
			record[0] = strings.TrimPrefix(record[0], "\ufeff")
		}

		fields := csvArticleFields{
			CommercialName:   colAny(record, "commercial_name", "titelgrupp"),
			CommonName:       colAny(record, "common_name", "title"),
			Description:      col(record, "description"),
			Instructions:     col(record, "instructions"),
			ManagerNotes:     col(record, "manager_notes"),
			Location:         col(record, "location"),
			Tags:             col(record, "tags"),
			RequiresApproval: "none",
		}

		if fields.Location == "" {
			fields.Location = "Övrigt"
		}

		// place: canonical column maps directly. If absent, compose the legacy
		// plats/rum/lage split (old Mälarscouterna exports).
		fields.Place = col(record, "place")
		if fields.Place == "" {
			var parts []string
			if plats := normalizePlats(col(record, "plats")); plats != "" {
				parts = append(parts, plats)
			}
			if rum := col(record, "rum"); rum != "" {
				parts = append(parts, rum)
			}
			if lage := col(record, "lage"); lage != "" {
				parts = append(parts, lage)
			}
			fields.Place = strings.Join(parts, ", ")
		}

		if v := col(record, "requires_approval"); v != "" {
			switch strings.ToLower(v) {
			case "high":
				fields.RequiresApproval = "high"
			case "low", "true", "yes", "1":
				fields.RequiresApproval = "low"
			case "none", "false", "no", "0":
				fields.RequiresApproval = "none"
			}
		}

		fields.Count = 1
		if c, err := strconv.Atoi(col(record, "count")); err == nil && c > 1 {
			fields.Count = c
		}

		// Individually tracked is inferred from count for old files. The
		// additive individually_tracked column (exported by this feature) wins
		// when present so a singleton quantity group can round-trip.
		fields.IndividuallyTracked = fields.Count <= 1
		if v := col(record, "individually_tracked"); v != "" {
			switch strings.ToLower(v) {
			case "true", "yes", "1":
				fields.IndividuallyTracked = true
			case "false", "no", "0":
				fields.IndividuallyTracked = false
			}
		}

		rows = append(rows, csvArticleRow{RowNumber: rowNumber, Fields: fields})
	}

	return rows, nil
}

// csvCategoryName maps the CSV tags value to the category name import uses.
func csvCategoryName(tags string) string {
	if name := normalizeCategory(tags); name != "" {
		return name
	}
	return "Övrigt"
}

// readCSVImport reads the multipart "file" field and parses it.
func readCSVImport(r *http.Request) ([]csvArticleRow, error) {
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, errors.New("file field required")
	}
	defer file.Close()

	rows, err := parseArticleCSV(file)
	if err != nil {
		return nil, errors.New("failed to read CSV header")
	}
	return rows, nil
}

// csvResolver resolves location and category names to IDs, optionally creating
// missing ones. Preview uses create=false so it never writes.
type csvResolver struct {
	q          *db.Queries
	groupID    string
	locations  map[string]pgtype.UUID
	categories map[string]pgtype.UUID // keyed by lower-cased name
}

func newCSVResolver(ctx context.Context, q *db.Queries, groupID string) (*csvResolver, error) {
	locations, err := q.ListLocations(ctx, groupID)
	if err != nil {
		return nil, err
	}
	categories, err := q.ListCategories(ctx, groupID)
	if err != nil {
		return nil, err
	}
	res := &csvResolver{
		q:          q,
		groupID:    groupID,
		locations:  make(map[string]pgtype.UUID, len(locations)),
		categories: make(map[string]pgtype.UUID, len(categories)),
	}
	for _, l := range locations {
		res.locations[l.Name] = l.ID
	}
	for _, c := range categories {
		// Case-insensitive so a CSV "MAT" resolves to the stored "Mat"
		// instead of creating a duplicate category.
		res.categories[strings.ToLower(c.Name)] = c.ID
	}
	return res, nil
}

// locationID returns the ID for name and whether it exists. When create is
// true a missing location is created.
func (res *csvResolver) locationID(ctx context.Context, name string, create bool) (pgtype.UUID, bool, error) {
	if id, ok := res.locations[name]; ok {
		return id, true, nil
	}
	if !create {
		return pgtype.UUID{}, false, nil
	}
	loc, err := res.q.CreateLocation(ctx, db.CreateLocationParams{
		GroupID: res.groupID, Name: name, SortOrder: int32(len(res.locations) + 1),
	})
	if err != nil {
		return pgtype.UUID{}, false, err
	}
	res.locations[name] = loc.ID
	return loc.ID, true, nil
}

func (res *csvResolver) categoryID(ctx context.Context, name string, create bool) (pgtype.UUID, bool, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if id, ok := res.categories[key]; ok {
		return id, true, nil
	}
	if !create {
		return pgtype.UUID{}, false, nil
	}
	cat, err := res.q.CreateCategory(ctx, db.CreateCategoryParams{
		GroupID: res.groupID, Name: name, SortOrder: int32(len(res.categories) + 1),
	})
	if err != nil {
		return pgtype.UUID{}, false, err
	}
	res.categories[strings.ToLower(cat.Name)] = cat.ID
	return cat.ID, true, nil
}

// createArticles creates Count copies of a row as quantity or individually
// tracked articles, using the already-resolved category and location.
func (res *csvResolver) createArticles(ctx context.Context, fields csvArticleFields, categoryID, locationID pgtype.UUID) (int, error) {
	count := fields.Count
	if count < 1 {
		count = 1
	}
	for range count {
		_, err := res.q.CreateArticle(ctx, db.CreateArticleParams{
			GroupID:             res.groupID,
			CommercialName:      fields.CommercialName,
			CommonName:          fields.CommonName,
			CategoryID:          categoryID,
			LocationID:          locationID,
			Status:              "ok",
			IndividuallyTracked: fields.IndividuallyTracked,
			ApprovalLevel:       fields.RequiresApproval,
			Description:         fields.Description,
			Instructions:        fields.Instructions,
			Place:               fields.Place,
			ManagerNotes:        fields.ManagerNotes,
		})
		if err != nil {
			return 0, err
		}
	}
	return count, nil
}

// Export writes the import-compatible CSV for every non-archived article.
func (h *ArticleHandler) Export(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	articles, err := h.Q.ListArticlesForExport(r.Context(), claims.GroupID)
	if err != nil {
		slog.Error("failed to list articles for export", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to export articles")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="articles-export.csv"`)
	// UTF-8 BOM so Excel opens Swedish characters correctly.
	w.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(w)
	writeRow := func(record []string) bool {
		if err := cw.Write(record); err != nil {
			slog.Error("failed to write CSV export row", "error", err)
			return false
		}
		return true
	}
	if !writeRow(csvExportHeader) {
		return
	}

	exportRecord := func(a db.ListArticlesForExportRow, commonName string, count int, individuallyTracked bool) []string {
		return []string{
			a.CommercialName,
			commonName,
			strconv.Itoa(count),
			a.Description,
			a.Instructions,
			a.ManagerNotes,
			a.LocationName,
			a.Place,
			a.CategoryName,
			a.ApprovalLevel,
			strconv.FormatBool(individuallyTracked),
		}
	}

	// Rows are ordered by location, commercial_name, common_name, created_at.
	// A (location, commercial_name) run may contain several distinct quantity
	// sets with different common_names (e.g. after a tracking conversion), so
	// collapse quantity-tracked articles per common_name rather than per run.
	for i := 0; i < len(articles); {
		j := i + 1
		for j < len(articles) &&
			articles[j].LocationName == articles[i].LocationName &&
			articles[j].CommercialName == articles[i].CommercialName {
			j++
		}

		var quantityReps []db.ListArticlesForExportRow
		var quantityCounts []int
		quantityIndex := map[string]int{}
		for _, a := range articles[i:j] {
			if a.IndividuallyTracked {
				if !writeRow(exportRecord(a, a.CommonName, 1, true)) {
					cw.Flush()
					return
				}
				continue
			}
			if idx, ok := quantityIndex[a.CommonName]; ok {
				quantityCounts[idx]++
				continue
			}
			quantityIndex[a.CommonName] = len(quantityReps)
			quantityReps = append(quantityReps, a)
			quantityCounts = append(quantityCounts, 1)
		}
		for k, rep := range quantityReps {
			if !writeRow(exportRecord(rep, rep.CommonName, quantityCounts[k], false)) {
				cw.Flush()
				return
			}
		}
		i = j
	}

	cw.Flush()
	if err := cw.Error(); err != nil {
		slog.Error("failed to flush CSV export", "error", err)
	}
}

// importPreviewDuplicate describes the article a preview row matched.
type importPreviewDuplicate struct {
	ArticleID     string   `json:"article_id"`
	CommonName    string   `json:"common_name"`
	Location      string   `json:"location"`
	ExistingCount int      `json:"existing_count"`
	ChangedFields []string `json:"changed_fields"`
}

type importPreviewRow struct {
	RowNumber int                     `json:"row_number"`
	Fields    csvArticleFields        `json:"fields"`
	Status    string                  `json:"status"`
	Count     int                     `json:"count"`
	Duplicate *importPreviewDuplicate `json:"duplicate,omitempty"`
	Error     string                  `json:"error,omitempty"`
}

// ImportPreview parses an upload and classifies each row without writing.
func (h *ArticleHandler) ImportPreview(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	ctx := r.Context()

	rows, err := readCSVImport(r)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	resolver, err := newCSVResolver(ctx, h.Q, claims.GroupID)
	if err != nil {
		slog.Error("failed to load locations/categories for preview", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to preview import")
		return
	}

	result := make([]importPreviewRow, 0, len(rows))
	for _, row := range rows {
		preview := importPreviewRow{
			RowNumber: row.RowNumber,
			Fields:    row.Fields,
			Count:     row.Fields.Count,
		}

		if row.Error != "" {
			preview.Status = "error"
			preview.Error = row.Error
			result = append(result, preview)
			continue
		}
		if row.Fields.CommonName == "" {
			preview.Status = "error"
			preview.Error = "common_name_missing"
			result = append(result, preview)
			continue
		}

		// The match key is common_name + location. A location that does not
		// exist yet cannot match (and is never created during preview).
		_, locationExists, err := resolver.locationID(ctx, row.Fields.Location, false)
		if err != nil {
			slog.Error("failed to resolve location for preview", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to preview import")
			return
		}
		if !locationExists {
			preview.Status = "new"
			result = append(result, preview)
			continue
		}

		match, err := h.Q.FindArticleImportMatch(ctx, db.FindArticleImportMatchParams{
			GroupID:      claims.GroupID,
			CommonName:   row.Fields.CommonName,
			LocationName: row.Fields.Location,
		})
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				slog.Error("failed to look up import duplicate", "error", err)
				WriteError(w, http.StatusInternalServerError, "failed to preview import")
				return
			}
			preview.Status = "new"
			result = append(result, preview)
			continue
		}

		existingCount, err := h.Q.CountMatchedArticles(ctx, db.CountMatchedArticlesParams{
			GroupID:      claims.GroupID,
			CommonName:   row.Fields.CommonName,
			LocationName: row.Fields.Location,
		})
		if err != nil {
			slog.Error("failed to count matched articles for preview", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to preview import")
			return
		}

		preview.Status = "duplicate"
		preview.Duplicate = &importPreviewDuplicate{
			ArticleID:     formatUUID(match.ID),
			CommonName:    match.CommonName,
			Location:      match.LocationName,
			ExistingCount: int(existingCount),
			ChangedFields: changedImportFields(row.Fields, match),
		}
		result = append(result, preview)
	}

	WriteJSON(w, http.StatusOK, map[string]any{"rows": result})
}

// changedImportFields lists the importable fields that differ from the matched
// representative article, in a stable order.
func changedImportFields(f csvArticleFields, match db.FindArticleImportMatchRow) []string {
	changed := []string{}
	if f.CommercialName != match.CommercialName {
		changed = append(changed, "commercial_name")
	}
	if f.Description != match.Description {
		changed = append(changed, "description")
	}
	if f.Instructions != match.Instructions {
		changed = append(changed, "instructions")
	}
	if f.ManagerNotes != match.ManagerNotes {
		changed = append(changed, "manager_notes")
	}
	if f.Place != match.Place {
		changed = append(changed, "place")
	}
	// Categories resolve case-insensitively, so "MAT" against a stored "Mat"
	// is not a change.
	if !strings.EqualFold(csvCategoryName(f.Tags), match.CategoryName) {
		changed = append(changed, "category")
	}
	if f.RequiresApproval != match.ApprovalLevel {
		changed = append(changed, "requires_approval")
	}
	// Tracking mode cannot be applied by update (see the confirm path), but the
	// preview still reports it so the user is not silently ignored.
	if f.IndividuallyTracked != match.IndividuallyTracked {
		changed = append(changed, "individually_tracked")
	}
	return changed
}

// importConfirmRequest is the client's decisions plus the parsed rows it was
// shown by preview.
type importConfirmRequest struct {
	Rows []importConfirmRow `json:"rows"`
}

type importConfirmRow struct {
	RowNumber          int              `json:"row_number"`
	Action             string           `json:"action"`
	Fields             csvArticleFields `json:"fields"`
	DuplicateArticleID *string          `json:"duplicate_article_id"`
}

// ImportConfirm applies the reviewed rows in one transaction.
func (h *ArticleHandler) ImportConfirm(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	ctx := r.Context()

	var req importConfirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		slog.Error("failed to begin import transaction", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to import")
		return
	}
	defer tx.Rollback(ctx)
	q := h.Q.WithTx(tx)

	resolver, err := newCSVResolver(ctx, q, claims.GroupID)
	if err != nil {
		slog.Error("failed to load locations/categories for import", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to import")
		return
	}

	var created, updated, skipped, unitsAdded int
	// Package lines follow renames made by update rows once all rows are applied.
	var lineMoves packageLineMoves
	// failRow aborts the whole transaction with a row-level error key.
	failRow := func(rowNumber int, key string) {
		WriteJSON(w, http.StatusBadRequest, map[string]any{
			"error":      key,
			"row_number": rowNumber,
		})
	}

	for _, row := range req.Rows {
		// Only applied rows are validated and normalized. A skip row may carry
		// arbitrary values from the file and must not abort the whole import.
		switch row.Action {
		case "skip":
			skipped++
			continue
		case "create", "update":
		default:
			failRow(row.RowNumber, "invalid_action")
			return
		}

		fields := row.Fields
		if fields.RequiresApproval == "" {
			fields.RequiresApproval = "none"
		}
		if fields.RequiresApproval != "none" && fields.RequiresApproval != "low" && fields.RequiresApproval != "high" {
			failRow(row.RowNumber, "invalid_requires_approval")
			return
		}
		if fields.Count < 1 {
			fields.Count = 1
		}
		if fields.Location == "" {
			fields.Location = "Övrigt"
		}
		fields.CommonName = strings.TrimSpace(fields.CommonName)
		fields.Location = strings.TrimSpace(fields.Location)

		if row.Action == "create" {
			if fields.CommonName == "" {
				failRow(row.RowNumber, "common_name_missing")
				return
			}
			locID, _, err := resolver.locationID(ctx, fields.Location, true)
			if err != nil {
				slog.Error("failed to resolve location for import", "error", err)
				WriteError(w, http.StatusInternalServerError, "failed to import")
				return
			}
			catID, _, err := resolver.categoryID(ctx, csvCategoryName(fields.Tags), true)
			if err != nil {
				slog.Error("failed to resolve category for import", "error", err)
				WriteError(w, http.StatusInternalServerError, "failed to import")
				return
			}
			n, err := resolver.createArticles(ctx, fields, catID, locID)
			if err != nil {
				slog.Error("failed to create imported article", "error", err)
				WriteError(w, http.StatusInternalServerError, "failed to import")
				return
			}
			created += n
			continue
		}

		// update
		if row.DuplicateArticleID == nil || *row.DuplicateArticleID == "" {
			failRow(row.RowNumber, "duplicate_article_id_required")
			return
		}
		articleID, err := parseUUID(*row.DuplicateArticleID)
		if err != nil {
			failRow(row.RowNumber, "invalid_duplicate_article_id")
			return
		}
		article, err := q.GetArticle(ctx, db.GetArticleParams{ID: articleID, GroupID: claims.GroupID})
		if err != nil {
			failRow(row.RowNumber, "duplicate_not_found")
			return
		}
		location, err := q.GetLocation(ctx, db.GetLocationParams{ID: article.LocationID, GroupID: claims.GroupID})
		if err != nil {
			failRow(row.RowNumber, "duplicate_not_found")
			return
		}
		// Re-validate the duplicate key at confirm time: the article must
		// still match common_name + location or the preview is stale.
		if article.CommonName != fields.CommonName || location.Name != fields.Location {
			failRow(row.RowNumber, "duplicate_mismatch")
			return
		}
		// Tracking mode is not an importable field: converting between
		// quantity and individual tracking is a separate UI operation.
		if fields.IndividuallyTracked != article.IndividuallyTracked {
			failRow(row.RowNumber, "individually_tracked_mismatch")
			return
		}

		catID, _, err := resolver.categoryID(ctx, csvCategoryName(fields.Tags), true)
		if err != nil {
			slog.Error("failed to resolve category for import", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to import")
			return
		}

		quantityTracked := fields.Count > 1 || !fields.IndividuallyTracked
		existingCount, err := q.CountMatchedArticles(ctx, db.CountMatchedArticlesParams{
			GroupID:      claims.GroupID,
			CommonName:   fields.CommonName,
			LocationName: fields.Location,
		})
		if err != nil {
			slog.Error("failed to count matched articles for import", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to import")
			return
		}

		newScope := linkScopeKey(fields.CommercialName, article.CommonName)
		if !quantityTracked {
			lineMoves.add(linkScopeKey(article.CommercialName, article.CommonName), article.LocationID, newScope, article.LocationID)
		}
		if quantityTracked {
			oldScopes, err := q.ListGroupProductTypeKeys(ctx, db.ListGroupProductTypeKeysParams{
				GroupID: claims.GroupID, CommonName: fields.CommonName, LocationID: article.LocationID,
			})
			if err != nil {
				slog.Error("failed to read imported article group", "error", err)
				WriteError(w, http.StatusInternalServerError, "failed to import")
				return
			}
			for _, oldScope := range oldScopes {
				lineMoves.add(oldScope, article.LocationID, newScope, article.LocationID)
			}
			if _, err := q.UpdateArticleGroupImportFields(ctx, db.UpdateArticleGroupImportFieldsParams{
				CommercialName: fields.CommercialName,
				Description:    fields.Description,
				Instructions:   fields.Instructions,
				ManagerNotes:   fields.ManagerNotes,
				Place:          fields.Place,
				CategoryID:     catID,
				ApprovalLevel:  fields.RequiresApproval,
				GroupID:        claims.GroupID,
				CommonName:     fields.CommonName,
				LocationID:     article.LocationID,
			}); err != nil {
				slog.Error("failed to update imported article group", "error", err)
				WriteError(w, http.StatusInternalServerError, "failed to import")
				return
			}
		} else if _, err := q.UpdateArticleImportFields(ctx, db.UpdateArticleImportFieldsParams{
			CommercialName: fields.CommercialName,
			Description:    fields.Description,
			Instructions:   fields.Instructions,
			ManagerNotes:   fields.ManagerNotes,
			Place:          fields.Place,
			CategoryID:     catID,
			ApprovalLevel:  fields.RequiresApproval,
			ID:             article.ID,
			GroupID:        claims.GroupID,
		}); err != nil {
			slog.Error("failed to update imported article", "error", err)
			WriteError(w, http.StatusInternalServerError, "failed to import")
			return
		}

		// Never reduce the count. A file with more units than the group
		// currently has adds the difference as new quantity-tracked units.
		if quantityTracked && int(existingCount) < fields.Count {
			diff := fields.Count - int(existingCount)
			toCreate := fields
			toCreate.Count = diff
			toCreate.IndividuallyTracked = false
			n, err := resolver.createArticles(ctx, toCreate, catID, article.LocationID)
			if err != nil {
				slog.Error("failed to add imported article units", "error", err)
				WriteError(w, http.StatusInternalServerError, "failed to import")
				return
			}
			created += n
			unitsAdded += n
		}
		updated++
	}

	if err := lineMoves.apply(ctx, q, claims.GroupID); err != nil {
		slog.Error("failed to move package lines for import", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to import")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		slog.Error("failed to commit import", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to import")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"created":     created,
		"updated":     updated,
		"skipped":     skipped,
		"units_added": unitsAdded,
	})
}

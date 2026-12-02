package tests

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// CSV round-trip tests: import-compatible export, preview, and confirm.

type csvTestPreviewDuplicate struct {
	ArticleID     string   `json:"article_id"`
	CommonName    string   `json:"common_name"`
	Location      string   `json:"location"`
	ExistingCount int      `json:"existing_count"`
	ChangedFields []string `json:"changed_fields"`
}

type csvTestPreviewFields struct {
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

type csvTestPreviewRow struct {
	RowNumber int                      `json:"row_number"`
	Fields    csvTestPreviewFields     `json:"fields"`
	Status    string                   `json:"status"`
	Count     int                      `json:"count"`
	Duplicate *csvTestPreviewDuplicate `json:"duplicate"`
	Error     string                   `json:"error"`
}

type csvTestPreviewResponse struct {
	Rows []csvTestPreviewRow `json:"rows"`
}

func csvTestEnv(t *testing.T) *testutil.TestEnv {
	t.Helper()
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
	})
	return env
}

func csvTestCreateCategory(t *testing.T, env *testutil.TestEnv, name string) string {
	t.Helper()
	var id string
	err := env.Pool.QueryRow(context.Background(),
		`INSERT INTO categories (group_id, name, sort_order) VALUES ('766', $1, 50) RETURNING id`, name).Scan(&id)
	if err != nil {
		t.Fatalf("failed to seed category: %v", err)
	}
	return id
}

func csvTestLocationID(t *testing.T, client *testutil.TestClient, name string) string {
	t.Helper()
	resp, err := client.Get("/api/v1/locations")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var locations []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&locations); err != nil {
		t.Fatal(err)
	}
	for _, l := range locations {
		if l["name"] == name {
			return l["id"].(string)
		}
	}
	t.Fatalf("location %q not found", name)
	return ""
}

func csvTestCreateArticle(t *testing.T, client *testutil.TestClient, body map[string]any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := client.Post("/api/v1/articles", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 201 creating article, got %d: %s", resp.StatusCode, respBody)
	}
	var article map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&article); err != nil {
		t.Fatal(err)
	}
	return article
}

func csvTestCountArticles(t *testing.T, client *testutil.TestClient) int {
	t.Helper()
	resp, err := client.Get("/api/v1/articles")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var articles []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&articles); err != nil {
		t.Fatal(err)
	}
	return len(articles)
}

func csvTestFindArticles(t *testing.T, client *testutil.TestClient, search string) []map[string]any {
	t.Helper()
	resp, err := client.Get("/api/v1/articles?search=" + search)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var articles []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&articles); err != nil {
		t.Fatal(err)
	}
	return articles
}

func csvTestUpload(t *testing.T, env *testutil.TestEnv, path, content, persona string) (*http.Response, []byte) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, _ := writer.CreateFormFile("file", "inventory.csv")
	part.Write([]byte(content))
	writer.Close()

	req, _ := http.NewRequest("POST", env.Server.URL+path, &buf)
	req.Header.Set("X-Dev-Role-Override", persona)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, body
}

func csvTestPreview(t *testing.T, env *testutil.TestEnv, content string) csvTestPreviewResponse {
	t.Helper()
	resp, body := csvTestUpload(t, env, "/api/v1/articles/import/preview", content, "manager-equipment")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 preview, got %d: %s", resp.StatusCode, body)
	}
	var parsed csvTestPreviewResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("failed to decode preview response: %v: %s", err, body)
	}
	return parsed
}

func csvTestConfirm(t *testing.T, client *testutil.TestClient, body map[string]any) (*http.Response, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := client.Post("/api/v1/articles/import/confirm", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var result map[string]any
	data, _ := io.ReadAll(resp.Body)
	if len(data) > 0 {
		json.Unmarshal(data, &result)
	}
	return resp, result
}

func csvTestExportBytes(t *testing.T, client *testutil.TestClient) []byte {
	t.Helper()
	resp, err := client.Get("/api/v1/articles/export.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200 export, got %d: %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Errorf("expected text/csv content type, got %q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Errorf("expected attachment disposition, got %q", cd)
	}
	return csvTestReadAll(t, resp.Body)
}

func csvTestReadAll(t *testing.T, r io.Reader) []byte {
	t.Helper()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func csvTestExportRows(t *testing.T, client *testutil.TestClient) ([]string, [][]string) {
	t.Helper()
	raw := csvTestExportBytes(t, client)
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	records, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("failed to parse export CSV: %v", err)
	}
	if len(records) == 0 {
		t.Fatal("export returned no rows")
	}
	return records[0], records[1:]
}

func csvTestCountCategoriesByName(t *testing.T, env *testutil.TestEnv, name string) int {
	t.Helper()
	var count int
	if err := env.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM categories WHERE group_id = '766' AND lower(name) = lower($1)`, name).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func csvTestRecordByCommonName(t *testing.T, header []string, rows [][]string, commonName string) []string {
	t.Helper()
	idx := -1
	for i, h := range header {
		if h == "common_name" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("export has no common_name column")
	}
	var matches [][]string
	for _, row := range rows {
		if row[idx] == commonName {
			matches = append(matches, row)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("expected exactly 1 export row for %q, got %d", commonName, len(matches))
	}
	return matches[0]
}

func csvTestColumn(t *testing.T, header, row []string, name string) string {
	t.Helper()
	for i, h := range header {
		if h == name {
			return row[i]
		}
	}
	t.Fatalf("export has no %q column", name)
	return ""
}

func TestArticleCSVExport(t *testing.T) {
	env := csvTestEnv(t)
	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	catID := csvTestCreateCategory(t, env, "Sova")
	locID := csvTestLocationID(t, manager, "Hajkförrådet")

	// Individually tracked article with every importable field set.
	csvTestCreateArticle(t, manager, map[string]any{
		"commercial_name":      "Sibley",
		"common_name":          "Sibley 1",
		"category_id":          catID,
		"location_id":          locID,
		"individually_tracked": true,
		"approval_level":       "low",
		"description":          "Stort tält",
		"instructions":         "Torka före packning",
		"manager_notes":        "Impregnerad 2024",
		"place":                "Stora rummet",
	})

	// Quantity-tracked group with three units.
	for range 3 {
		csvTestCreateArticle(t, manager, map[string]any{
			"commercial_name":      "Brandfilt",
			"common_name":          "Brandfilt",
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": false,
			"description":          "Glasfiberfilt",
		})
	}

	// Two quantity sets sharing commercial_name + location but with different
	// common_names (possible after a tracking conversion or manual edits).
	for range 2 {
		csvTestCreateArticle(t, manager, map[string]any{
			"commercial_name":      "Tält",
			"common_name":          "Tält",
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": false,
			"description":          "Två tält",
		})
	}
	for range 3 {
		csvTestCreateArticle(t, manager, map[string]any{
			"commercial_name":      "Tält",
			"common_name":          "Tält 2",
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": false,
			"description":          "Tre tält",
		})
	}

	// Singleton quantity group.
	csvTestCreateArticle(t, manager, map[string]any{
		"commercial_name":      "Ensam",
		"common_name":          "Ensam",
		"category_id":          catID,
		"location_id":          locID,
		"individually_tracked": false,
		"description":          "En enstaka kvantitetsartikel",
	})

	// Archived articles must not be exported.
	archived := csvTestCreateArticle(t, manager, map[string]any{
		"common_name": "Arkiverad", "category_id": catID, "location_id": locID,
	})
	archiveBody, _ := json.Marshal(map[string]any{"status": "archived"})
	if resp, err := manager.Put("/api/v1/articles/"+archived["id"].(string)+"/status", bytes.NewReader(archiveBody)); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("failed to archive article: %v", err)
	}

	t.Run("leader cannot export", func(t *testing.T) {
		resp, err := leader.Get("/api/v1/articles/export.csv")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", resp.StatusCode)
		}
	})

	header, rows := csvTestExportRows(t, manager)

	expectedHeader := []string{
		"commercial_name", "common_name", "count", "description", "instructions",
		"manager_notes", "location", "place", "tags", "requires_approval", "individually_tracked",
	}
	if len(header) != len(expectedHeader) {
		t.Fatalf("expected %d columns, got %d: %v", len(expectedHeader), len(header), header)
	}
	for i, h := range expectedHeader {
		if header[i] != h {
			t.Errorf("column %d: expected %q, got %q", i, h, header[i])
		}
	}

	t.Run("individual article fields round-trip", func(t *testing.T) {
		row := csvTestRecordByCommonName(t, header, rows, "Sibley 1")
		checks := map[string]string{
			"commercial_name":      "Sibley",
			"count":                "1",
			"description":          "Stort tält",
			"instructions":         "Torka före packning",
			"manager_notes":        "Impregnerad 2024",
			"location":             "Hajkförrådet",
			"place":                "Stora rummet",
			"tags":                 "Sova",
			"requires_approval":    "low",
			"individually_tracked": "true",
		}
		for col, want := range checks {
			if got := csvTestColumn(t, header, row, col); got != want {
				t.Errorf("%s: expected %q, got %q", col, want, got)
			}
		}
	})

	t.Run("quantity group collapses to one row", func(t *testing.T) {
		row := csvTestRecordByCommonName(t, header, rows, "Brandfilt")
		if got := csvTestColumn(t, header, row, "count"); got != "3" {
			t.Errorf("expected count 3, got %q", got)
		}
		if got := csvTestColumn(t, header, row, "individually_tracked"); got != "false" {
			t.Errorf("expected individually_tracked false, got %q", got)
		}
	})

	t.Run("quantity sets sharing product and location stay separate", func(t *testing.T) {
		talt := csvTestRecordByCommonName(t, header, rows, "Tält")
		if got := csvTestColumn(t, header, talt, "count"); got != "2" {
			t.Errorf("Tält: expected count 2, got %q", got)
		}
		if got := csvTestColumn(t, header, talt, "individually_tracked"); got != "false" {
			t.Errorf("Tält: expected individually_tracked false, got %q", got)
		}

		talt2 := csvTestRecordByCommonName(t, header, rows, "Tält 2")
		if got := csvTestColumn(t, header, talt2, "count"); got != "3" {
			t.Errorf("Tält 2: expected count 3, got %q", got)
		}
		if got := csvTestColumn(t, header, talt2, "individually_tracked"); got != "false" {
			t.Errorf("Tält 2: expected individually_tracked false, got %q", got)
		}
	})

	t.Run("individually tracked rows unaffected by quantity grouping", func(t *testing.T) {
		row := csvTestRecordByCommonName(t, header, rows, "Sibley 1")
		if got := csvTestColumn(t, header, row, "count"); got != "1" {
			t.Errorf("expected individual count 1, got %q", got)
		}
		if got := csvTestColumn(t, header, row, "individually_tracked"); got != "true" {
			t.Errorf("expected individually_tracked true, got %q", got)
		}
	})

	t.Run("singleton quantity group keeps count 1 and false", func(t *testing.T) {
		row := csvTestRecordByCommonName(t, header, rows, "Ensam")
		if got := csvTestColumn(t, header, row, "count"); got != "1" {
			t.Errorf("expected count 1, got %q", got)
		}
		if got := csvTestColumn(t, header, row, "individually_tracked"); got != "false" {
			t.Errorf("expected individually_tracked false, got %q", got)
		}
	})

	t.Run("archived article excluded", func(t *testing.T) {
		for _, row := range rows {
			if csvTestColumn(t, header, row, "common_name") == "Arkiverad" {
				t.Fatal("archived article appeared in export")
			}
		}
	})

	t.Run("singleton quantity row re-imports as quantity-tracked", func(t *testing.T) {
		row := csvTestRecordByCommonName(t, header, rows, "Ensam")
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		w.Write(header)
		w.Write(row)
		w.Flush()

		result := doImport(t, env, manager, buf.String())
		if imported := int(result["imported"].(float64)); imported != 1 {
			t.Fatalf("expected 1 imported, got %d: %v", imported, result)
		}
		matches := csvTestFindArticles(t, manager, "Ensam")
		if len(matches) != 2 {
			t.Fatalf("expected 2 Ensam articles, got %d", len(matches))
		}
		for _, a := range matches {
			if a["individually_tracked"] != false {
				t.Errorf("expected re-imported article to stay quantity-tracked, got %v", a["individually_tracked"])
			}
		}
	})
}

func TestArticleCSVImportPreview(t *testing.T) {
	env := csvTestEnv(t)
	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	catID := csvTestCreateCategory(t, env, "Mat")
	locID := csvTestLocationID(t, manager, "Hajkförrådet")

	csvTestCreateArticle(t, manager, map[string]any{
		"commercial_name": "Stormkök",
		"common_name":     "Stormkök 1",
		"category_id":     catID,
		"location_id":     locID,
		"description":     "old description",
		"place":           "Hylla 1",
		"approval_level":  "none",
	})

	before := csvTestCountArticles(t, manager)

	csvContent := "commercial_name,common_name,count,description,instructions,manager_notes,location,place,tags,requires_approval\n" +
		"Nytt,Nytt 1,1,new,,,Nytt Förråd,,Mat,none\n" +
		"Stormkök,Stormkök 1,1,new description,,,Hajkförrådet,Hylla 1,Mat,none\n" +
		"Missing,,1,x,,,Hajkförrådet,,Mat,none\n"

	preview := csvTestPreview(t, env, csvContent)
	if len(preview.Rows) != 3 {
		t.Fatalf("expected 3 preview rows, got %d", len(preview.Rows))
	}

	if after := csvTestCountArticles(t, manager); after != before {
		t.Errorf("preview wrote articles: before %d, after %d", before, after)
	}

	// A location that does not exist yet must not be created by preview.
	resp, err := manager.Get("/api/v1/locations")
	if err != nil {
		t.Fatal(err)
	}
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()
	for _, l := range locations {
		if l["name"] == "Nytt Förråd" {
			t.Error("preview created location 'Nytt Förråd'")
		}
	}

	if preview.Rows[0].Status != "new" {
		t.Errorf("row 2: expected status new, got %q", preview.Rows[0].Status)
	}
	if preview.Rows[0].Fields.Location != "Nytt Förråd" {
		t.Errorf("row 2: expected location in fields, got %q", preview.Rows[0].Fields.Location)
	}

	dup := preview.Rows[1]
	if dup.Status != "duplicate" {
		t.Fatalf("row 3: expected duplicate, got %q", dup.Status)
	}
	if dup.Duplicate == nil {
		t.Fatal("row 3: expected duplicate details")
	}
	if dup.Duplicate.ExistingCount != 1 {
		t.Errorf("row 3: expected existing_count 1, got %d", dup.Duplicate.ExistingCount)
	}
	foundDesc := false
	for _, f := range dup.Duplicate.ChangedFields {
		if f == "description" {
			foundDesc = true
		}
	}
	if !foundDesc {
		t.Errorf("row 3: expected description in changed_fields, got %v", dup.Duplicate.ChangedFields)
	}

	if preview.Rows[2].Status != "error" || preview.Rows[2].Error != "common_name_missing" {
		t.Errorf("row 4: expected common_name_missing error, got status %q error %q", preview.Rows[2].Status, preview.Rows[2].Error)
	}

	t.Run("leader cannot preview", func(t *testing.T) {
		resp, _ := csvTestUpload(t, env, "/api/v1/articles/import/preview", csvContent, "leader-yggdrasil")
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", resp.StatusCode)
		}
	})
	_ = leader
}

func TestArticleCSVImportConfirm(t *testing.T) {
	env := csvTestEnv(t)
	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	catID := csvTestCreateCategory(t, env, "Mat")
	locID := csvTestLocationID(t, manager, "Hajkförrådet")
	catName := "Mat"

	// Quantity group with two units.
	var quantityIDs []string
	for range 2 {
		a := csvTestCreateArticle(t, manager, map[string]any{
			"commercial_name":      "Tält",
			"common_name":          "Tält 4",
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": false,
			"description":          "old",
			"approval_level":       "none",
		})
		quantityIDs = append(quantityIDs, a["id"].(string))
	}

	t.Run("create update skip and add units", func(t *testing.T) {
		body := map[string]any{"rows": []map[string]any{
			{
				"row_number": 2,
				"action":     "create",
				"fields": map[string]any{
					"commercial_name":      "Nytt",
					"common_name":          "Nytt 1",
					"count":                2,
					"description":          "created",
					"instructions":         "",
					"manager_notes":        "",
					"location":             "Hajkförrådet",
					"place":                "",
					"tags":                 catName,
					"requires_approval":    "none",
					"individually_tracked": false,
				},
				"duplicate_article_id": nil,
			},
			{
				"row_number": 3,
				"action":     "skip",
				"fields": map[string]any{
					"commercial_name":      "Tält",
					"common_name":          "Tält 4",
					"count":                2,
					"location":             "Hajkförrådet",
					"requires_approval":    "none",
					"individually_tracked": false,
				},
				"duplicate_article_id": quantityIDs[0],
			},
			{
				"row_number": 4,
				"action":     "update",
				"fields": map[string]any{
					"commercial_name":      "Tält",
					"common_name":          "Tält 4",
					"count":                4,
					"description":          "new",
					"instructions":         "",
					"manager_notes":        "",
					"location":             "Hajkförrådet",
					"place":                "",
					"tags":                 catName,
					"requires_approval":    "none",
					"individually_tracked": false,
				},
				"duplicate_article_id": quantityIDs[0],
			},
		}}

		resp, result := csvTestConfirm(t, manager, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d: %v", resp.StatusCode, result)
		}
		if got := int(result["created"].(float64)); got != 4 {
			t.Errorf("expected created 4 (2 new + 2 added units), got %d", got)
		}
		if got := int(result["updated"].(float64)); got != 1 {
			t.Errorf("expected updated 1, got %d", got)
		}
		if got := int(result["skipped"].(float64)); got != 1 {
			t.Errorf("expected skipped 1, got %d", got)
		}
		if got := int(result["units_added"].(float64)); got != 2 {
			t.Errorf("expected units_added 2, got %d", got)
		}

		created := csvTestFindArticles(t, manager, "Nytt%201")
		if len(created) != 2 {
			t.Errorf("expected 2 created units, got %d", len(created))
		}

		talt := csvTestFindArticles(t, manager, "T%C3%A4lt%204")
		if len(talt) != 4 {
			t.Fatalf("expected 4 Tält 4 units after add, got %d", len(talt))
		}
		for _, a := range talt {
			if a["description"] != "new" {
				t.Errorf("expected description 'new' on all units, got %v", a["description"])
			}
			if a["individually_tracked"] != false {
				t.Errorf("expected quantity-tracked units, got individually_tracked %v", a["individually_tracked"])
			}
		}
	})

	t.Run("update writes fields but never status or count", func(t *testing.T) {
		individual := csvTestCreateArticle(t, manager, map[string]any{
			"commercial_name":      "Sibley",
			"common_name":          "Sibley 1",
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": true,
			"description":          "old",
			"approval_level":       "none",
		})
		articleID := individual["id"].(string)

		statusBody, _ := json.Marshal(map[string]any{
			"status":                  "under_repair",
			"expected_available_date": "2026-07-01",
		})
		resp, err := manager.Put("/api/v1/articles/"+articleID+"/status", bytes.NewReader(statusBody))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("failed to set status: %v", err)
		}

		body := map[string]any{"rows": []map[string]any{{
			"row_number": 2,
			"action":     "update",
			"fields": map[string]any{
				"commercial_name":      "Sibley",
				"common_name":          "Sibley 1",
				"count":                1,
				"description":          "updated description",
				"instructions":         "",
				"manager_notes":        "",
				"location":             "Hajkförrådet",
				"place":                "",
				"tags":                 catName,
				"requires_approval":    "none",
				"individually_tracked": true,
			},
			"duplicate_article_id": articleID,
		}}}
		resp, result := csvTestConfirm(t, manager, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d: %v", resp.StatusCode, result)
		}

		matches := csvTestFindArticles(t, manager, "Sibley%201")
		if len(matches) != 1 {
			t.Fatalf("expected 1 Sibley 1, got %d", len(matches))
		}
		a := matches[0]
		if a["description"] != "updated description" {
			t.Errorf("expected description updated, got %v", a["description"])
		}
		if a["status"] != "under_repair" {
			t.Errorf("update must not change status, got %v", a["status"])
		}
		if a["expected_available_date"] == nil {
			t.Error("update must not clear expected_available_date")
		}
	})

	t.Run("rollback on a bad row", func(t *testing.T) {
		before := csvTestCountArticles(t, manager)
		body := map[string]any{"rows": []map[string]any{
			{
				"row_number": 2,
				"action":     "create",
				"fields": map[string]any{
					"commercial_name":      "Rollback",
					"common_name":          "RollbackItem",
					"count":                1,
					"location":             "Hajkförrådet",
					"tags":                 catName,
					"requires_approval":    "none",
					"individually_tracked": true,
				},
			},
			{
				"row_number":           3,
				"action":               "update",
				"fields":               map[string]any{"common_name": "RollbackItem", "count": 1, "location": "Hajkförrådet", "requires_approval": "none"},
				"duplicate_article_id": "00000000-0000-0000-0000-000000000000",
			},
		}}
		resp, result := csvTestConfirm(t, manager, body)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %v", resp.StatusCode, result)
		}
		if got := csvTestCountArticles(t, manager); got != before {
			t.Errorf("expected rollback (count %d), got %d", before, got)
		}
	})

	t.Run("duplicate re-check at confirm", func(t *testing.T) {
		original := csvTestCreateArticle(t, manager, map[string]any{
			"commercial_name":      "Vindskydd",
			"common_name":          "Vindskydd 1",
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": true,
			"description":          "original",
		})
		originalID := original["id"].(string)

		// Another article appears between preview and confirm with the same
		// duplicate key. Only the previewed article must be updated.
		interloper := csvTestCreateArticle(t, manager, map[string]any{
			"commercial_name":      "Vindskydd",
			"common_name":          "Vindskydd 1",
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": true,
			"description":          "interloper",
		})

		body := map[string]any{"rows": []map[string]any{{
			"row_number": 2,
			"action":     "update",
			"fields": map[string]any{
				"commercial_name":      "Vindskydd",
				"common_name":          "Vindskydd 1",
				"count":                1,
				"description":          "changed",
				"location":             "Hajkförrådet",
				"tags":                 catName,
				"requires_approval":    "none",
				"individually_tracked": true,
			},
			"duplicate_article_id": originalID,
		}}}
		resp, result := csvTestConfirm(t, manager, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d: %v", resp.StatusCode, result)
		}

		matches := csvTestFindArticles(t, manager, "Vindskydd%201")
		if len(matches) != 2 {
			t.Fatalf("expected 2 Vindskydd 1 articles, got %d", len(matches))
		}
		for _, a := range matches {
			switch a["id"] {
			case originalID:
				if a["description"] != "changed" {
					t.Errorf("expected original updated, got %v", a["description"])
				}
			case interloper["id"]:
				if a["description"] != "interloper" {
					t.Errorf("interloper must not be overwritten, got %v", a["description"])
				}
			}
		}

		// A stale/mismatched duplicate id is rejected.
		body["rows"] = []map[string]any{{
			"row_number":           2,
			"action":               "update",
			"fields":               map[string]any{"common_name": "Vindskydd 1", "count": 1, "location": "Östergården", "requires_approval": "none"},
			"duplicate_article_id": originalID,
		}}
		resp, result = csvTestConfirm(t, manager, body)
		if resp.StatusCode != http.StatusBadRequest || result["error"] != "duplicate_mismatch" {
			t.Fatalf("expected duplicate_mismatch 400, got %d: %v", resp.StatusCode, result)
		}
	})

	t.Run("group scoped", func(t *testing.T) {
		// An article in another group must not be updatable.
		var otherCat, otherLoc, otherArticle string
		ctx := context.Background()
		if err := env.Pool.QueryRow(ctx, `SELECT id FROM categories WHERE group_id = '999' LIMIT 1`).Scan(&otherCat); err != nil {
			t.Fatal(err)
		}
		if err := env.Pool.QueryRow(ctx, `SELECT id FROM locations WHERE group_id = '999' LIMIT 1`).Scan(&otherLoc); err != nil {
			t.Fatal(err)
		}
		if err := env.Pool.QueryRow(ctx,
			`INSERT INTO articles (group_id, commercial_name, common_name, category_id, location_id, status, individually_tracked, approval_level)
			 VALUES ('999', 'Annan', 'Annan 1', $1, $2, 'ok', true, 'none') RETURNING id`,
			otherCat, otherLoc).Scan(&otherArticle); err != nil {
			t.Fatal(err)
		}

		body := map[string]any{"rows": []map[string]any{{
			"row_number":           2,
			"action":               "update",
			"fields":               map[string]any{"common_name": "Annan 1", "count": 1, "location": "Förrådet", "requires_approval": "none"},
			"duplicate_article_id": otherArticle,
		}}}
		resp, result := csvTestConfirm(t, manager, body)
		if resp.StatusCode != http.StatusBadRequest || result["error"] != "duplicate_not_found" {
			t.Fatalf("expected duplicate_not_found 400 for other group's article, got %d: %v", resp.StatusCode, result)
		}
	})

	t.Run("leader cannot confirm", func(t *testing.T) {
		resp, _ := csvTestConfirm(t, leader, map[string]any{"rows": []map[string]any{}})
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", resp.StatusCode)
		}
	})
}

// TestArticleCSVExportBOMReimport feeds the exact export bytes (including the
// UTF-8 BOM) back into preview. Without BOM stripping the first header cell
// becomes "\ufeffcommercial_name", silently dropping commercial_name and
// turning rows into common_name_missing errors.
func TestArticleCSVExportBOMReimport(t *testing.T) {
	env := csvTestEnv(t)
	manager := env.ClientAs("manager-equipment")

	catID := csvTestCreateCategory(t, env, "Sova")
	locID := csvTestLocationID(t, manager, "Hajkförrådet")
	csvTestCreateArticle(t, manager, map[string]any{
		"commercial_name":      "Sibley",
		"common_name":          "Sibley 1",
		"category_id":          catID,
		"location_id":          locID,
		"individually_tracked": true,
		"description":          "Stort tält",
	})

	raw := csvTestExportBytes(t, manager)
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("export must start with a UTF-8 BOM")
	}

	preview := csvTestPreview(t, env, string(raw))
	if len(preview.Rows) != 1 {
		t.Fatalf("expected 1 preview row from the export, got %d", len(preview.Rows))
	}
	row := preview.Rows[0]
	if row.Status == "error" {
		t.Fatalf("exported row failed to re-import: %q", row.Error)
	}
	if row.Fields.CommercialName != "Sibley" {
		t.Errorf("BOM broke commercial_name: expected %q, got %q", "Sibley", row.Fields.CommercialName)
	}
	if row.Fields.CommonName != "Sibley 1" {
		t.Errorf("expected common_name %q, got %q", "Sibley 1", row.Fields.CommonName)
	}
	if row.Status != "duplicate" {
		t.Errorf("expected duplicate status for a re-imported export, got %q", row.Status)
	}

	// The create path must preserve commercial_name too.
	resp, result := csvTestConfirm(t, manager, map[string]any{"rows": []map[string]any{{
		"row_number": row.RowNumber,
		"action":     "create",
		"fields":     row.Fields,
	}}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 confirm, got %d: %v", resp.StatusCode, result)
	}

	articles := csvTestFindArticles(t, manager, "Sibley")
	if len(articles) != 2 {
		t.Fatalf("expected 2 Sibley articles after create, got %d", len(articles))
	}
	for _, a := range articles {
		if a["commercial_name"] != "Sibley" {
			t.Errorf("expected commercial_name Sibley on re-imported article, got %v", a["commercial_name"])
		}
	}
}

// TestArticleCSVImportCategoryCaseInsensitive ensures a differently-cased tag
// resolves to the stored category instead of creating a duplicate, and that
// preview does not report it as a change.
func TestArticleCSVImportCategoryCaseInsensitive(t *testing.T) {
	env := csvTestEnv(t)
	manager := env.ClientAs("manager-equipment")

	catID := csvTestCreateCategory(t, env, "Mat")
	locID := csvTestLocationID(t, manager, "Hajkförrådet")
	csvTestCreateArticle(t, manager, map[string]any{
		"commercial_name": "Stormkök",
		"common_name":     "Stormkök 1",
		"category_id":     catID,
		"location_id":     locID,
		"description":     "old",
	})

	header := "commercial_name,common_name,count,description,instructions,manager_notes,location,place,tags,requires_approval,individually_tracked\n"
	preview := csvTestPreview(t, env, header+
		"Stormkök,Stormkök 1,1,new description,,,Hajkförrådet,,MAT,none,false\n")

	if len(preview.Rows) != 1 {
		t.Fatalf("expected 1 preview row, got %d", len(preview.Rows))
	}
	dup := preview.Rows[0]
	if dup.Status != "duplicate" {
		t.Fatalf("expected duplicate status, got %q", dup.Status)
	}
	if dup.Duplicate == nil {
		t.Fatal("expected duplicate details")
	}
	for _, f := range dup.Duplicate.ChangedFields {
		switch f {
		case "category":
			t.Error("MAT against a stored Mat must not be reported as a category change")
		case "location":
			t.Error("location is the duplicate key and must never appear in changed_fields")
		}
	}

	resp, result := csvTestConfirm(t, manager, map[string]any{"rows": []map[string]any{{
		"row_number":           dup.RowNumber,
		"action":               "update",
		"fields":               dup.Fields,
		"duplicate_article_id": dup.Duplicate.ArticleID,
	}}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 confirm, got %d: %v", resp.StatusCode, result)
	}

	if n := csvTestCountCategoriesByName(t, env, "Mat"); n != 1 {
		t.Errorf("expected exactly one Mat category after update, got %d", n)
	}
	matches := csvTestFindArticles(t, manager, "Stormkök")
	if len(matches) != 1 {
		t.Fatalf("expected 1 Stormkök article, got %d", len(matches))
	}
	if matches[0]["category_name"] != "Mat" {
		t.Errorf("expected article to keep the stored category name Mat, got %v", matches[0]["category_name"])
	}

	// Creating a new row with the same differently-cased tag must reuse the
	// existing category rather than create a second one.
	resp, result = csvTestConfirm(t, manager, map[string]any{"rows": []map[string]any{{
		"row_number": 2,
		"action":     "create",
		"fields": map[string]any{
			"commercial_name":      "Nytt",
			"common_name":          "Nytt 1",
			"count":                1,
			"location":             "Hajkförrådet",
			"tags":                 "MAT",
			"requires_approval":    "none",
			"individually_tracked": true,
		},
	}}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 confirm, got %d: %v", resp.StatusCode, result)
	}
	if n := csvTestCountCategoriesByName(t, env, "Mat"); n != 1 {
		t.Errorf("create with tag MAT must not duplicate the Mat category, got %d", n)
	}
	created := csvTestFindArticles(t, manager, "Nytt")
	if len(created) != 1 {
		t.Fatalf("expected 1 Nytt article, got %d", len(created))
	}
	if created[0]["category_name"] != "Mat" {
		t.Errorf("expected new article in category Mat, got %v", created[0]["category_name"])
	}

	// Export -> preview must report no category change either.
	exportPreview := csvTestPreview(t, env, string(csvTestExportBytes(t, manager)))
	for _, row := range exportPreview.Rows {
		if row.Duplicate == nil {
			continue
		}
		for _, f := range row.Duplicate.ChangedFields {
			if f == "category" {
				t.Errorf("row %d: export round-trip reported a category change", row.RowNumber)
			}
		}
	}
}

// TestArticleCSVImportIndividuallyTrackedMismatch ensures the tracking mode is
// surfaced in preview and rejected on update instead of being silently ignored.
func TestArticleCSVImportIndividuallyTrackedMismatch(t *testing.T) {
	env := csvTestEnv(t)
	manager := env.ClientAs("manager-equipment")

	catID := csvTestCreateCategory(t, env, "Sova")
	locID := csvTestLocationID(t, manager, "Hajkförrådet")
	csvTestCreateArticle(t, manager, map[string]any{
		"commercial_name":      "Sibley",
		"common_name":          "Sibley 1",
		"category_id":          catID,
		"location_id":          locID,
		"individually_tracked": true,
		"description":          "old",
	})

	header := "commercial_name,common_name,count,description,instructions,manager_notes,location,place,tags,requires_approval,individually_tracked\n"
	preview := csvTestPreview(t, env, header+
		"Sibley,Sibley 1,1,new,,,Hajkförrådet,,Sova,none,false\n")

	if len(preview.Rows) != 1 || preview.Rows[0].Status != "duplicate" {
		t.Fatalf("expected 1 duplicate preview row, got %+v", preview.Rows)
	}
	dup := preview.Rows[0]
	found := false
	for _, f := range dup.Duplicate.ChangedFields {
		if f == "individually_tracked" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected individually_tracked in changed_fields, got %v", dup.Duplicate.ChangedFields)
	}

	resp, result := csvTestConfirm(t, manager, map[string]any{"rows": []map[string]any{{
		"row_number":           dup.RowNumber,
		"action":               "update",
		"fields":               dup.Fields,
		"duplicate_article_id": dup.Duplicate.ArticleID,
	}}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %v", resp.StatusCode, result)
	}
	if result["error"] != "individually_tracked_mismatch" {
		t.Errorf("expected error key individually_tracked_mismatch, got %v", result["error"])
	}
	if got := int(result["row_number"].(float64)); got != dup.RowNumber {
		t.Errorf("expected row_number %d, got %d", dup.RowNumber, got)
	}

	matches := csvTestFindArticles(t, manager, "Sibley")
	if len(matches) != 1 {
		t.Fatalf("expected 1 Sibley article, got %d", len(matches))
	}
	if matches[0]["individually_tracked"] != true {
		t.Errorf("tracking mode must not change, got %v", matches[0]["individually_tracked"])
	}
}

// TestArticleCSVImportConfirmSkipSkipsValidation ensures a skip row with
// invalid values cannot abort an otherwise valid import.
func TestArticleCSVImportConfirmSkipSkipsValidation(t *testing.T) {
	env := csvTestEnv(t)
	manager := env.ClientAs("manager-equipment")

	body := map[string]any{"rows": []map[string]any{
		{
			"row_number": 2,
			"action":     "create",
			"fields": map[string]any{
				"commercial_name":      "Skapad",
				"common_name":          "Skapad 1",
				"count":                1,
				"location":             "Hajkförrådet",
				"tags":                 "Mat",
				"requires_approval":    "none",
				"individually_tracked": true,
			},
		},
		{
			// A craftable skip row: invalid approval level and an empty
			// location/count must be ignored because nothing is applied.
			"row_number": 3,
			"action":     "skip",
			"fields": map[string]any{
				"commercial_name":   "Hoppa",
				"common_name":       "Hoppa 1",
				"count":             0,
				"location":          "",
				"tags":              "",
				"requires_approval": "inte-giltigt",
			},
		},
	}}

	resp, result := csvTestConfirm(t, manager, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %v", resp.StatusCode, result)
	}
	if got := int(result["created"].(float64)); got != 1 {
		t.Errorf("expected created 1, got %d", got)
	}
	if got := int(result["skipped"].(float64)); got != 1 {
		t.Errorf("expected skipped 1, got %d", got)
	}

	matches := csvTestFindArticles(t, manager, "Skapad")
	if len(matches) != 1 {
		t.Fatalf("expected 1 created article, got %d", len(matches))
	}

	// An unknown action is still rejected.
	body["rows"] = []map[string]any{{
		"row_number": 4,
		"action":     "explode",
		"fields":     map[string]any{"common_name": "Nope", "location": "Hajkförrådet", "requires_approval": "none"},
	}}
	resp, result = csvTestConfirm(t, manager, body)
	if resp.StatusCode != http.StatusBadRequest || result["error"] != "invalid_action" {
		t.Fatalf("expected invalid_action 400, got %d: %v", resp.StatusCode, result)
	}
}

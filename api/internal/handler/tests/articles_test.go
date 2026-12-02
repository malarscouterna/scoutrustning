package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func TestArticleCRUD(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	// Get seed location and category IDs
	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()
	locID := locations[0]["id"].(string)

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	catID := categories[0]["id"].(string)

	var articleID string

	t.Run("manager can create article", func(t *testing.T) {
		body := map[string]any{
			"common_name":         "Sibley 10",
			"commercial_name":     "Sibley 600 Twin Ultimate",
			"category_id":         catID,
			"location_id":         locID,
			"individually_tracked": true,
			"place":               "Shelf 3",
		}
		b, _ := json.Marshal(body)
		resp, err := manager.Post("/api/v1/articles", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			respBody, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, respBody)
		}

		var article map[string]any
		json.NewDecoder(resp.Body).Decode(&article)
		articleID = article["id"].(string)

		if article["common_name"] != "Sibley 10" {
			t.Errorf("expected common_name Sibley 10, got %v", article["common_name"])
		}
		if article["status"] != "ok" {
			t.Errorf("expected status ok, got %v", article["status"])
		}
	})

	t.Run("leader can list articles", func(t *testing.T) {
		resp, err := leader.Get("/api/v1/articles")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}

		var articles []map[string]any
		json.NewDecoder(resp.Body).Decode(&articles)
		if len(articles) != 1 {
			t.Fatalf("expected 1 article, got %d", len(articles))
		}
		if articles[0]["location_name"] == nil {
			t.Error("expected location_name to be populated")
		}
	})

	t.Run("leader cannot create article", func(t *testing.T) {
		body := map[string]any{
			"common_name": "Nope",
			"category_id": catID,
			"location_id": locID,
		}
		b, _ := json.Marshal(body)
		resp, err := leader.Post("/api/v1/articles", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", resp.StatusCode)
		}
	})

	t.Run("manager can delete article", func(t *testing.T) {
		resp, err := manager.Delete("/api/v1/articles/" + articleID)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", resp.StatusCode)
		}
	})
}

func TestArticleCSVImport(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
	})

	manager := env.ClientAs("manager-equipment")

	t.Run("import CSV creates articles and auto-creates categories", func(t *testing.T) {
		csvPath := findCSVPath()
		content, err := os.ReadFile(csvPath)
		if err != nil {
			t.Skipf("CSV file not found at %s, skipping import test", csvPath)
		}

		preview := csvTestPreview(t, env, string(content))
		if len(preview.Rows) == 0 {
			t.Fatal("expected preview rows")
		}
		for _, row := range preview.Rows {
			if row.Status == "error" {
				t.Fatalf("row %d: unexpected preview error %q", row.RowNumber, row.Error)
			}
			if row.Fields.CommonName == "" {
				t.Fatalf("row %d: expected parsed common_name", row.RowNumber)
			}
		}

		result := doImportPreview(t, manager, preview)
		imported := int(result["created"].(float64))
		if imported == 0 {
			t.Fatal("expected some articles to be imported")
		}
		t.Logf("imported %d articles", imported)

		// Verify articles were created
		resp, _ := manager.Get("/api/v1/articles")
		var articles []map[string]any
		json.NewDecoder(resp.Body).Decode(&articles)
		resp.Body.Close()

		if len(articles) != imported {
			t.Errorf("expected %d articles in list, got %d", imported, len(articles))
		}

		// Verify categories were auto-created
		resp, _ = manager.Get("/api/v1/categories")
		var categories []map[string]any
		json.NewDecoder(resp.Body).Decode(&categories)
		resp.Body.Close()

		// Should have more than just the seed "Övrigt"
		if len(categories) < 5 {
			t.Errorf("expected multiple categories from import, got %d", len(categories))
		}
		t.Logf("categories after import: %d", len(categories))
	})

	t.Run("canonical place column maps directly, location untouched", func(t *testing.T) {
		csv := "commercial_name,common_name,location,place,tags\n" +
			"Kikare,Kikare 1,Karsvik,\"Östergården, Hylla 2\",Mat\n"
		preview := csvTestPreview(t, env, csv)
		if len(preview.Rows) != 1 || preview.Rows[0].Status != "new" {
			t.Fatalf("expected 1 new preview row, got %+v", preview.Rows)
		}
		if got := preview.Rows[0].Fields.Place; got != "Östergården, Hylla 2" {
			t.Errorf("expected place to map directly from the canonical column, got %q", got)
		}
		if got := preview.Rows[0].Fields.Location; got != "Karsvik" {
			t.Errorf("expected location 'Karsvik' (unchanged), got %q", got)
		}

		result := doImportPreview(t, manager, preview)
		if imported := int(result["created"].(float64)); imported != 1 {
			t.Fatalf("expected 1 imported, got %d: %v", imported, result)
		}

		resp, _ := manager.Get("/api/v1/articles?search=Kikare")
		var articles []map[string]any
		json.NewDecoder(resp.Body).Decode(&articles)
		resp.Body.Close()
		if len(articles) != 1 {
			t.Fatalf("expected 1 article, got %d", len(articles))
		}
		a := articles[0]
		if a["location_name"] != "Karsvik" {
			t.Errorf("expected location_name 'Karsvik' (unchanged), got %v", a["location_name"])
		}
		if a["place"] != "Östergården, Hylla 2" {
			t.Errorf("expected place to map directly from the canonical column, got %v", a["place"])
		}
	})

	t.Run("legacy plats/rum/lage compose into place, location untouched", func(t *testing.T) {
		csv := "commercial_name,common_name,location,plats,rum,lage,tags\n" +
			"Kokkärl,Kokkärl 1,Karsvik,ostergarden,Pysselhurts,Hylla 3,Mat\n"
		preview := csvTestPreview(t, env, csv)
		if len(preview.Rows) != 1 || preview.Rows[0].Status != "new" {
			t.Fatalf("expected 1 new preview row, got %+v", preview.Rows)
		}
		if got := preview.Rows[0].Fields.Place; got != "Östergården, Pysselhurts, Hylla 3" {
			t.Errorf("expected place composed from normalized plats + rum + lage, got %q", got)
		}
		if got := preview.Rows[0].Fields.Location; got != "Karsvik" {
			t.Errorf("expected location 'Karsvik' (unchanged), got %q", got)
		}

		result := doImportPreview(t, manager, preview)
		if imported := int(result["created"].(float64)); imported != 1 {
			t.Fatalf("expected 1 imported, got %d: %v", imported, result)
		}

		resp, _ := manager.Get("/api/v1/articles?search=Kokk%C3%A4rl")
		var articles []map[string]any
		json.NewDecoder(resp.Body).Decode(&articles)
		resp.Body.Close()
		if len(articles) != 1 {
			t.Fatalf("expected 1 article, got %d", len(articles))
		}
		a := articles[0]
		if a["location_name"] != "Karsvik" {
			t.Errorf("expected location_name 'Karsvik' (unchanged, no more location override), got %v", a["location_name"])
		}
		if a["place"] != "Östergården, Pysselhurts, Hylla 3" {
			t.Errorf("expected place composed from normalized plats + rum + lage, got %v", a["place"])
		}
	})

	t.Run("legacy title and titelgrupp columns fall back", func(t *testing.T) {
		csv := "titelgrupp,title,location,tags\n" +
			"Kvast,Kvast 1,Karsvik,Städ\n"
		preview := csvTestPreview(t, env, csv)
		if len(preview.Rows) != 1 || preview.Rows[0].Status != "new" {
			t.Fatalf("expected 1 new preview row, got %+v", preview.Rows)
		}
		fields := preview.Rows[0].Fields
		if fields.CommercialName != "Kvast" {
			t.Errorf("expected commercial_name 'Kvast' from titelgrupp, got %q", fields.CommercialName)
		}
		if fields.CommonName != "Kvast 1" {
			t.Errorf("expected common_name 'Kvast 1' from title, got %q", fields.CommonName)
		}

		result := doImportPreview(t, manager, preview)
		if imported := int(result["created"].(float64)); imported != 1 {
			t.Fatalf("expected 1 imported, got %d: %v", imported, result)
		}

		resp, _ := manager.Get("/api/v1/articles?search=Kvast")
		var articles []map[string]any
		json.NewDecoder(resp.Body).Decode(&articles)
		resp.Body.Close()
		if len(articles) != 1 {
			t.Fatalf("expected 1 article, got %d", len(articles))
		}
		if articles[0]["commercial_name"] != "Kvast" {
			t.Errorf("expected commercial_name 'Kvast', got %v", articles[0]["commercial_name"])
		}
	})

	t.Run("count creates quantity-tracked units", func(t *testing.T) {
		csv := "commercial_name,common_name,count,location,tags\n" +
			"Kastrull,Kastrull 1,3,Karsvik,Mat\n"
		preview := csvTestPreview(t, env, csv)
		if len(preview.Rows) != 1 || preview.Rows[0].Status != "new" {
			t.Fatalf("expected 1 new preview row, got %+v", preview.Rows)
		}
		if got := preview.Rows[0].Count; got != 3 {
			t.Errorf("expected count 3, got %d", got)
		}
		if preview.Rows[0].Fields.IndividuallyTracked {
			t.Error("expected count > 1 to be quantity-tracked")
		}

		result := doImportPreview(t, manager, preview)
		if imported := int(result["created"].(float64)); imported != 3 {
			t.Fatalf("expected 3 imported units, got %d: %v", imported, result)
		}

		resp, _ := manager.Get("/api/v1/articles?search=Kastrull")
		var articles []map[string]any
		json.NewDecoder(resp.Body).Decode(&articles)
		resp.Body.Close()
		if len(articles) != 3 {
			t.Fatalf("expected 3 articles, got %d", len(articles))
		}
		for _, a := range articles {
			if a["individually_tracked"] != false {
				t.Errorf("expected quantity-tracked article, got individually_tracked %v", a["individually_tracked"])
			}
		}
	})

	t.Run("missing common_name is skipped", func(t *testing.T) {
		csv := "commercial_name,common_name,location,tags\n" +
			"Giltig,Giltig 1,Karsvik,Mat\n" +
			"Saknas,,Karsvik,Mat\n"
		preview := csvTestPreview(t, env, csv)
		if len(preview.Rows) != 2 {
			t.Fatalf("expected 2 preview rows, got %d", len(preview.Rows))
		}
		if preview.Rows[0].Status != "new" {
			t.Errorf("row 2: expected status new, got %q", preview.Rows[0].Status)
		}
		if preview.Rows[1].Status != "error" || preview.Rows[1].Error != "common_name_missing" {
			t.Errorf("row 3: expected common_name_missing, got status %q error %q", preview.Rows[1].Status, preview.Rows[1].Error)
		}

		result := doImportPreview(t, manager, preview)
		if imported := int(result["created"].(float64)); imported != 1 {
			t.Fatalf("expected 1 imported, got %d: %v", imported, result)
		}
		if skipped := int(result["skipped"].(float64)); skipped != 1 {
			t.Errorf("expected 1 skipped, got %d", skipped)
		}

		resp, _ := manager.Get("/api/v1/articles?search=Saknas")
		var articles []map[string]any
		json.NewDecoder(resp.Body).Decode(&articles)
		resp.Body.Close()
		if len(articles) != 0 {
			t.Errorf("expected no articles for the missing common_name row, got %d", len(articles))
		}
	})
}

// doImportPreview confirms every non-error preview row with action "create",
// matching the old one-shot import semantics (always write, skip bad rows).
func doImportPreview(t *testing.T, manager *testutil.TestClient, preview csvTestPreviewResponse) map[string]any {
	t.Helper()
	rows := make([]map[string]any, 0, len(preview.Rows))
	var skipped int
	for _, row := range preview.Rows {
		if row.Status == "error" {
			skipped++
			continue
		}
		rows = append(rows, map[string]any{
			"row_number": row.RowNumber,
			"action":     "create",
			"fields":     row.Fields,
		})
	}

	resp, result := csvTestConfirm(t, manager, map[string]any{"rows": rows})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 confirm, got %d: %v", resp.StatusCode, result)
	}
	result["imported"] = result["created"]
	result["skipped"] = float64(skipped)
	return result
}

// doImport uploads a CSV string, previews it, and confirms every non-error row
// with action "create". The returned map also carries imported/skipped keys for
// callers written against the removed one-shot import response.
func doImport(t *testing.T, env *testutil.TestEnv, manager *testutil.TestClient, csv string) map[string]any {
	t.Helper()
	return doImportPreview(t, manager, csvTestPreview(t, env, csv))
}

func findCSVPath() string {
	_, filename, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(filename), "..", "..", "..", "..", "docs", "import-example.csv")
}

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func TestArticleListMultiFilters(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
	})

	manager := env.ClientAs("manager-equipment")

	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	if len(locations) < 2 || len(categories) == 0 {
		t.Fatalf("seed needs locations and a category, got %d/%d", len(locations), len(categories))
	}

	// The test seed only has one category per group. Add a second one so the
	// multi-category path is actually exercised.
	var secondCategoryID string
	if err := env.Pool.QueryRow(context.Background(),
		`INSERT INTO categories (group_id, name, sort_order) VALUES ('766', 'Testkategori', 2) RETURNING id`,
	).Scan(&secondCategoryID); err != nil {
		t.Fatalf("create second category: %v", err)
	}

	categoryIDs := []string{categories[0]["id"].(string), secondCategoryID}
	locationIDs := []string{locations[0]["id"].(string), locations[1]["id"].(string)}

	createArticle := func(commercial, common, categoryID, locationID string) {
		body := map[string]any{
			"commercial_name": commercial,
			"common_name":     common,
			"category_id":     categoryID,
			"location_id":     locationID,
			"status":          "ok",
			"approval_level":  "none",
		}
		b, _ := json.Marshal(body)
		resp, err := manager.Post("/api/v1/articles", bytes.NewReader(b))
		if err != nil {
			t.Fatalf("create article: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			var errBody map[string]any
			json.NewDecoder(resp.Body).Decode(&errBody)
			t.Fatalf("create article status %d: %v", resp.StatusCode, errBody)
		}
	}

	createArticle("Tält", "Tält 1", categoryIDs[0], locationIDs[0])
	createArticle("Stormkök", "Stormkök 1", categoryIDs[1], locationIDs[1])
	createArticle("Yxa", "Yxa 1", categoryIDs[0], locationIDs[1])

	t.Run("plural category and location filters", func(t *testing.T) {
		path := fmt.Sprintf(
			"/api/v1/articles?category_ids=%s,%s&location_ids=%s,%s&with_availability=true",
			categoryIDs[0], categoryIDs[1], locationIDs[0], locationIDs[1],
		)
		resp, err := manager.Get(path)
		if err != nil {
			t.Fatalf("list articles: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}

		var articles []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&articles); err != nil {
			t.Fatalf("decode articles: %v", err)
		}
		if len(articles) != 3 {
			t.Fatalf("expected 3 articles, got %d", len(articles))
		}
		for _, article := range articles {
			if !containsString(categoryIDs, article["category_id"].(string)) {
				t.Fatalf("article %v has category outside the filter", article["id"])
			}
			if !containsString(locationIDs, article["location_id"].(string)) {
				t.Fatalf("article %v has location outside the filter", article["id"])
			}
		}
	})

	t.Run("singular filters remain supported", func(t *testing.T) {
		path := fmt.Sprintf("/api/v1/articles?category_id=%s&location_id=%s", categoryIDs[1], locationIDs[1])
		resp, err := manager.Get(path)
		if err != nil {
			t.Fatalf("list articles: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}

		var articles []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&articles); err != nil {
			t.Fatalf("decode articles: %v", err)
		}
		if len(articles) != 1 {
			t.Fatalf("expected 1 article, got %d", len(articles))
		}
		if articles[0]["category_id"] != categoryIDs[1] || articles[0]["location_id"] != locationIDs[1] {
			t.Fatalf("article %v does not match the singular filters", articles[0]["id"])
		}
	})

	t.Run("empty plural filters are ignored", func(t *testing.T) {
		// Both code paths must treat an explicitly empty array as "no filter"
		// rather than "match nothing".
		for _, extra := range []string{"", "&with_availability=true"} {
			path := "/api/v1/articles?category_ids=&location_ids=" + extra
			resp, err := manager.Get(path)
			if err != nil {
				t.Fatalf("list articles: %v", err)
			}
			if resp.StatusCode != http.StatusOK {
				resp.Body.Close()
				t.Fatalf("expected 200 for %q, got %d", path, resp.StatusCode)
			}
			var articles []map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&articles); err != nil {
				resp.Body.Close()
				t.Fatalf("decode articles: %v", err)
			}
			resp.Body.Close()
			if len(articles) != 3 {
				t.Fatalf("expected 3 articles for %q, got %d", path, len(articles))
			}
		}
	})

	t.Run("whitespace and trailing commas are tolerated", func(t *testing.T) {
		query := url.Values{}
		query.Set("category_ids", fmt.Sprintf(" %s , %s ,", categoryIDs[0], categoryIDs[1]))
		query.Set("location_ids", fmt.Sprintf("%s, %s", locationIDs[0], locationIDs[1]))
		query.Set("with_availability", "true")
		resp, err := manager.Get("/api/v1/articles?" + query.Encode())
		if err != nil {
			t.Fatalf("list articles: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}

		var articles []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&articles); err != nil {
			t.Fatalf("decode articles: %v", err)
		}
		if len(articles) != 3 {
			t.Fatalf("expected 3 articles, got %d", len(articles))
		}
	})

	t.Run("invalid ids are rejected with 400", func(t *testing.T) {
		paths := []string{
			"/api/v1/articles?category_ids=not-a-uuid",
			"/api/v1/articles?category_ids=" + categoryIDs[0] + ",not-a-uuid",
			"/api/v1/articles?category_id=not-a-uuid",
			"/api/v1/articles?location_ids=not-a-uuid",
			"/api/v1/articles?location_ids=" + locationIDs[0] + ",not-a-uuid",
			"/api/v1/articles?location_id=not-a-uuid",
		}
		for _, path := range paths {
			resp, err := manager.Get(path)
			if err != nil {
				t.Fatalf("list articles: %v", err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("expected 400 for %q, got %d", path, resp.StatusCode)
			}
		}
	})
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

package tests

import (
	"context"
	"net/http"
	"testing"
)

// articleIDByCommon returns the id of the article with the common name.
func (f *pkgFixture) articleIDByCommon(t *testing.T, common string) string {
	t.Helper()
	var id string
	if err := f.env.Pool.QueryRow(context.Background(),
		`SELECT id::text FROM articles WHERE group_id = '766' AND common_name = $1 AND status <> 'archived' ORDER BY created_at LIMIT 1`, common).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *pkgFixture) bulkLocation(t *testing.T, location string, ids ...string) {
	t.Helper()
	status, body := doJSON(t, f.manager, "PUT", "/api/v1/articles/bulk", map[string]any{
		"article_ids": ids, "location_id": f.locs[location],
	})
	wantStatus(t, status, http.StatusOK, body)
	m := decodeMap(t, body)
	if m["updated"] != float64(len(ids)) {
		t.Fatalf("expected %d updated, got %s", len(ids), body)
	}
	if c, ok := m["conflicts"].([]any); !ok || len(c) != 0 {
		t.Fatalf("expected empty conflicts, got %s", body)
	}
}

func TestPackageFlow_BulkLocationMovesLines(t *testing.T) {
	t.Run("moving the last copy moves the line", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		f.article(t, "Tält", "Tält 2", "Östergården") // another location keeps its own line
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2), f.line("Tält", "Östergården", 1)}})
		id := pkg["id"].(string)
		f.bulkLocation(t, "Ladan", a)
		expectLines(t, f.packageLines(t, id), map[string]float64{"Tält@Ladan": 2, "Tält@Östergården": 1})
	})

	t.Run("a copy left behind keeps the line", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		b := f.article(t, "Tält", "Tält 2", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		id := pkg["id"].(string)
		f.bulkLocation(t, "Ladan", a)
		expectLines(t, f.packageLines(t, id), map[string]float64{"Tält@Kammaren": 2})
		// Moving the rest leaves nothing under the old key, so the line follows.
		f.bulkLocation(t, "Ladan", b)
		expectLines(t, f.packageLines(t, id), map[string]float64{"Tält@Ladan": 2})
	})

	t.Run("all copies in one request, several product types, merged with an existing line", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		b := f.article(t, "Tält", "Tält 2", "Kammaren")
		c := f.article(t, "", "Spade", "Kammaren")
		f.article(t, "Tält", "Tält 3", "Ladan")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{
			f.line("Tält", "Kammaren", 3), f.line("Tält", "Ladan", 4), f.line("Spade", "Kammaren", 1),
		}})
		id := pkg["id"].(string)
		f.bulkLocation(t, "Ladan", a, b, c)
		expectLines(t, f.packageLines(t, id), map[string]float64{"Tält@Ladan": 7, "Spade@Ladan": 1})
	})

	t.Run("an archived copy does not hold the line", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		b := f.article(t, "Tält", "Tält 2", "Kammaren")
		f.archiveArticle(t, b)
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		f.bulkLocation(t, "Ladan", a)
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Tält@Ladan": 2})
	})

	t.Run("moving to the same location changes nothing", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		f.bulkLocation(t, "Kammaren", a)
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Tält@Kammaren": 2})
	})
}

// importUpdate applies one CSV update row through the confirm endpoint.
func (f *pkgFixture) importRows(t *testing.T, rows ...map[string]any) {
	t.Helper()
	status, body := doJSON(t, f.manager, "POST", "/api/v1/articles/import/confirm", map[string]any{"rows": rows})
	wantStatus(t, status, http.StatusOK, body)
}

func (f *pkgFixture) updateRow(n int, articleID, commercial, common, location string, count int, tracked bool) map[string]any {
	return map[string]any{
		"row_number": n, "action": "update", "duplicate_article_id": articleID,
		"fields": map[string]any{
			"commercial_name": commercial, "common_name": common, "location": location,
			"count": count, "individually_tracked": tracked,
		},
	}
}

func TestPackageFlow_ImportRenameMovesLines(t *testing.T) {
	t.Run("renaming the last individual copy moves the line", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		f.importRows(t, f.updateRow(1, a, "Stortält", "Tält 1", "Kammaren", 1, true))
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Stortält@Kammaren": 2})
	})

	t.Run("a copy left under the old name keeps the line", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		b := f.article(t, "Tält", "Tält 2", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		id := pkg["id"].(string)
		f.importRows(t, f.updateRow(1, a, "Stortält", "Tält 1", "Kammaren", 1, true))
		expectLines(t, f.packageLines(t, id), map[string]float64{"Tält@Kammaren": 2})
		f.importRows(t, f.updateRow(1, b, "Stortält", "Tält 2", "Kammaren", 1, true))
		expectLines(t, f.packageLines(t, id), map[string]float64{"Stortält@Kammaren": 2})
	})

	t.Run("two rows moving the copies to the same name, in one import", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		b := f.article(t, "Tält", "Tält 2", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		f.importRows(t,
			f.updateRow(1, a, "Stortält", "Tält 1", "Kammaren", 1, true),
			f.updateRow(2, b, "Stortält", "Tält 2", "Kammaren", 1, true),
		)
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Stortält@Kammaren": 2})
	})

	t.Run("copies renamed to different names leave the line where it is", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		b := f.article(t, "Tält", "Tält 2", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		f.importRows(t,
			f.updateRow(1, a, "Stortält", "Tält 1", "Kammaren", 1, true),
			f.updateRow(2, b, "Litet tält", "Tält 2", "Kammaren", 1, true),
		)
		id := pkg["id"].(string)
		expectLines(t, f.packageLines(t, id), map[string]float64{"Tält@Kammaren": 2})
		_, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
		if decodeMap(t, body)["items"].([]any)[0].(map[string]any)["stale"] != true {
			t.Errorf("the line left behind is stale: %s", body)
		}
	})

	t.Run("a quantity-tracked group moves as a whole", func(t *testing.T) {
		f := newPkgFixture(t)
		f.importRows(t, map[string]any{
			"row_number": 1, "action": "create",
			"fields": map[string]any{"commercial_name": "Sovsäck", "common_name": "Sovsäck", "location": "Kammaren", "count": 3, "individually_tracked": false},
		})
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Sovsäck", "Kammaren", 3)}})
		id := f.articleIDByCommon(t, "Sovsäck")
		f.importRows(t, f.updateRow(1, id, "Vintersovsäck", "Sovsäck", "Kammaren", 3, false))
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Vintersovsäck@Kammaren": 3})
	})

	t.Run("an import that does not rename leaves lines alone", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		row := f.updateRow(1, a, "Tält", "Tält 1", "Kammaren", 1, true)
		row["fields"].(map[string]any)["description"] = "ny text"
		f.importRows(t, row)
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Tält@Kammaren": 2})
	})

	t.Run("a failed row rolls the moved lines back with the rest", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		status, body := doJSON(t, f.manager, "POST", "/api/v1/articles/import/confirm", map[string]any{"rows": []any{
			f.updateRow(1, a, "Stortält", "Tält 1", "Kammaren", 1, true),
			map[string]any{"row_number": 2, "action": "bogus"},
		}})
		wantStatus(t, status, http.StatusBadRequest, body)
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Tält@Kammaren": 2})
	})
}

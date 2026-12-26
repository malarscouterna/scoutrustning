package tests

import (
	"net/http"
	"slices"
	"testing"
)

// archivePaths are the single-article ways of archiving besides bulk archive.
var archivePaths = map[string]func(t *testing.T, f archiveFixture, articleID string) (int, []byte){
	"status endpoint": func(t *testing.T, f archiveFixture, articleID string) (int, []byte) {
		return doJSON(t, f.manager, "PUT", "/api/v1/articles/"+articleID+"/status", map[string]any{"status": "archived"})
	},
	"article edit": func(t *testing.T, f archiveFixture, articleID string) (int, []byte) {
		code, body := doJSON(t, f.manager, "GET", "/api/v1/articles/"+articleID, nil)
		wantStatus(t, code, http.StatusOK, body)
		article := decodeMap(t, body)
		article["status"] = "archived"
		article["common_name"] = "Renamed"
		delete(article, "links")
		delete(article, "purchase_price")
		delete(article, "purchase_date")
		return doJSON(t, f.manager, "PUT", "/api/v1/articles/"+articleID, article)
	},
}

func TestArchiveFlow_SingleArticlePaths(t *testing.T) {
	for name, archive := range archivePaths {
		t.Run(name+" swaps in an equivalent", func(t *testing.T) {
			f := newArchiveFixture(t)
			old := f.article(t, "Tält", "Tält 1", "Kammaren")
			spare := f.article(t, "Tält", "Tält 2", "Kammaren")
			id := f.booking(t, "confirmed", "Tält")

			code, body := archive(t, f, old)
			wantStatus(t, code, http.StatusOK, body)
			if got := f.bookedArticles(t, id); !slices.Equal(got, []string{spare}) {
				t.Fatalf("expected the spare, got %v", got)
			}
			if len(f.events(t, id, "swap")) != 1 || f.status(t, old) != "archived" {
				t.Fatal("expected a swap event and an archived article")
			}
		})

		t.Run(name+" removes from a draft", func(t *testing.T) {
			f := newArchiveFixture(t)
			tent := f.article(t, "Tält", "Tält 1", "Kammaren")
			id := f.booking(t, "draft", "Tält")

			code, body := archive(t, f, tent)
			wantStatus(t, code, http.StatusOK, body)
			if got := f.bookedArticles(t, id); len(got) != 0 {
				t.Fatalf("expected no items, got %v", got)
			}
		})

		t.Run(name+" is blocked and changes nothing", func(t *testing.T) {
			f := newArchiveFixture(t)
			tent := f.article(t, "Tält", "Tält 1", "Kammaren")
			id := f.booking(t, "submitted", "Tält")

			code, body := archive(t, f, tent)
			wantStatus(t, code, http.StatusConflict, body)
			got := decodeMap(t, body)
			conflicts := got["conflicts"].([]any)
			if got["error"] != "article_has_active_bookings" || len(conflicts) != 1 ||
				conflicts[0].(map[string]any)["booking_id"] != id {
				t.Fatalf("unexpected response: %s", body)
			}
			code, body = doJSON(t, f.manager, "GET", "/api/v1/articles/"+tent, nil)
			wantStatus(t, code, http.StatusOK, body)
			article := decodeMap(t, body)
			if article["status"] != "ok" || article["common_name"] != "Tält 1" {
				t.Fatalf("expected the article unchanged, got %s", body)
			}
			if got := f.bookedArticles(t, id); !slices.Equal(got, []string{tent}) {
				t.Fatalf("expected the item kept, got %v", got)
			}
		})
	}
}

func TestArchiveFlow_CountReduction(t *testing.T) {
	setup := func(t *testing.T, units int) (archiveFixture, []string) {
		t.Helper()
		f := newArchiveFixture(t)
		var ids []string
		for range units {
			ids = append(ids, f.article(t, "Kåsa", "Kåsa", "Kammaren"))
		}
		f.exec(t, `UPDATE articles SET individually_tracked = false WHERE commercial_name = 'Kåsa'`)
		return f, ids
	}
	reduce := func(t *testing.T, f archiveFixture, count int) (int, []byte) {
		t.Helper()
		return doJSON(t, f.manager, "POST", "/api/v1/articles/group-count", map[string]any{
			"commercial_name": "Kåsa", "location_id": f.locs["Kammaren"], "new_count": count,
		})
	}
	book := func(t *testing.T, f archiveFixture, status string, quantity int) string {
		t.Helper()
		id := f.booking(t, "draft")
		code, body := doJSON(t, f.env.ClientAs("leader-yggdrasil"), "POST", "/api/v1/bookings/"+id+"/items",
			map[string]any{"commercial_name": "Kåsa", "quantity": quantity})
		wantStatus(t, code, http.StatusCreated, body)
		f.exec(t, `UPDATE bookings SET status = $1 WHERE id = $2`, status, id)
		return id
	}

	t.Run("free units go first", func(t *testing.T) {
		f, _ := setup(t, 4)
		id := book(t, f, "confirmed", 2)
		before := f.bookedArticles(t, id)
		code, body := reduce(t, f, 2)
		wantStatus(t, code, http.StatusOK, body)
		if got := f.bookedArticles(t, id); !slices.Equal(got, before) {
			t.Fatalf("expected the booking untouched, got %v (was %v)", got, before)
		}
	})

	t.Run("a draft loses items", func(t *testing.T) {
		f, _ := setup(t, 3)
		id := book(t, f, "draft", 3)
		code, body := reduce(t, f, 1)
		wantStatus(t, code, http.StatusOK, body)
		if got := f.bookedArticles(t, id); len(got) != 1 {
			t.Fatalf("expected 1 item left, got %v", got)
		}
		if len(f.events(t, id, "items_changed")) < 2 {
			t.Fatal("expected a note about the removal")
		}
	})

	t.Run("a confirmed booking blocks and nothing changes", func(t *testing.T) {
		f, ids := setup(t, 3)
		draft := book(t, f, "draft", 1)
		confirmed := book(t, f, "confirmed", 2)
		code, body := reduce(t, f, 1)
		wantStatus(t, code, http.StatusConflict, body)
		if decodeMap(t, body)["error"] != "article_has_active_bookings" {
			t.Fatalf("unexpected response: %s", body)
		}
		if len(f.bookedArticles(t, draft)) != 1 || len(f.bookedArticles(t, confirmed)) != 2 {
			t.Fatal("expected both bookings untouched")
		}
		for _, id := range ids {
			if f.status(t, id) != "ok" {
				t.Fatal("expected nothing archived")
			}
		}
	})
}

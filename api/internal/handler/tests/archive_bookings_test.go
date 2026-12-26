package tests

import (
	"net/http"
	"slices"
	"testing"
)

type archiveFixture struct {
	*pkgFixture
	teamID string
}

func newArchiveFixture(t *testing.T) archiveFixture {
	t.Helper()
	f := newPkgFixture(t)
	return archiveFixture{f, getTeamID(t, f.env.ClientAs("leader-yggdrasil"), "Yggdrasil")}
}

// booking makes a booking of one unit of each product and moves it to status.
func (f archiveFixture) booking(t *testing.T, status string, products ...string) string {
	t.Helper()
	leader := f.env.ClientAs("leader-yggdrasil")
	id := createBookingWithDates(t, leader, f.teamID, nextYear+"-05-01", nextYear+"-05-03")
	for _, p := range products {
		code, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": p, "quantity": 1})
		wantStatus(t, code, http.StatusCreated, body)
	}
	if status != "draft" {
		f.exec(t, `UPDATE bookings SET status = $1 WHERE id = $2`, status, id)
	}
	return id
}

func (f archiveFixture) archive(t *testing.T, ids ...string) map[string]any {
	t.Helper()
	code, body := doJSON(t, f.manager, "PUT", "/api/v1/articles/bulk", map[string]any{"article_ids": ids, "status": "archived"})
	wantStatus(t, code, http.StatusOK, body)
	return decodeMap(t, body)
}

func (f archiveFixture) events(t *testing.T, bookingID, eventType string) []map[string]any {
	t.Helper()
	code, body := doJSON(t, f.manager, "GET", "/api/v1/bookings/"+bookingID+"/events", nil)
	wantStatus(t, code, http.StatusOK, body)
	var found []map[string]any
	for _, e := range decodeList(t, body) {
		if e["event_type"] == eventType {
			found = append(found, e)
		}
	}
	return found
}

func (f archiveFixture) status(t *testing.T, articleID string) string {
	t.Helper()
	code, body := doJSON(t, f.manager, "GET", "/api/v1/articles/"+articleID, nil)
	wantStatus(t, code, http.StatusOK, body)
	return decodeMap(t, body)["status"].(string)
}

func TestArchiveFlow_SwapsEveryReservingBooking(t *testing.T) {
	for _, status := range []string{"draft", "submitted", "rejected", "confirmed", "approved", "picked_up"} {
		t.Run(status, func(t *testing.T) {
			f := newArchiveFixture(t)
			old := f.article(t, "Tält", "Tält 1", "Kammaren")
			spare := f.article(t, "Tält", "Tält 2", "Kammaren")
			id := f.booking(t, status, "Tält")

			if got := f.archive(t, old); got["updated"].(float64) != 1 {
				t.Fatalf("expected the article archived, got %v", got)
			}
			if got := f.bookedArticles(t, id); !slices.Equal(got, []string{spare}) {
				t.Fatalf("expected the spare, got %v", got)
			}
			if len(f.events(t, id, "swap")) != 1 {
				t.Fatal("expected a swap event")
			}
		})
	}
}

func TestArchiveFlow_WithoutReplacement(t *testing.T) {
	for _, status := range []string{"draft", "rejected"} {
		t.Run(status+" loses the item", func(t *testing.T) {
			f := newArchiveFixture(t)
			tent := f.article(t, "Tält", "Tält 1", "Kammaren")
			id := f.booking(t, status, "Tält")

			if got := f.archive(t, tent); got["updated"].(float64) != 1 {
				t.Fatalf("expected the article archived, got %v", got)
			}
			if got := f.bookedArticles(t, id); len(got) != 0 {
				t.Fatalf("expected no items, got %v", got)
			}
			notes := f.events(t, id, "items_changed")
			if len(notes) == 0 || notes[len(notes)-1]["message"] != "Tog bort Tält 1 eftersom föremålet arkiverades och inget likvärdigt exemplar är ledigt." {
				t.Fatalf("expected a note about the removal, got %v", notes)
			}
		})
	}

	for _, status := range []string{"submitted", "confirmed", "approved", "picked_up"} {
		t.Run(status+" blocks and nothing changes", func(t *testing.T) {
			f := newArchiveFixture(t)
			// The first tent has a replacement, the stove has none.
			tent := f.article(t, "Tält", "Tält 1", "Kammaren")
			f.article(t, "Tält", "Tält 2", "Kammaren")
			stove := f.article(t, "Kök", "Kök 1", "Kammaren")
			// An unnamed product is not equivalent to another unnamed one.
			f.article(t, "", "Yxa", "Kammaren")
			swappable := f.booking(t, "draft", "Tält")
			blocking := f.booking(t, status, "Kök")

			got := f.archive(t, tent, stove)
			conflicts := got["conflicts"].([]any)
			if len(conflicts) != 1 || conflicts[0].(map[string]any)["booking_id"] != blocking {
				t.Fatalf("expected the stove booking as only conflict, got %v", got)
			}
			if b := f.bookedArticles(t, swappable); !slices.Equal(b, []string{tent}) {
				t.Fatalf("expected no swap, got %v", b)
			}
			if len(f.events(t, swappable, "swap")) != 0 {
				t.Fatal("expected no swap event")
			}
			if f.status(t, tent) != "ok" || f.status(t, stove) != "ok" {
				t.Fatal("expected nothing archived")
			}
		})
	}
}

func TestArchiveFlow_ArticleInSeveralBookings(t *testing.T) {
	f := newArchiveFixture(t)
	old := f.article(t, "Tält", "Tält 1", "Kammaren")
	spare := f.article(t, "Tält", "Tält 2", "Kammaren")
	first := f.booking(t, "confirmed", "Tält")
	second := f.booking(t, "draft")
	f.exec(t, `UPDATE bookings SET start_date = '`+nextYear+`-06-01', end_date = '`+nextYear+`-06-03' WHERE id = $1`, second)
	code, body := doJSON(t, f.env.ClientAs("leader-yggdrasil"), "POST", "/api/v1/bookings/"+second+"/items", map[string]any{"commercial_name": "Tält", "quantity": 1})
	wantStatus(t, code, http.StatusCreated, body)

	f.archive(t, old)
	for _, id := range []string{first, second} {
		if got := f.bookedArticles(t, id); !slices.Equal(got, []string{spare}) {
			t.Fatalf("expected the spare on both bookings, got %v", got)
		}
	}
}

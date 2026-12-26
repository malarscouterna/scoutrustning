package tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// tents creates n individually tracked "Tält" articles and returns their IDs
// in assignment order.
func (f *pkgFixture) tents(t *testing.T, n int) []string {
	t.Helper()
	ids := make([]string, n)
	for i := range n {
		ids[i] = f.article(t, "Tält", "Tält "+string(rune('1'+i)), "Kammaren")
	}
	return ids
}

func (f *pkgFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.env.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// bookedArticles returns the article IDs on a booking.
func (f *pkgFixture) bookedArticles(t *testing.T, bookingID string) []string {
	t.Helper()
	status, body := doJSON(t, f.manager, "GET", "/api/v1/bookings/"+bookingID, nil)
	wantStatus(t, status, http.StatusOK, body)
	var ids []string
	for _, item := range decodeMap(t, body)["items"].([]any) {
		ids = append(ids, item.(map[string]any)["article_id"].(string))
	}
	return ids
}

// concurrently runs the requests at the same time and returns their statuses.
func concurrently(requests ...func() (int, []byte)) []int {
	statuses := make([]int, len(requests))
	start := make(chan struct{})
	done := make(chan struct{}, len(requests))
	for i, request := range requests {
		go func() {
			<-start
			statuses[i], _ = request()
			done <- struct{}{}
		}()
	}
	close(start)
	for range requests {
		<-done
	}
	return statuses
}

func (f *pkgFixture) assertNoSharedArticles(t *testing.T, round int) {
	t.Helper()
	var shared int
	if err := f.env.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM booking_items x
		JOIN bookings a ON a.id = x.booking_id
		JOIN booking_items y ON y.article_id = x.article_id AND y.id > x.id
		JOIN bookings b ON b.id = y.booking_id
		WHERE a.start_date <= b.end_date AND b.start_date <= a.end_date`).Scan(&shared); err != nil {
		t.Fatal(err)
	}
	if shared != 0 {
		t.Fatalf("round %d: %d articles are held by two overlapping bookings", round, shared)
	}
}

func TestAssignmentFlow_Concurrent(t *testing.T) {
	f := newPkgFixture(t)
	f.tents(t, 2)
	leader := f.env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")
	reset := func() { f.exec(t, `DELETE FROM booking_events; DELETE FROM booking_items; DELETE FROM bookings`) }
	booking := func(start, end string) string { return createBookingWithDates(t, leader, teamID, start, end) }
	add := func(id string) func() (int, []byte) {
		return func() (int, []byte) {
			return doJSONNoFatal(leader, "POST", "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Tält", "quantity": 1})
		}
	}

	t.Run("adding items", func(t *testing.T) {
		for round := range 5 {
			reset()
			statuses := concurrently(
				add(booking(nextYear+"-05-01", nextYear+"-05-03")),
				add(booking(nextYear+"-05-02", nextYear+"-05-04")),
				add(booking(nextYear+"-05-03", nextYear+"-05-05")),
			)
			created := 0
			for _, s := range statuses {
				if s == http.StatusCreated {
					created++
				} else if s != http.StatusConflict {
					t.Fatalf("unexpected status %d", s)
				}
			}
			if created != 2 {
				t.Fatalf("round %d: expected 2 of 3 adds to succeed, got %v", round, statuses)
			}
			f.assertNoSharedArticles(t, round)
		}
	})

	t.Run("changing dates", func(t *testing.T) {
		for round := range 5 {
			reset()
			a := booking(nextYear+"-05-01", nextYear+"-05-03")
			b := booking(nextYear+"-06-01", nextYear+"-06-03")
			add(a)()
			add(b)()
			move := func(id string) func() (int, []byte) {
				return func() (int, []byte) {
					return doJSONNoFatal(leader, "PUT", "/api/v1/bookings/"+id, map[string]any{"start_date": nextYear + "-07-01", "end_date": nextYear + "-07-03"})
				}
			}
			for _, s := range concurrently(move(a), move(b)) {
				if s != http.StatusOK {
					t.Fatalf("round %d: expected both date changes to succeed, got %d", round, s)
				}
			}
			f.assertNoSharedArticles(t, round)
		}
	})

	t.Run("swapping at pickup", func(t *testing.T) {
		spare := f.article(t, "Tält", "Tält 9", "Kammaren")
		for round := range 5 {
			reset()
			swaps := make([]func() (int, []byte), 2)
			for i := range swaps {
				id := booking(nextYear+"-05-01", nextYear+"-05-03")
				add(id)()
				status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/submit", nil)
				wantStatus(t, status, http.StatusOK, body)
				status, body = doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/pickup", nil)
				wantStatus(t, status, http.StatusOK, body)
				_, body = doJSON(t, leader, "GET", "/api/v1/bookings/"+id, nil)
				itemID := decodeMap(t, body)["items"].([]any)[0].(map[string]any)["id"].(string)
				swaps[i] = func() (int, []byte) {
					return doJSONNoFatal(leader, "POST", "/api/v1/bookings/"+id+"/items/"+itemID+"/swap", map[string]any{"new_article_id": spare})
				}
			}
			statuses := concurrently(swaps...)
			if statuses[0]+statuses[1] != http.StatusOK+http.StatusConflict {
				t.Fatalf("round %d: expected one swap and one conflict, got %v", round, statuses)
			}
			f.assertNoSharedArticles(t, round)
		}
	})

	t.Run("a rejected date change keeps the articles it had", func(t *testing.T) {
		reset()
		a := booking(nextYear+"-05-01", nextYear+"-05-03")
		for range 3 {
			add(a)()
		}
		// Others hold two of the three tents in July: A's third tent stays, one
		// of the others could move onto nothing, so the change is rejected.
		other := booking(nextYear+"-07-01", nextYear+"-07-03")
		add(other)()
		add(other)()
		before := f.bookedArticles(t, a)
		status, body := doJSON(t, leader, "PUT", "/api/v1/bookings/"+a, map[string]any{"start_date": nextYear + "-07-01", "end_date": nextYear + "-07-03"})
		wantStatus(t, status, http.StatusConflict, body)
		after := f.bookedArticles(t, a)
		if fmt.Sprint(before) != fmt.Sprint(after) {
			t.Fatalf("expected articles unchanged, got %v then %v", before, after)
		}
	})
}

func TestBookingFlow_CopySubstitutes(t *testing.T) {
	f := newPkgFixture(t)
	tents := f.tents(t, 3)
	leader := f.env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")
	add := func(t *testing.T, id string, quantity int) {
		t.Helper()
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Tält", "quantity": quantity})
		wantStatus(t, status, http.StatusCreated, body)
	}

	source := createBookingWithDates(t, leader, teamID, nextYear+"-05-01", nextYear+"-05-03")
	add(t, source, 2)
	// Someone else holds the first tent in June.
	holder := createBookingWithDates(t, leader, teamID, nextYear+"-06-01", nextYear+"-06-03")
	add(t, holder, 1)

	copyTo := func(t *testing.T, start, end string) (string, float64, float64) {
		t.Helper()
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+source+"/copy", map[string]any{"start_date": start, "end_date": end})
		wantStatus(t, status, http.StatusCreated, body)
		m := decodeMap(t, body)
		return m["booking"].(map[string]any)["id"].(string), m["items_copied"].(float64), m["items_total"].(float64)
	}

	t.Run("a held article is substituted", func(t *testing.T) {
		id, copied, total := copyTo(t, nextYear+"-06-01", nextYear+"-06-03")
		if copied != 2 || total != 2 {
			t.Fatalf("expected 2 of 2 items, got %v of %v", copied, total)
		}
		got := map[string]bool{}
		for _, a := range f.bookedArticles(t, id) {
			got[a] = true
		}
		if !got[tents[1]] || !got[tents[2]] {
			t.Fatalf("expected tents 2 and 3, got %v", got)
		}
		f.assertNoSharedArticles(t, 0)
	})

	t.Run("without a free unit the item is skipped", func(t *testing.T) {
		_, copied, total := copyTo(t, nextYear+"-06-02", nextYear+"-06-02")
		if copied != 0 || total != 2 {
			t.Fatalf("expected 0 of 2 items, got %v of %v", copied, total)
		}
		f.assertNoSharedArticles(t, 0)
	})

	t.Run("invalid dates", func(t *testing.T) {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+source+"/copy", map[string]any{"start_date": nextYear + "-06-03", "end_date": nextYear + "-06-01"})
		wantStatus(t, status, http.StatusBadRequest, body)
	})
}

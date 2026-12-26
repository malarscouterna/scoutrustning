package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// whileLocked holds the assignment lock, starts request, and once the request
// waits for the lock (or has already answered) applies change and commits, as a
// concurrent writer would. It returns the request's status.
func (e mergeEnv) whileLocked(t *testing.T, change func(pgx.Tx), request func() (int, []byte)) int {
	t.Helper()
	ctx := context.Background()
	tx, err := e.env.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('assign-articles:766', 0))`); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		status, _ := request()
		done <- status
	}()
	status := 0
	for deadline := time.Now().Add(10 * time.Second); ; {
		var waiting int
		if err := e.env.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		select {
		case status = <-done:
		case <-time.After(10 * time.Millisecond):
			if time.Now().Before(deadline) {
				continue
			}
			t.Fatal("the request neither answered nor waited for the lock")
		}
		break
	}
	change(tx)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if status == 0 {
		status = <-done
	}
	return status
}

func execTx(t *testing.T, sql string, args ...any) func(pgx.Tx) {
	return func(tx pgx.Tx) {
		t.Helper()
		if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
			t.Error(err)
		}
	}
}

func (e mergeEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.env.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (e mergeEnv) post(client *testutil.TestClient, path string, body any) func() (int, []byte) {
	return func() (int, []byte) { return doJSONNoFatal(client, "POST", path, body) }
}

// Every status change reads the booking under the assignment lock, so none acts
// on the status it had before another writer finished.
func TestStatusLockFlow_StaleStatus(t *testing.T) {
	setStatus := func(t *testing.T, id, status string) func(pgx.Tx) {
		return execTx(t, `UPDATE bookings SET status = $1 WHERE id = $2`, status, id)
	}
	setup := func(t *testing.T) (mergeEnv, string) {
		e := setupMergeEnv(t)
		createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
		createApprovalArticle(t, e.manager, "Kanot", "high", e.catID, e.locID)
		return e, e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
	}
	wantCode := func(t *testing.T, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("expected %d, got %d", want, got)
		}
	}

	t.Run("submit sees an item added meanwhile", func(t *testing.T) {
		e, id := setup(t)
		add := execTx(t, `INSERT INTO booking_items (group_id, booking_id, article_id)
			SELECT group_id, $1, id FROM articles WHERE commercial_name = 'Kanot'`, id)
		wantCode(t, e.whileLocked(t, add, e.post(e.leader, "/api/v1/bookings/"+id+"/submit", nil)), http.StatusOK)
		if got := e.status(t, id); got != "submitted" {
			t.Errorf("expected submitted, got %s", got)
		}
	})

	for _, action := range []string{"approve", "reject"} {
		t.Run(action+" of a booking reopened meanwhile", func(t *testing.T) {
			e, id := setup(t)
			e.exec(t, `UPDATE bookings SET status = 'submitted' WHERE id = $1`, id)
			got := e.whileLocked(t, setStatus(t, id, "draft"), e.post(e.manager, "/api/v1/bookings/"+id+"/"+action, nil))
			wantCode(t, got, http.StatusNotFound)
			if got := e.status(t, id); got != "draft" {
				t.Errorf("expected draft, got %s", got)
			}
		})
	}

	for _, c := range []struct{ action, from, to string }{
		{"cancel", "confirmed", "picked_up"},
		{"reopen", "confirmed", "picked_up"},
		{"finish-pickup", "picked_up", "confirmed"},
		{"return", "picked_up", "confirmed"},
	} {
		t.Run(c.action, func(t *testing.T) {
			e, id := setup(t)
			e.exec(t, `UPDATE bookings SET status = $1 WHERE id = $2`, c.from, id)
			if c.action == "finish-pickup" {
				e.exec(t, `UPDATE booking_items SET pickup_status = 'picked_up' WHERE booking_id = $1`, id)
			}
			if c.action == "return" {
				e.exec(t, `UPDATE booking_items SET pickup_status = 'picked_up', return_status = 'returned_ok' WHERE booking_id = $1`, id)
			}
			got := e.whileLocked(t, setStatus(t, id, c.to), e.post(e.leader, "/api/v1/bookings/"+id+"/"+c.action, nil))
			wantCode(t, got, http.StatusBadRequest)
			if got := e.status(t, id); got != c.to {
				t.Errorf("expected %s, got %s", c.to, got)
			}
		})
	}

	t.Run("removing an item of a booking returned meanwhile", func(t *testing.T) {
		e, id := setup(t)
		item := getBookingItems(t, e.leader, id)[0]["id"].(string)
		got := e.whileLocked(t, setStatus(t, id, "returned"), func() (int, []byte) {
			return doJSONNoFatal(e.leader, "DELETE", "/api/v1/bookings/"+id+"/items/"+item, nil)
		})
		wantCode(t, got, http.StatusBadRequest)
		if n := len(getBookingItems(t, e.leader, id)); n != 1 {
			t.Errorf("expected the item to stay, got %d", n)
		}
	})

	t.Run("registering a return on a booking no longer picked up", func(t *testing.T) {
		e, id := setup(t)
		e.exec(t, `UPDATE bookings SET status = 'picked_up' WHERE id = $1`, id)
		item := getBookingItems(t, e.leader, id)[0]["id"].(string)
		got := e.whileLocked(t, setStatus(t, id, "confirmed"), func() (int, []byte) {
			return doJSONNoFatal(e.leader, "PUT", "/api/v1/bookings/"+id+"/items/"+item+"/return", map[string]any{"return_status": "returned_ok"})
		})
		wantCode(t, got, http.StatusBadRequest)
	})

	t.Run("auto-archive of a draft submitted meanwhile", func(t *testing.T) {
		e, id := setup(t)
		e.exec(t, `UPDATE group_settings SET draft_archive_days = 3 WHERE group_id = '766'`)
		e.exec(t, `UPDATE bookings SET created_at = now() - interval '10 days' WHERE id = $1`, id)
		archived := -1
		e.whileLocked(t, setStatus(t, id, "confirmed"), func() (int, []byte) {
			n, err := handler.ArchiveExpiredBookings(context.Background(), e.env.Pool, e.env.Queries)
			if err != nil {
				t.Error(err)
			}
			archived = n
			return http.StatusOK, nil
		})
		if got := e.status(t, id); got != "confirmed" || archived != 0 {
			t.Errorf("expected an untouched confirmed booking, got %s (%d archived)", got, archived)
		}
	})
}

func TestStatusLockFlow_ConcurrentSubmit(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kanot", "high", e.catID, e.locID)

	for round := range 20 {
		e.exec(t, `DELETE FROM booking_events`)
		e.exec(t, `DELETE FROM booking_items`)
		e.exec(t, `DELETE FROM bookings`)
		id := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
		concurrently(
			e.post(e.leader, "/api/v1/bookings/"+id+"/submit", nil),
			e.post(e.leader, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Kanot", "quantity": 1}),
		)
		if status := e.status(t, id); status == "confirmed" && len(getBookingItems(t, e.leader, id)) == 2 {
			t.Fatalf("round %d: confirmed with an unapproved item", round)
		}
	}
}

// A released or returned item only takes its article back while it is free.
func TestPickupFlow_ReclaimNeedsFreeArticle(t *testing.T) {
	// taken makes a picked-up booking whose Kök is released or returned by
	// state, and lets another booking take it.
	taken := func(t *testing.T, state string) (mergeEnv, string, string) {
		e := setupMergeEnv(t)
		createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
		createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)
		id := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält", "Kök")
		e.submit(t, id)
		var tent, stove string
		for _, item := range getBookingItems(t, e.leader, id) {
			if item["commercial_name"] == "Tält" {
				tent = item["id"].(string)
			} else {
				stove = item["id"].(string)
			}
		}
		setItemPickup(t, e.leader, id, tent, "picked_up")
		if state == "released" {
			finishPickup(t, e.leader, id, http.StatusOK)
		} else {
			setItemPickup(t, e.leader, id, stove, "picked_up")
			setReturn(t, e, id, stove, "returned_ok", http.StatusOK)
		}
		e.booking(t, nextYear+"-06-02", nextYear+"-06-03", "Kök")
		return e, id, stove
	}
	refused := func(t *testing.T, e mergeEnv, id, item, kind string, body map[string]any) {
		t.Helper()
		code, resp := doJSON(t, e.leader, "PUT", "/api/v1/bookings/"+id+"/items/"+item+"/"+kind, body)
		wantStatus(t, code, http.StatusConflict, resp)
		if got := decodeMap(t, resp)["error"]; got != "item_held_by_other_booking" {
			t.Errorf("unexpected error %v", got)
		}
	}

	t.Run("released item", func(t *testing.T) {
		e, id, stove := taken(t, "released")
		refused(t, e, id, stove, "pickup", map[string]any{"pickup_status": "picked_up"})
		refused(t, e, id, stove, "pickup", map[string]any{"pickup_status": ""})
	})

	t.Run("returned item", func(t *testing.T) {
		e, id, stove := taken(t, "returned")
		refused(t, e, id, stove, "return", map[string]any{"return_status": ""})
		refused(t, e, id, stove, "return", map[string]any{"return_status": "delayed", "expected_return_date": nextYear + "-06-07"})
		refused(t, e, id, stove, "pickup", map[string]any{"pickup_status": ""})
		// A change that keeps the article released is still allowed.
		setReturn(t, e, id, stove, "missing", http.StatusOK)
	})

	t.Run("returned booking stays returned", func(t *testing.T) {
		e, id, stove := taken(t, "returned")
		for _, item := range getBookingItems(t, e.leader, id) {
			if item["id"] != stove {
				setReturn(t, e, id, item["id"].(string), "returned_ok", http.StatusOK)
			}
		}
		postBooking(t, e.leader, "/api/v1/bookings/"+id+"/return", nil, http.StatusOK)
		refused(t, e, id, stove, "return", map[string]any{"return_status": ""})
		if got := e.status(t, id); got != "returned" {
			t.Errorf("expected returned, got %s", got)
		}
	})
}

func setReturn(t *testing.T, e mergeEnv, bookingID, itemID, status string, want int) {
	t.Helper()
	code, body := doJSON(t, e.leader, "PUT", "/api/v1/bookings/"+bookingID+"/items/"+itemID+"/return", map[string]any{"return_status": status})
	wantStatus(t, code, want, body)
}

func TestPickupFlow_SubmitAndRemoveWhilePickedUp(t *testing.T) {
	for _, status := range []string{"confirmed", "approved"} {
		t.Run(status, func(t *testing.T) {
			e := setupMergeEnv(t)
			createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
			createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)
			id := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält", "Kök")
			e.submit(t, id)
			e.exec(t, `UPDATE bookings SET status = $1 WHERE id = $2`, status, id)
			item := getBookingItems(t, e.leader, id)[0]["id"].(string)
			setItemPickup(t, e.leader, id, item, "picked_up")

			postBooking(t, e.leader, "/api/v1/bookings/"+id+"/submit", nil, http.StatusBadRequest)
			if got := e.status(t, id); got != "picked_up" {
				t.Errorf("expected picked_up, got %s", got)
			}

			code, body := doJSON(t, e.leader, "DELETE", "/api/v1/bookings/"+id+"/items/"+item, nil)
			wantStatus(t, code, http.StatusNoContent, body)
			if got := e.status(t, id); got != status {
				t.Errorf("expected %s, got %s", status, got)
			}
			if events := eventsOfType(t, e.leader, id, "pickup_started"); len(events) != 0 {
				t.Errorf("the pickup start must be removed: %+v", events)
			}
		})
	}
}

func TestBookingMerge_FreshArchiveDeadline(t *testing.T) {
	for _, status := range []string{"draft", "rejected"} {
		t.Run(status, func(t *testing.T) {
			e := setupMergeEnv(t)
			createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
			createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)
			e.exec(t, `UPDATE group_settings SET draft_archive_days = 3, rejected_archive_days = 7 WHERE group_id = '766'`)
			target := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
			source := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Kök")
			e.exec(t, `UPDATE bookings SET status = $1, created_at = now() - interval '30 days' WHERE id = $2`, status, target)
			merge(t, e.leader, target, source, http.StatusOK)

			if _, err := handler.ArchiveExpiredBookings(context.Background(), e.env.Pool, e.env.Queries); err != nil {
				t.Fatal(err)
			}
			if got := e.status(t, target); got != "draft" {
				t.Fatalf("expected the merged booking to stay a draft, got %s", got)
			}
			deadline, err := time.Parse(time.RFC3339, bookingDetail(t, e.leader, target)["archive_deadline"].(string))
			if err != nil || time.Until(deadline) < 71*time.Hour {
				t.Errorf("expected a deadline three days ahead, got %v (%v)", deadline, err)
			}

			// The fresh deadline runs out like any other.
			e.exec(t, `UPDATE booking_events SET created_at = now() - interval '4 days' WHERE booking_id = $1`, target)
			if _, err := handler.ArchiveExpiredBookings(context.Background(), e.env.Pool, e.env.Queries); err != nil {
				t.Fatal(err)
			}
			if got := e.status(t, target); got != "cancelled" {
				t.Errorf("expected cancelled, got %s", got)
			}
		})
	}
}

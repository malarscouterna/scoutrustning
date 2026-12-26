package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// endBooking moves the booking's dates into the past.
func endBooking(t *testing.T, env *testutil.TestEnv, id string) {
	t.Helper()
	if _, err := env.Pool.Exec(context.Background(),
		"UPDATE bookings SET start_date = CURRENT_DATE - 9, end_date = CURRENT_DATE - 5 WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
}

func canCloseBooking(t *testing.T, client *testutil.TestClient, id string) bool {
	t.Helper()
	return bookingDetail(t, client, id)["can_close"].(bool)
}

func closeBooking(t *testing.T, client *testutil.TestClient, id, outcome string, want int) {
	t.Helper()
	postBooking(t, client, "/api/v1/bookings/"+id+"/close", map[string]any{"outcome": outcome}, want)
}

// pickupEvents counts the articles' dated pickup and return history.
func pickupEvents(t *testing.T, env *testutil.TestEnv) int {
	t.Helper()
	var n int
	if err := env.Pool.QueryRow(context.Background(),
		"SELECT count(*) FROM article_events WHERE event_type IN ('picked_up', 'returned')").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCloseBooking_NeverPickedUp(t *testing.T) {
	env, leader := setupFinishPickupEnv(t)
	id := confirmedToday(t, leader, "Stormkök", 2)

	if canCloseBooking(t, leader, id) {
		t.Error("a booking that has not ended cannot be closed")
	}
	closeBooking(t, leader, id, "never_picked_up", http.StatusBadRequest)

	endBooking(t, env, id)
	if !canCloseBooking(t, leader, id) {
		t.Fatal("expected an ended booking to be closable")
	}
	closeBooking(t, leader, id, "something_else", http.StatusBadRequest)
	closeBooking(t, env.ClientAs("leader-flaskpost"), id, "never_picked_up", http.StatusForbidden)
	closeBooking(t, leader, id, "never_picked_up", http.StatusOK)

	if got := getBookingStatus(t, leader, id); got != "cancelled" {
		t.Errorf("expected cancelled, got %s", got)
	}
	assertMessageContains(t, oneEvent(t, leader, id, "cancelled"), "i efterhand")
	if n := pickupEvents(t, env); n != 0 {
		t.Errorf("expected no article pickup history, got %d", n)
	}
	closeBooking(t, leader, id, "never_picked_up", http.StatusBadRequest)
}

func TestCloseBooking_ReturnedUnrecordedByManager(t *testing.T) {
	env, leader := setupFinishPickupEnv(t)
	manager := env.ClientAs("manager-equipment")
	id := confirmedToday(t, leader, "Stormkök", 2)
	endBooking(t, env, id)

	closeBooking(t, manager, id, "returned_unrecorded", http.StatusOK)

	if got := getBookingStatus(t, leader, id); got != "returned" {
		t.Errorf("expected returned, got %s", got)
	}
	for _, item := range getBookingItems(t, leader, id) {
		if item["pickup_status"] != "picked_up" || item["return_status"] != "returned_ok" {
			t.Errorf("unexpected item statuses: %v / %v", item["pickup_status"], item["return_status"])
		}
	}
	event := oneEvent(t, leader, id, "return_finished")
	assertMessageContains(t, event, "i efterhand")
	if event["actor_id"] == bookingDetail(t, leader, id)["booking"].(map[string]any)["created_by"] {
		t.Error("expected the manager as the one who closed it")
	}
	if n := pickupEvents(t, env); n != 0 {
		t.Errorf("expected no article pickup history, got %d", n)
	}
}

// Bookings left picked_up with nothing ticked can be closed at any time.
func TestCloseBooking_StuckPickedUp(t *testing.T) {
	env, leader := setupFinishPickupEnv(t)
	id := confirmedToday(t, leader, "Stormkök", 1)
	if _, err := env.Pool.Exec(context.Background(), "UPDATE bookings SET status = 'picked_up' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if !canCloseBooking(t, leader, id) {
		t.Fatal("expected a stuck booking to be closable")
	}

	tickFirstItem(t, leader, id)
	if canCloseBooking(t, leader, id) {
		t.Error("a booking with a collected item cannot be closed")
	}
	closeBooking(t, leader, id, "never_picked_up", http.StatusBadRequest)

	setItemPickup(t, leader, id, getBookingItems(t, leader, id)[0]["id"].(string), "")
	if got := getBookingStatus(t, leader, id); got != "confirmed" {
		t.Errorf("expected a stuck booking to become confirmed, got %s", got)
	}
}

// An edit share can register a return, but not do what amounts to cancelling.
func TestCloseBooking_EditShare(t *testing.T) {
	env, leader := setupFinishPickupEnv(t)
	editor := env.ClientAs("leader-flaskpost")
	ensureUser(t, editor)
	id := confirmedToday(t, leader, "Stormkök", 2)
	addShare(t, leader, id, map[string]any{"user_id": "3000006", "permission": "edit"})
	endBooking(t, env, id)

	closeBooking(t, editor, id, "never_picked_up", http.StatusForbidden)
	if got := getBookingStatus(t, leader, id); got != "confirmed" {
		t.Fatalf("expected confirmed, got %s", got)
	}
	closeBooking(t, editor, id, "returned_unrecorded", http.StatusOK)
}

func TestCollectAll(t *testing.T) {
	env, leader := setupFinishPickupEnv(t)
	collect := "/collect-all"

	t.Run("during the booking", func(t *testing.T) {
		id := confirmedToday(t, leader, "Stormkök", 2)
		postBooking(t, env.ClientAs("leader-flaskpost"), "/api/v1/bookings/"+id+collect, nil, http.StatusForbidden)
		postBooking(t, leader, "/api/v1/bookings/"+id+collect, nil, http.StatusOK)
		if got := getBookingStatus(t, leader, id); got != "picked_up" {
			t.Errorf("expected picked_up, got %s", got)
		}
		oneEvent(t, leader, id, "pickup_started")
		if n := pickupEvents(t, env); n != 2 {
			t.Errorf("expected 2 article pickups, got %d", n)
		}
		for _, item := range getBookingItems(t, leader, id) {
			setItemReturn(t, leader, id, item["id"].(string), "returned_ok", http.StatusOK)
		}
		postBooking(t, leader, "/api/v1/bookings/"+id+"/return", nil, http.StatusOK)
		postBooking(t, leader, "/api/v1/bookings/"+id+collect, nil, http.StatusBadRequest)
	})

	t.Run("after the booking ended", func(t *testing.T) {
		id := confirmedToday(t, leader, "Stormkök", 2)
		endBooking(t, env, id)
		before := pickupEvents(t, env)
		postBooking(t, leader, "/api/v1/bookings/"+id+collect, nil, http.StatusOK)
		assertMessageContains(t, oneEvent(t, leader, id, "pickup_started"), "i efterhand")
		if n := pickupEvents(t, env); n != before {
			t.Errorf("expected no new article pickup history, got %d", n-before)
		}
	})
}

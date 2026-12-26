package tests

import (
	"net/http"
	"testing"
	"time"

	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// confirmedToday creates a confirmed booking of count units for the leader's
// team, starting today.
func confirmedToday(t *testing.T, leader *testutil.TestClient, product string, count int) string {
	t.Helper()
	today := time.Now().Format("2006-01-02")
	id := createBookingWithDates(t, leader, getTeamID(t, leader, "Yggdrasil"), today, today)
	postBooking(t, leader, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": product, "quantity": count}, http.StatusCreated)
	postBooking(t, leader, "/api/v1/bookings/"+id+"/submit", nil, http.StatusOK)
	return id
}

// tickFirstItem collects the booking's first item, which starts the pickup.
func tickFirstItem(t *testing.T, client *testutil.TestClient, bookingID string) {
	t.Helper()
	setItemPickup(t, client, bookingID, getBookingItems(t, client, bookingID)[0]["id"].(string), "picked_up")
}

// pickupStartBooking creates a confirmed booking of count tents for today.
func pickupStartBooking(t *testing.T, count int) (leader *testutil.TestClient, id string, items []map[string]any) {
	t.Helper()
	_, leader = setupFinishPickupEnv(t)
	id = confirmedToday(t, leader, "Stormkök", count)
	return leader, id, getBookingItems(t, leader, id)
}

func TestPickupStart_AddingBeforeTheFirstTickDoesNotReopen(t *testing.T) {
	leader, id, _ := pickupStartBooking(t, 1)

	code, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items?during_pickup=true",
		map[string]any{"commercial_name": "Stormkök", "quantity": 1})
	wantStatus(t, code, http.StatusCreated, body)
	if got := getBookingStatus(t, leader, id); got != "confirmed" {
		t.Fatalf("expected confirmed after adding from the pickup list, got %s", got)
	}

	items := getBookingItems(t, leader, id)
	code, body = doJSON(t, leader, "DELETE", "/api/v1/bookings/"+id+"/items/"+items[0]["id"].(string)+"?during_pickup=true", nil)
	wantStatus(t, code, http.StatusNoContent, body)
	if got := getBookingStatus(t, leader, id); got != "confirmed" {
		t.Fatalf("expected confirmed after removing from the pickup list, got %s", got)
	}

	// Without the flag an edit still returns the booking to draft.
	postBooking(t, leader, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Stormkök", "quantity": 1}, http.StatusCreated)
	if got := getBookingStatus(t, leader, id); got != "draft" {
		t.Fatalf("expected draft after an ordinary edit, got %s", got)
	}
}

func TestPickupStart_UntickRestoresReleasedItems(t *testing.T) {
	leader, id, items := pickupStartBooking(t, 2)
	first := items[0]["id"].(string)

	setItemPickup(t, leader, id, first, "picked_up")
	finishPickup(t, leader, id, http.StatusOK)
	setItemPickup(t, leader, id, first, "")

	if got := getBookingStatus(t, leader, id); got != "confirmed" {
		t.Fatalf("expected confirmed, got %s", got)
	}
	after := getBookingItems(t, leader, id)
	if len(after) != 2 {
		t.Fatalf("expected both items back, got %d", len(after))
	}
	for _, item := range after {
		if item["pickup_status"] != nil {
			t.Errorf("expected a cleared pickup status, got %v", item["pickup_status"])
		}
	}
}

func TestPickupStart_AddingApprovalItemsBeforeTheFirstTickReopens(t *testing.T) {
	env, leader := setupFinishPickupEnv(t)
	manager := env.ClientAs("manager-equipment")
	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "Kanot", "high", catID, locID)
	id := confirmedToday(t, leader, "Stormkök", 1)

	code, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items?during_pickup=true",
		map[string]any{"commercial_name": "Kanot", "quantity": 1})
	wantStatus(t, code, http.StatusCreated, body)
	if got := getBookingStatus(t, leader, id); got != "draft" {
		t.Fatalf("expected draft, got %s", got)
	}
	postBooking(t, leader, "/api/v1/bookings/"+id+"/submit", nil, http.StatusOK)
	if got := getBookingStatus(t, leader, id); got != "submitted" {
		t.Fatalf("expected submitted, got %s", got)
	}
}

package tests

import (
	"net/http"
	"testing"
)

func TestPickedUpBooking_RefusesEquipmentNeedingApproval(t *testing.T) {
	env, leader := setupFinishPickupEnv(t)
	manager := env.ClientAs("manager-equipment")
	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "Spade", "none", catID, locID)
	createApprovalArticle(t, manager, "Kniv", "low", catID, locID)
	createApprovalArticle(t, manager, "Kanot", "high", catID, locID)
	code, body := doJSON(t, manager, "GET", "/api/v1/articles", nil)
	wantStatus(t, code, http.StatusOK, body)
	articleIDs := map[string]string{}
	for _, a := range decodeList(t, body) {
		articleIDs[a["commercial_name"].(string)] = a["id"].(string)
	}

	id := confirmedToday(t, leader, "Stormkök", 1)
	tickFirstItem(t, leader, id)
	itemID := getBookingItems(t, leader, id)[0]["id"].(string)

	for _, product := range []string{"Kniv", "Kanot"} {
		for _, path := range []string{"/items", "/items?during_pickup=true"} {
			code, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+path,
				map[string]any{"commercial_name": product, "quantity": 1})
			wantStatus(t, code, http.StatusConflict, body)
			if got := decodeMap(t, body)["error"]; got != "pickup_add_requires_approval" {
				t.Errorf("unexpected error: %v", got)
			}
		}
		code, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items/"+itemID+"/swap",
			map[string]any{"new_article_id": articleIDs[product]})
		wantStatus(t, code, http.StatusConflict, body)
	}
	if n := len(getBookingItems(t, leader, id)); n != 1 {
		t.Fatalf("expected the booking unchanged, got %d items", n)
	}

	// Equipment needing no approval can still be added and swapped in.
	postBooking(t, leader, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Spade", "quantity": 1}, http.StatusCreated)
	createApprovalArticle(t, manager, "Lykta", "none", catID, locID)
	code, body = doJSON(t, manager, "GET", "/api/v1/articles", nil)
	wantStatus(t, code, http.StatusOK, body)
	for _, a := range decodeList(t, body) {
		if a["commercial_name"] == "Lykta" {
			code, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items/"+itemID+"/swap",
				map[string]any{"new_article_id": a["id"]})
			wantStatus(t, code, http.StatusOK, body)
		}
	}
}

// Swapping before the first tick would otherwise get around approval too.
func TestSwapBeforeFirstTick_RefusesStricterEquipment(t *testing.T) {
	env, leader := setupFinishPickupEnv(t)
	manager := env.ClientAs("manager-equipment")
	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "Kanot", "high", catID, locID)
	code, body := doJSON(t, manager, "GET", "/api/v1/articles", nil)
	wantStatus(t, code, http.StatusOK, body)
	var canoe string
	for _, a := range decodeList(t, body) {
		if a["commercial_name"] == "Kanot" {
			canoe = a["id"].(string)
		}
	}
	id := confirmedToday(t, leader, "Stormkök", 1)
	itemID := getBookingItems(t, leader, id)[0]["id"].(string)

	code, body = doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items/"+itemID+"/swap",
		map[string]any{"new_article_id": canoe})
	wantStatus(t, code, http.StatusConflict, body)
	if got := getBookingStatus(t, leader, id); got != "confirmed" {
		t.Errorf("expected confirmed, got %s", got)
	}
}

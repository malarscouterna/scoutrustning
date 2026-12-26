package tests

import (
	"net/http"
	"testing"
)

func TestPackageFlow_FromBooking(t *testing.T) {
	f := newPkgFixture(t)
	f.tents(t, 3)
	f.article(t, "Tält", "Tält i ladan", "Ladan")
	f.article(t, "", "Megafon", "Ladan")

	leader := f.env.ClientAs("leader-yggdrasil")
	rover := f.env.ClientAs("project-leader")
	teamID := getTeamID(t, leader, "Yggdrasil")
	bookingID := createBookingWithDates(t, leader, teamID, nextYear+"-06-01", nextYear+"-06-05")
	for _, add := range []map[string]any{
		{"commercial_name": "Tält", "location_name": "Kammaren", "quantity": 2},
		{"commercial_name": "Tält", "location_name": "Ladan", "quantity": 1},
		{"commercial_name": "Megafon", "quantity": 1},
	} {
		postBooking(t, leader, "/api/v1/bookings/"+bookingID+"/items", add, http.StatusCreated)
	}
	payload := map[string]any{
		"name": "Från bokning", "description": "Hajken", "tags": []any{"Vinter"},
		"visibility": "trusted", "from_booking_id": bookingID,
	}

	// A trusted user outside the booking may manage packages but not see it.
	status, body := doJSON(t, rover, "POST", "/api/v1/packages", payload)
	wantStatus(t, status, http.StatusForbidden, body)
	// The booker sees it but does not meet package_manage_role.
	status, body = doJSON(t, leader, "POST", "/api/v1/packages", payload)
	wantStatus(t, status, http.StatusForbidden, body)

	// Viewing through a share is enough.
	addShare(t, leader, bookingID, map[string]any{"user_id": "3000007", "permission": "view"})
	status, body = doJSON(t, rover, "POST", "/api/v1/packages", payload)
	wantStatus(t, status, http.StatusCreated, body)
	pkg := decodeMap(t, body)
	if pkg["name"] != "Från bokning" || pkg["description"] != "Hajken" || pkg["visibility"] != "trusted" {
		t.Errorf("unexpected package: %s", body)
	}
	got := map[string]float64{}
	for _, raw := range pkg["items"].([]any) {
		item := raw.(map[string]any)
		got[item["commercial_name"].(string)+"@"+item["location_name"].(string)] = item["quantity"].(float64)
	}
	expectLines(t, got, map[string]float64{"Tält@Kammaren": 2, "Tält@Ladan": 1, "Megafon@Ladan": 1})

	// Invalid requests.
	empty := createBookingWithDates(t, leader, teamID, nextYear+"-07-01", nextYear+"-07-05")
	for _, tc := range []struct {
		payload map[string]any
		status  int
		error   string
	}{
		{map[string]any{"name": "Tom", "from_booking_id": empty}, http.StatusBadRequest, "booking_has_no_items"},
		{map[string]any{"name": "X", "from_booking_id": "nope"}, http.StatusBadRequest, "invalid id"},
		{map[string]any{"name": "X", "from_booking_id": "00000000-0000-0000-0000-000000000001"}, http.StatusNotFound, "booking not found"},
		{map[string]any{"name": "X", "from_booking_id": bookingID, "items": []any{}}, http.StatusBadRequest, "invalid request body"},
		{map[string]any{"name": "", "from_booking_id": bookingID}, http.StatusBadRequest, "name_required"},
	} {
		status, body = doJSON(t, f.manager, "POST", "/api/v1/packages", tc.payload)
		wantStatus(t, status, tc.status, body)
		if decodeMap(t, body)["error"] != tc.error {
			t.Errorf("expected error %q: %s", tc.error, body)
		}
	}
}

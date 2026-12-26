package tests

import (
	"net/http"
	"testing"
)

// Each line reports what the booking already held of it.
func TestPackageFlow_ApplyWithItemsAlreadyInBooking(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Kanot", "Kanot 1", "Ladan")
	f.article(t, "Kanot", "Kanot 2", "Ladan")
	f.tents(t, 4)
	pkg := f.create(t, map[string]any{"name": "Paddling", "items": []any{
		f.line("Kanot", "Ladan", 2), f.line("Tält", "Kammaren", 3),
	}})

	leader := f.env.ClientAs("leader-yggdrasil")
	bookingID := createBookingWithDates(t, leader, getTeamID(t, leader, "Yggdrasil"), nextYear+"-06-01", nextYear+"-06-05")
	apply := func(extra map[string]any) map[string]any {
		t.Helper()
		payload := map[string]any{"package_id": pkg["id"]}
		for k, v := range extra {
			payload[k] = v
		}
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", payload)
		wantStatus(t, status, http.StatusOK, body)
		return decodeMap(t, body)
	}
	check := func(resp map[string]any, name string, requested, added, inBooking float64, reason string) {
		t.Helper()
		line := lineResult(t, resp, name)
		if line["requested"] != requested || line["added"] != added || line["in_booking"] != inBooking || line["reason"] != reason {
			t.Errorf("%s: unexpected line: %v", name, line)
		}
	}

	resp := apply(map[string]any{"lines": []any{f.line("Kanot", "Ladan", 2), f.line("Tält", "Kammaren", 1)}})
	check(resp, "Kanot", 2, 2, 0, "")
	check(resp, "Tält", 1, 1, 0, "")

	// Both canoes are the booking's own: the line says so, next to what was
	// added on top of the booking.
	resp = apply(map[string]any{"lines": []any{f.line("Kanot", "Ladan", 1), f.line("Tält", "Kammaren", 2)}})
	check(resp, "Kanot", 1, 0, 2, "insufficient_availability")
	check(resp, "Tält", 2, 2, 1, "")

	// Nothing but the missing third tent is asked for; the canoes are covered.
	resp = apply(map[string]any{"missing_only": true})
	if len(resp["items"].([]any)) != 0 {
		t.Errorf("expected no lines, got %v", resp["items"])
	}

	// Units held by someone else are unavailable, not already in the booking.
	other := f.env.ClientAs("leader-flaskpost")
	ensureUser(t, other)
	otherID := createBookingWithDates(t, other, getTeamID(t, other, "Flaskpostorné"), nextYear+"-06-01", nextYear+"-06-05")
	status, body := doJSON(t, other, "POST", "/api/v1/bookings/"+otherID+"/apply-package", map[string]any{"package_id": pkg["id"]})
	wantStatus(t, status, http.StatusOK, body)
	check(decodeMap(t, body), "Kanot", 2, 0, 0, "insufficient_availability")
}

// Availability groups carry the name booking items and add requests use.
func TestAvailabilityNamesArticlesWithoutProductName(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "", "Stora grytan", "Ladan")
	leader := f.env.ClientAs("leader-yggdrasil")
	status, body := doJSON(t, leader, "GET", "/api/v1/articles/availability?start_date="+nextYear+"-06-01&end_date="+nextYear+"-06-05", nil)
	wantStatus(t, status, http.StatusOK, body)
	for _, g := range decodeList(t, body) {
		if g["commercial_name"] == "Stora grytan" {
			return
		}
	}
	t.Errorf("expected a group named after the article, got %s", body)
}

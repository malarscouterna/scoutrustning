package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestPackageFlow_Compare(t *testing.T) {
	f := newPkgFixture(t)
	f.tents(t, 4)
	f.article(t, "Stormkök", "Stormkök 1", "Ladan")
	f.article(t, "Yxa", "Yxa 1", "Ladan")
	f.article(t, "Yxa", "Yxa 2", "Ladan")
	f.article(t, "Lykta", "Lykta 1", "Ladan")

	leader := f.env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")
	bookingID := createBookingWithDates(t, leader, teamID, nextYear+"-06-01", nextYear+"-06-05")
	bookingPath := "/api/v1/bookings/" + bookingID
	for _, add := range []map[string]any{
		{"commercial_name": "Tält", "quantity": 1},
		{"commercial_name": "Yxa", "quantity": 2},
		{"commercial_name": "Lykta", "quantity": 1},
	} {
		postBooking(t, leader, bookingPath+"/items", add, http.StatusCreated)
	}
	pkg := f.create(t, map[string]any{"name": "Hajk", "items": []any{
		f.line("Tält", "Kammaren", 3), f.line("Stormkök", "Ladan", 2), f.line("Yxa", "Ladan", 1),
	}})
	pkgID := pkg["id"].(string)
	compareURL := bookingPath + "/compare-package?package_id=" + pkgID

	compare := func() string {
		t.Helper()
		status, body := doJSON(t, leader, "GET", compareURL, nil)
		wantStatus(t, status, http.StatusOK, body)
		resp := decodeMap(t, body)
		var out []string
		for _, kind := range []string{"missing", "extra", "differing"} {
			for _, raw := range resp[kind].([]any) {
				l := raw.(map[string]any)
				out = append(out, fmt.Sprintf("%s %s %v/%v", kind, l["commercial_name"], l["booked"], l["in_package"]))
			}
		}
		return strings.Join(append(out, fmt.Sprintf("matching %v", resp["matching"])), "; ")
	}
	want := "missing Stormkök 0/2; extra Lykta 1/0; differing Tält 1/3; differing Yxa 2/1; matching 0"
	if got := compare(); got != want {
		t.Errorf("compare:\n%s\nwant:\n%s", got, want)
	}

	add := func(extra map[string]any) map[string]any {
		t.Helper()
		payload := map[string]any{"package_id": pkgID, "missing_only": true}
		for k, v := range extra {
			payload[k] = v
		}
		status, body := doJSON(t, leader, "POST", bookingPath+"/apply-package", payload)
		wantStatus(t, status, http.StatusOK, body)
		return decodeMap(t, body)
	}

	// One line: only the shortfall is added.
	resp := add(map[string]any{"commercial_name": "Tält", "location_id": f.locs["Kammaren"]})
	if resp["added"].(float64) != 2 || len(resp["items"].([]any)) != 1 {
		t.Errorf("unexpected result: %+v", resp)
	}
	// Everything else missing: one of two stoves is all there is.
	resp = add(nil)
	if resp["added"].(float64) != 1 || lineResult(t, resp, "Stormkök")["reason"] != "insufficient_availability" {
		t.Errorf("unexpected result: %+v", resp)
	}
	// Nothing is added twice, and surplus and extra items are left alone.
	if resp = add(map[string]any{"commercial_name": "Tält", "location_id": f.locs["Kammaren"]}); resp["added"].(float64) != 0 {
		t.Errorf("expected nothing to add: %+v", resp)
	}
	want = "extra Lykta 1/0; differing Stormkök 1/2; differing Yxa 2/1; matching 1"
	if got := compare(); got != want {
		t.Errorf("compare:\n%s\nwant:\n%s", got, want)
	}

	status, body := doJSON(t, leader, "POST", bookingPath+"/apply-package",
		map[string]any{"package_id": pkgID, "missing_only": true, "commercial_name": "Tält"})
	wantStatus(t, status, http.StatusBadRequest, body)

	// A view share may compare but not add.
	other := f.env.ClientAs("leader-flaskpost")
	status, body = doJSON(t, other, "GET", compareURL, nil)
	wantStatus(t, status, http.StatusForbidden, body)
	addShare(t, leader, bookingID, map[string]any{"user_id": "3000006", "permission": "view"})
	status, body = doJSON(t, other, "GET", compareURL, nil)
	wantStatus(t, status, http.StatusOK, body)
	status, body = doJSON(t, other, "POST", bookingPath+"/apply-package", map[string]any{"package_id": pkgID, "missing_only": true})
	wantStatus(t, status, http.StatusForbidden, body)

	// Hidden, archived and unknown packages.
	hidden := f.create(t, map[string]any{"name": "Hemligt", "visibility": "manager"})["id"].(string)
	status, body = doJSON(t, leader, "GET", bookingPath+"/compare-package?package_id="+hidden, nil)
	wantStatus(t, status, http.StatusNotFound, body)
	status, body = doJSON(t, leader, "GET", bookingPath+"/compare-package", nil)
	wantStatus(t, status, http.StatusBadRequest, body)
	if _, err := f.env.Pool.Exec(context.Background(), `UPDATE packages SET archived = true WHERE id = $1`, pkgID); err != nil {
		t.Fatal(err)
	}
	status, body = doJSON(t, leader, "GET", compareURL, nil)
	wantStatus(t, status, http.StatusConflict, body)
}

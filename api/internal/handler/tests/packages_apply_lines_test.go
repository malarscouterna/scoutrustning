package tests

import (
	"net/http"
	"testing"
)

func TestPackageFlow_ApplyChosenLines(t *testing.T) {
	f := newPkgFixture(t)
	f.tents(t, 4)
	f.article(t, "Stormkök", "Stormkök 1", "Ladan")
	f.article(t, "Yxa", "Yxa 1", "Ladan")
	f.articleWithApproval(t, "Kanot", "Kanot 1", "Ladan", "high")
	pkg := f.create(t, map[string]any{"name": "Hajk", "items": []any{
		f.line("Tält", "Kammaren", 2), f.line("Stormkök", "Ladan", 1), f.line("Yxa", "Ladan", 1), f.line("Kanot", "Ladan", 1),
	}})

	leader := f.env.ClientAs("leader-yggdrasil")
	bookingID := createBookingWithDates(t, leader, getTeamID(t, leader, "Yggdrasil"), nextYear+"-06-01", nextYear+"-06-05")
	path := "/api/v1/bookings/" + bookingID + "/apply-package"
	apply := func(extra map[string]any) (int, []byte) {
		t.Helper()
		payload := map[string]any{"package_id": pkg["id"]}
		for k, v := range extra {
			payload[k] = v
		}
		return doJSON(t, leader, "POST", path, payload)
	}
	tents := func(qty int) map[string]any { return f.line("Tält", "Kammaren", qty) }

	t.Run("invalid selections add nothing", func(t *testing.T) {
		for name, extra := range map[string]map[string]any{
			"empty":             {"lines": []any{}},
			"zero quantity":     {"lines": []any{tents(0)}},
			"negative quantity": {"lines": []any{tents(-1)}},
			"too many":          {"lines": []any{tents(1000)}},
			"repeated line":     {"lines": []any{tents(1), tents(1)}},
			"no name":           {"lines": []any{f.line("", "Kammaren", 1)}},
			"bad location":      {"lines": []any{map[string]any{"commercial_name": "Tält", "location_id": "x", "quantity": 1}}},
			"with missing_only": {"lines": []any{tents(1)}, "missing_only": true},
			"with one line":     {"lines": []any{tents(1)}, "commercial_name": "Tält", "location_id": f.locs["Kammaren"]},
		} {
			status, body := apply(extra)
			if status != http.StatusBadRequest {
				t.Errorf("%s: expected 400, got %d %s", name, status, body)
			}
		}
		// A line that is not in the package, also next to one that is.
		status, body := apply(map[string]any{"lines": []any{tents(1), f.line("Tält", "Ladan", 1)}})
		wantStatus(t, status, http.StatusConflict, body)
		if decodeMap(t, body)["error"] != "package_line_gone" {
			t.Errorf("unexpected error: %s", body)
		}
		if counts := bookingItemCountsByName(t, leader, bookingID); len(counts) != 0 {
			t.Errorf("expected an empty booking, got %v", counts)
		}
	})

	t.Run("only the chosen lines are added, with more than the package holds", func(t *testing.T) {
		status, body := apply(map[string]any{"lines": []any{tents(3), f.line("Yxa", "Ladan", 1)}})
		wantStatus(t, status, http.StatusOK, body)
		resp := decodeMap(t, body)
		if resp["added"] != float64(4) || len(resp["items"].([]any)) != 2 {
			t.Errorf("unexpected response: %s", body)
		}
		counts := bookingItemCountsByName(t, leader, bookingID)
		if counts["Tält"] != 3 || counts["Yxa"] != 1 || len(counts) != 2 {
			t.Errorf("unexpected items: %v", counts)
		}
	})

	t.Run("availability limits a chosen quantity", func(t *testing.T) {
		status, body := apply(map[string]any{"lines": []any{tents(3)}})
		wantStatus(t, status, http.StatusOK, body)
		line := lineResult(t, decodeMap(t, body), "Tält")
		if line["requested"] != float64(3) || line["added"] != float64(1) || line["reason"] != "insufficient_availability" {
			t.Errorf("unexpected line: %v", line)
		}
	})

	t.Run("approval rules hold for chosen lines on a picked-up booking", func(t *testing.T) {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/submit", nil)
		wantStatus(t, status, http.StatusOK, body)
		items := bookingDetail(t, leader, bookingID)["items"].([]any)
		itemID := items[0].(map[string]any)["id"].(string)
		status, body = doJSON(t, leader, "PUT", "/api/v1/bookings/"+bookingID+"/items/"+itemID+"/pickup", map[string]any{"pickup_status": "picked_up"})
		wantStatus(t, status, http.StatusOK, body)

		status, body = apply(map[string]any{"lines": []any{f.line("Kanot", "Ladan", 1)}})
		wantStatus(t, status, http.StatusOK, body)
		line := lineResult(t, decodeMap(t, body), "Kanot")
		if line["added"] != float64(0) || line["reason"] != "requires_approval" {
			t.Errorf("unexpected line: %v", line)
		}
	})
}

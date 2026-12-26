package tests

import (
	"net/http"
	"strings"
	"testing"
)

func TestBookingDateLimits(t *testing.T) {
	manager, leader := setupBookingEditEnv(t)
	teamID := getTeamID(t, leader, "Yggdrasil")

	today := stockholmNow()
	day := func(years, days int) string { return today.AddDate(years, 0, days).Format("2006-01-02") }

	create := func(start, end string) map[string]any {
		return map[string]any{"start_date": start, "end_date": end, "used_by_team_id": teamID, "title": "Hajk"}
	}
	expect := func(t *testing.T, wantStatus int, wantError string, status int, body []byte) {
		t.Helper()
		if status != wantStatus || !strings.Contains(string(body), wantError) {
			t.Errorf("expected %d %s, got %d %s", wantStatus, wantError, status, body)
		}
	}

	t.Run("create", func(t *testing.T) {
		for _, c := range []struct {
			name, start, end, wantError string
			asManager                   bool
		}{
			{name: "starting today", start: day(0, 0), end: day(0, 2)},
			{name: "starting yesterday", start: day(0, -1), end: day(0, 2), wantError: "start_date_in_past"},
			{name: "manager records a past booking", start: day(0, -20), end: day(0, -18), asManager: true},
			{name: "three years ahead", start: day(3, 0), end: day(3, 0)},
			{name: "end beyond the limit", start: day(0, 1), end: day(3, 1), wantError: "date_too_distant"},
			{name: "manager beyond the limit", start: day(3, 1), end: day(3, 2), asManager: true, wantError: "date_too_distant"},
			{name: "manager with a mistyped year", start: day(-4, 0), end: day(0, 1), asManager: true, wantError: "date_too_distant"},
		} {
			t.Run(c.name, func(t *testing.T) {
				client := leader
				if c.asManager {
					client = manager
				}
				status, body := doJSON(t, client, "POST", "/api/v1/bookings", create(c.start, c.end))
				want := http.StatusCreated
				if c.wantError != "" {
					want = http.StatusBadRequest
				}
				expect(t, want, c.wantError, status, body)
			})
		}
	})

	t.Run("an ongoing booking stays editable", func(t *testing.T) {
		path := "/api/v1/bookings/" + createBookingWithDates(t, manager, teamID, day(0, -5), day(0, 5))

		// The edit form resends the unchanged start date on every save.
		status, body := doJSON(t, leader, "PUT", path, map[string]any{"start_date": day(0, -5), "end_date": day(0, 6), "title": "Förlängd"})
		expect(t, http.StatusOK, "", status, body)

		status, body = doJSON(t, leader, "PUT", path, map[string]any{"start_date": day(0, -6)})
		expect(t, http.StatusBadRequest, "start_date_in_past", status, body)

		status, body = doJSON(t, manager, "PUT", path, map[string]any{"start_date": day(0, -6)})
		expect(t, http.StatusOK, "", status, body)

		status, body = doJSON(t, leader, "PUT", path, map[string]any{"start_date": day(0, 0)})
		expect(t, http.StatusOK, "", status, body)
	})

	t.Run("update", func(t *testing.T) {
		path := "/api/v1/bookings/" + createBookingWithDates(t, leader, teamID, day(0, 10), day(0, 12))

		status, body := doJSON(t, leader, "PUT", path, map[string]any{"start_date": day(0, -1)})
		expect(t, http.StatusBadRequest, "start_date_in_past", status, body)

		for _, client := range []string{"leader", "manager"} {
			c := leader
			if client == "manager" {
				c = manager
			}
			status, body = doJSON(t, c, "PUT", path, map[string]any{"end_date": day(3, 1)})
			expect(t, http.StatusBadRequest, "date_too_distant", status, body)
		}
	})

	t.Run("copy", func(t *testing.T) {
		path := "/api/v1/bookings/" + createBookingWithDates(t, leader, teamID, day(0, 20), day(0, 22)) + "/copy"

		status, body := doJSON(t, leader, "POST", path, map[string]any{"start_date": day(0, -3), "end_date": day(0, 1)})
		expect(t, http.StatusBadRequest, "start_date_in_past", status, body)

		status, body = doJSON(t, manager, "POST", path, map[string]any{"start_date": day(4, 0), "end_date": day(4, 1)})
		expect(t, http.StatusBadRequest, "date_too_distant", status, body)

		status, body = doJSON(t, manager, "POST", path, map[string]any{"start_date": day(0, -3), "end_date": day(0, 1)})
		expect(t, http.StatusCreated, "", status, body)

		status, body = doJSON(t, leader, "POST", path, nil)
		expect(t, http.StatusCreated, "", status, body)
	})
}

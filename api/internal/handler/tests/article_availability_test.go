package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
)

// A draft reservation must make an article unavailable in the browse list,
// even though current_booking_* (display metadata) only covers
// confirmed/approved/picked_up bookings.
func TestArticleListAvailabilityIncludesDraftReservations(t *testing.T) {
	_, leader := setupBookingEditEnv(t)

	now := stockholmNow()
	today := now.Format("2006-01-02")
	// A range around today so the test is stable across time zones and
	// the midnight boundary; the explicit date= below pins the query's as-of date.
	startDate := today
	endDate := now.AddDate(0, 0, 2).Format("2006-01-02")

	// POST /bookings creates a draft by default.
	bookingBody := map[string]any{
		"start_date":      startDate,
		"end_date":        endDate,
		"title":           "Utkast",
		"used_by_team_id": getTeamID(t, leader, "Yggdrasil"),
	}
	b, _ := json.Marshal(bookingBody)
	resp, err := leader.Post("/api/v1/bookings", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("create booking: %v", err)
	}
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("expected 201 creating booking, got %d: %s", resp.StatusCode, body)
	}
	var booking map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&booking); err != nil {
		resp.Body.Close()
		t.Fatalf("decode booking: %v", err)
	}
	resp.Body.Close()
	if booking["status"] != "draft" {
		t.Fatalf("expected draft booking, got %v", booking["status"])
	}
	bookingID := booking["id"].(string)

	itemBody := map[string]any{"commercial_name": "Stormkök", "quantity": 1}
	ib, _ := json.Marshal(itemBody)
	resp, err = leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(ib))
	if err != nil {
		t.Fatalf("add booking item: %v", err)
	}
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("expected 201 adding item, got %d: %s", resp.StatusCode, body)
	}
	resp.Body.Close()

	resp, err = leader.Get("/api/v1/articles?with_availability=true&date=" + today)
	if err != nil {
		t.Fatalf("list articles: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("expected 200 listing articles, got %d: %s", resp.StatusCode, body)
	}
	var articles []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&articles); err != nil {
		resp.Body.Close()
		t.Fatalf("decode articles: %v", err)
	}
	resp.Body.Close()

	// The list still returns every article; availability is expressed by the field.
	if len(articles) != 2 {
		t.Fatalf("expected both articles to remain in the list, got %d", len(articles))
	}

	available := 0
	var draftReserved map[string]any
	for _, article := range articles {
		if article["is_available_on"].(bool) {
			available++
		} else {
			draftReserved = article
		}
	}
	if available != 1 {
		t.Fatalf("expected 1 available article, got %d", available)
	}
	if draftReserved == nil {
		t.Fatal("expected one article to be unavailable due to the draft reservation")
	}

	// Display metadata is intentionally unchanged: a draft holder is not a
	// current_booking_* entry, only an availability blocker.
	if draftReserved["current_booking_id"] != nil {
		t.Errorf("expected no current_booking_id for a draft reservation, got %v", draftReserved["current_booking_id"])
	}
	if draftReserved["current_booking_status"] != "" {
		t.Errorf("expected empty current_booking_status for a draft reservation, got %v", draftReserved["current_booking_status"])
	}
}

// A rejected booking keeps its items reserved until the leader resubmits it or
// the rejected-booking auto-archive releases it. Availability must still count
// it as a reserving status, otherwise the same articles can be double-booked
// while the rejection waits for resubmission.
func TestRejectedBookingReservesItems(t *testing.T) {
	manager, leader := setupBookingEditEnv(t)

	startDate := nextYear + "-08-01"
	endDate := nextYear + "-08-05"

	availableStormkok := func(t *testing.T) int {
		t.Helper()
		q := url.Values{}
		q.Set("start_date", startDate)
		q.Set("end_date", endDate)
		q.Set("commercial_name", "Stormkök")
		resp, err := leader.Get("/api/v1/articles/availability/articles?" + q.Encode())
		if err != nil {
			t.Fatalf("list available articles: %v", err)
		}
		var articles []map[string]any
		body := expectStatus(t, resp, http.StatusOK)
		if err := json.Unmarshal(body, &articles); err != nil {
			t.Fatalf("decode available articles: %v", err)
		}
		return len(articles)
	}

	// Two Stormkök exist; a rejected booking must hold exactly one of them.
	bookingID, _ := createTeamBooking(t, leader, true, startDate, endDate, "Avvisad bokning")
	if got := getBookingStatus(t, leader, bookingID); got != "submitted" {
		t.Fatalf("expected submitted before rejection, got %s", got)
	}
	if got := availableStormkok(t); got != 1 {
		t.Fatalf("expected 1 Stormkök available while submitted, got %d", got)
	}

	b, _ := json.Marshal(map[string]any{"message": "Boka ett annat datum"})
	resp, err := manager.Post("/api/v1/bookings/"+bookingID+"/reject", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("reject booking: %v", err)
	}
	expectStatus(t, resp, http.StatusOK)
	if got := getBookingStatus(t, leader, bookingID); got != "rejected" {
		t.Fatalf("expected rejected, got %s", got)
	}

	// Still reserved for an overlapping range.
	if got := availableStormkok(t); got != 1 {
		t.Errorf("expected 1 Stormkök available while rejected, got %d", got)
	}

	// The enriched article list must mark the held article unavailable too.
	resp, err = leader.Get("/api/v1/articles?with_availability=true&date=" + nextYear + "-08-02")
	if err != nil {
		t.Fatalf("list articles with availability: %v", err)
	}
	body := expectStatus(t, resp, http.StatusOK)
	var articles []map[string]any
	if err := json.Unmarshal(body, &articles); err != nil {
		t.Fatalf("decode articles: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("expected both Stormkök articles in the list, got %d", len(articles))
	}
	unavailable := 0
	for _, article := range articles {
		if !article["is_available_on"].(bool) {
			unavailable++
		}
	}
	if unavailable != 1 {
		t.Errorf("expected exactly 1 article marked unavailable by the rejected booking, got %d", unavailable)
	}

	// Cancelling (or the auto-archive expiring) the rejected booking releases it.
	resp, err = leader.Post("/api/v1/bookings/"+bookingID+"/cancel", nil)
	if err != nil {
		t.Fatalf("cancel booking: %v", err)
	}
	expectStatus(t, resp, http.StatusOK)
	if got := availableStormkok(t); got != 2 {
		t.Errorf("expected 2 Stormkök available after cancelling the rejected booking, got %d", got)
	}

	// Guard against over-correction: a plain unsubmitted draft still reserves
	// its item (creating a booking and adding an item never auto-submits).
	draftBody, _ := json.Marshal(map[string]any{
		"start_date":      nextYear + "-09-01",
		"end_date":        nextYear + "-09-05",
		"title":           "Utkast",
		"used_by_team_id": getTeamID(t, leader, "Yggdrasil"),
	})
	resp, err = leader.Post("/api/v1/bookings", bytes.NewReader(draftBody))
	if err != nil {
		t.Fatalf("create draft booking: %v", err)
	}
	var draft map[string]any
	body = expectStatus(t, resp, http.StatusCreated)
	if err := json.Unmarshal(body, &draft); err != nil {
		t.Fatalf("decode draft booking: %v", err)
	}
	draftID := draft["id"].(string)
	itemBody, _ := json.Marshal(map[string]any{"commercial_name": "Stormkök", "quantity": 1})
	resp, err = leader.Post("/api/v1/bookings/"+draftID+"/items", bytes.NewReader(itemBody))
	if err != nil {
		t.Fatalf("add draft booking item: %v", err)
	}
	expectStatus(t, resp, http.StatusCreated)
	if got := getBookingStatus(t, leader, draftID); got != "draft" {
		t.Fatalf("expected draft, got %s", got)
	}
	resp, err = leader.Get("/api/v1/articles/availability/articles?start_date=" + nextYear + "-09-01&end_date=" + nextYear + "-09-05&commercial_name=" + url.QueryEscape("Stormkök"))
	if err != nil {
		t.Fatalf("list available articles: %v", err)
	}
	body = expectStatus(t, resp, http.StatusOK)
	if err := json.Unmarshal(body, &articles); err != nil {
		t.Fatalf("decode available articles: %v", err)
	}
	if len(articles) != 1 {
		t.Errorf("expected 1 Stormkök available while held by a draft, got %d", len(articles))
	}
}

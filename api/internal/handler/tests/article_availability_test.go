package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

// A draft reservation must make an article unavailable in the browse list,
// even though current_booking_* (display metadata) only covers
// confirmed/approved/picked_up bookings.
func TestArticleListAvailabilityIncludesDraftReservations(t *testing.T) {
	_, leader := setupBookingEditEnv(t)

	now := time.Now()
	today := now.Format("2006-01-02")
	// Generous range around today so the test is stable across time zones and
	// the midnight boundary; the explicit date= below pins the query's as-of date.
	startDate := now.AddDate(0, 0, -2).Format("2006-01-02")
	endDate := now.AddDate(0, 0, 2).Format("2006-01-02")

	// POST /bookings creates a draft by default.
	bookingBody := map[string]any{
		"start_date":      startDate,
		"end_date":        endDate,
		"title":           "Utkast",
		"used_by_team_id": getTeamID(t, leader, "Yggdrasil"),
	}
	b, _ := json.Marshal(bookingBody)
	resp, err := leader.Post("/api/v0/bookings", bytes.NewReader(b))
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
	resp, err = leader.Post("/api/v0/bookings/"+bookingID+"/items", bytes.NewReader(ib))
	if err != nil {
		t.Fatalf("add booking item: %v", err)
	}
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("expected 201 adding item, got %d: %s", resp.StatusCode, body)
	}
	resp.Body.Close()

	resp, err = leader.Get("/api/v0/articles?with_availability=true&date=" + today)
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

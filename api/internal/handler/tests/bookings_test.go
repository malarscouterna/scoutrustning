package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func TestBookingFlow_FullLifecycle(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	// Setup: get location and category, create some articles
	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()
	locID := locations[0]["id"].(string)

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	catID := categories[0]["id"].(string)

	// Create 3 Sibley tents
	for i := range 3 {
		body := map[string]any{
			"commercial_name":      "Sibley",
			"common_name":          "Sibley " + string(rune('1'+i)),
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": true,
		}
		b, _ := json.Marshal(body)
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()
	}

	var bookingID string

	t.Run("check availability", func(t *testing.T) {
		resp, err := leader.Get("/api/v1/articles/availability?start_date=" + nextYear + "-06-01&end_date=" + nextYear + "-06-05")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		var avail []map[string]any
		json.NewDecoder(resp.Body).Decode(&avail)

		found := false
		for _, a := range avail {
			if a["commercial_name"] == "Sibley" {
				if int(a["available_count"].(float64)) != 3 {
					t.Errorf("expected 3 Sibley available, got %v", a["available_count"])
				}
				found = true
			}
		}
		if !found {
			t.Error("Sibley not found in availability")
		}
	})

	t.Run("create draft booking", func(t *testing.T) {
		// Booked under the leader's own team - personal (no-team) bookings
		// always require approval regardless of article approval level.
		teamID := getTeamID(t, leader, "Yggdrasil")
		body := map[string]any{
			"start_date":      nextYear + "-06-01",
			"end_date":        nextYear + "-06-05",
			"title":           "Hajk med Yggdrasil",
			"used_by_team_id": teamID,
		}
		b, _ := json.Marshal(body)
		resp, err := leader.Post("/api/v1/bookings", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
		}

		var booking map[string]any
		json.NewDecoder(resp.Body).Decode(&booking)
		bookingID = booking["id"].(string)

		if booking["status"] != "draft" {
			t.Errorf("expected draft, got %v", booking["status"])
		}
	})

	t.Run("add 2 Sibley tents to booking", func(t *testing.T) {
		body := map[string]any{
			"commercial_name": "Sibley",
			"quantity":        2,
		}
		b, _ := json.Marshal(body)
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
		}

		var items []map[string]any
		json.NewDecoder(resp.Body).Decode(&items)
		if len(items) != 2 {
			t.Fatalf("expected 2 items added, got %d", len(items))
		}
	})

	t.Run("availability shows 1 Sibley remaining", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/articles/availability?start_date=" + nextYear + "-06-01&end_date=" + nextYear + "-06-05")
		defer resp.Body.Close()

		var avail []map[string]any
		json.NewDecoder(resp.Body).Decode(&avail)

		for _, a := range avail {
			if a["commercial_name"] == "Sibley" {
				if int(a["available_count"].(float64)) != 1 {
					t.Errorf("expected 1 Sibley available after booking 2, got %v", a["available_count"])
				}
			}
		}
	})

	t.Run("submit booking auto-confirms (no approval needed)", func(t *testing.T) {
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		var booking map[string]any
		json.NewDecoder(resp.Body).Decode(&booking)
		if booking["status"] != "confirmed" {
			t.Errorf("expected confirmed (no approval needed), got %v", booking["status"])
		}
	})

	t.Run("get booking shows items with article details", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/bookings/" + bookingID)
		defer resp.Body.Close()

		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)

		items := result["items"].([]any)
		if len(items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(items))
		}

		item := items[0].(map[string]any)
		if item["commercial_name"] == nil {
			t.Error("expected commercial_name on booking item")
		}
	})

	t.Run("get booking includes auto_approves", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/bookings/" + bookingID)
		defer resp.Body.Close()

		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)

		if _, ok := result["auto_approves"].(bool); !ok {
			t.Fatalf("expected auto_approves boolean field, got %v", result["auto_approves"])
		}
	})
}

func TestBookingFlow_ItemChangeEvents(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()
	locID := locations[0]["id"].(string)

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	catID := categories[0]["id"].(string)

	for _, name := range []string{"Stormkök 1", "Stormkök 2", "Stormkök 3"} {
		body := map[string]any{
			"commercial_name": "Stormkök", "common_name": name,
			"category_id": catID, "location_id": locID, "individually_tracked": true,
		}
		b, _ := json.Marshal(body)
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()
	}

	teamID := getTeamID(t, leader, "Yggdrasil")
	body := map[string]any{
		"start_date": nextYear + "-06-01", "end_date": nextYear + "-06-05", "used_by_team_id": teamID, "title": "Test booking",
	}
	b, _ := json.Marshal(body)
	resp, _ = leader.Post("/api/v1/bookings", bytes.NewReader(b))
	var booking map[string]any
	json.NewDecoder(resp.Body).Decode(&booking)
	resp.Body.Close()
	bookingID := booking["id"].(string)

	body = map[string]any{"commercial_name": "Stormkök", "quantity": 1}
	b, _ = json.Marshal(body)
	resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var items []map[string]any
	json.NewDecoder(resp.Body).Decode(&items)
	resp.Body.Close()
	itemID := items[0]["id"].(string)

	t.Run("adding an item before first submission logs a static pre-submission event", func(t *testing.T) {
		resp, err := leader.Get("/api/v1/bookings/" + bookingID + "/events")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var events []map[string]any
		json.NewDecoder(resp.Body).Decode(&events)

		found := false
		for _, e := range events {
			if e["event_type"] == "items_changed" && e["message"] == "Påbörjade bokning" {
				found = true
			}
		}
		if !found {
			t.Errorf("expected a static pre-submission items_changed event, got %+v", events)
		}
	})

	resp, err = leader.Delete("/api/v1/bookings/" + bookingID + "/items/" + itemID)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	t.Run("removing shortly after still merges into the same pre-submission event", func(t *testing.T) {
		// Same actor, same booking, within the merge window - collapses into
		// one thread entry rather than flooding it with one row per click.
		// The message stays static regardless of the running counts.
		resp, err := leader.Get("/api/v1/bookings/" + bookingID + "/events")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var events []map[string]any
		json.NewDecoder(resp.Body).Decode(&events)

		itemsChangedCount := 0
		var merged string
		for _, e := range events {
			if e["event_type"] != "items_changed" {
				continue
			}
			itemsChangedCount++
			merged = e["message"].(string)
		}
		if itemsChangedCount != 1 {
			t.Fatalf("expected exactly 1 merged items_changed event, got %d", itemsChangedCount)
		}
		if merged != "Påbörjade bokning" {
			t.Errorf("expected static pre-submission message, got %q", merged)
		}
	})

	// Re-add an item (needed to submit) and submit - once a booking has been
	// submitted at least once, later item changes switch to delta wording.
	body = map[string]any{"commercial_name": "Stormkök", "quantity": 1}
	b, _ = json.Marshal(body)
	resp, err = leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	resp, err = leader.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	t.Run("a change after the booking has been submitted once uses add/remove delta wording", func(t *testing.T) {
		body := map[string]any{"commercial_name": "Stormkök", "quantity": 1}
		b, _ := json.Marshal(body)
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		resp2, err := leader.Get("/api/v1/bookings/" + bookingID + "/events")
		if err != nil {
			t.Fatal(err)
		}
		defer resp2.Body.Close()
		var events []map[string]any
		json.NewDecoder(resp2.Body).Decode(&events)

		var latestMsg string
		itemsChangedCount := 0
		for _, e := range events {
			if e["event_type"] != "items_changed" {
				continue
			}
			itemsChangedCount++
			latestMsg = e["message"].(string)
		}
		if itemsChangedCount != 2 {
			t.Fatalf("expected a new second items_changed event after submission, got %d total", itemsChangedCount)
		}
		if latestMsg != "La till 1 föremål" {
			t.Errorf("expected delta wording for the post-submission change, got %q", latestMsg)
		}
	})

	body = map[string]any{"commercial_name": "Stormkök", "quantity": 1}
	b, _ = json.Marshal(body)
	resp, err = manager.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("manager add item: expected 201, got %d: %s", resp.StatusCode, body)
	}
	resp.Body.Close()

	t.Run("a different actor's change gets its own event, does not merge", func(t *testing.T) {
		resp, err := leader.Get("/api/v1/bookings/" + bookingID + "/events")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var events []map[string]any
		json.NewDecoder(resp.Body).Decode(&events)

		itemsChangedCount := 0
		for _, e := range events {
			if e["event_type"] == "items_changed" {
				itemsChangedCount++
			}
		}
		if itemsChangedCount != 3 {
			t.Errorf("expected a third, separate items_changed event for the manager's action, got %d total", itemsChangedCount)
		}
	})
}

func TestBookingFlow_NoDoubleBooking(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leaderA := env.ClientAs("leader-yggdrasil")
	leaderB := env.ClientAs("leader-flaskpost")

	// Setup: create 2 Sibley tents
	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()
	locID := locations[0]["id"].(string)

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	catID := categories[0]["id"].(string)

	for i := range 2 {
		body := map[string]any{
			"commercial_name":      "Sibley",
			"common_name":          "Sibley " + string(rune('1'+i)),
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": true,
		}
		b, _ := json.Marshal(body)
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()
	}

	// Leader A books 2 Sibley for June 5-8
	body := map[string]any{"start_date": nextYear + "-06-05", "end_date": nextYear + "-06-08", "title": "Test booking"}
	b, _ := json.Marshal(body)
	resp, _ = leaderA.Post("/api/v1/bookings", bytes.NewReader(b))
	var bookingA map[string]any
	json.NewDecoder(resp.Body).Decode(&bookingA)
	resp.Body.Close()

	b, _ = json.Marshal(map[string]any{"commercial_name": "Sibley", "quantity": 2})
	resp, _ = leaderA.Post("/api/v1/bookings/"+bookingA["id"].(string)+"/items", bytes.NewReader(b))
	resp.Body.Close()

	// Leader B tries to book 1 Sibley for overlapping dates
	body = map[string]any{"start_date": nextYear + "-06-07", "end_date": nextYear + "-06-10", "title": "Test booking"}
	b, _ = json.Marshal(body)
	resp, _ = leaderB.Post("/api/v1/bookings", bytes.NewReader(b))
	var bookingB map[string]any
	json.NewDecoder(resp.Body).Decode(&bookingB)
	resp.Body.Close()

	t.Run("leader B cannot book Sibley for overlapping dates", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"commercial_name": "Sibley", "quantity": 1})
		resp, err := leaderB.Post("/api/v1/bookings/"+bookingB["id"].(string)+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusConflict {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 409 conflict, got %d: %s", resp.StatusCode, body)
		}
	})

	t.Run("leader B can book Sibley for non-overlapping dates", func(t *testing.T) {
		body := map[string]any{"start_date": nextYear + "-06-10", "end_date": nextYear + "-06-12", "title": "Test booking"}
		b, _ := json.Marshal(body)
		resp, _ := leaderB.Post("/api/v1/bookings", bytes.NewReader(b))
		var bookingC map[string]any
		json.NewDecoder(resp.Body).Decode(&bookingC)
		resp.Body.Close()

		b, _ = json.Marshal(map[string]any{"commercial_name": "Sibley", "quantity": 1})
		resp, err := leaderB.Post("/api/v1/bookings/"+bookingC["id"].(string)+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
		}
	})
}

func TestBookingFlow_UpdateConfirmedBooking(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	// Setup: create 3 Sibley tents
	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()
	locID := locations[0]["id"].(string)

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	catID := categories[0]["id"].(string)

	for i := range 3 {
		body := map[string]any{
			"commercial_name":      "Sibley",
			"common_name":          "Sibley " + string(rune('1'+i)),
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": true,
		}
		b, _ := json.Marshal(body)
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()
	}

	// Create and confirm a booking with 2 Sibley
	b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-07-01", "end_date": nextYear + "-07-05", "title": "Test booking"})
	resp, _ = leader.Post("/api/v1/bookings", bytes.NewReader(b))
	var booking map[string]any
	json.NewDecoder(resp.Body).Decode(&booking)
	resp.Body.Close()
	bookingID := booking["id"].(string)

	b, _ = json.Marshal(map[string]any{"commercial_name": "Sibley", "quantity": 2})
	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
	resp.Body.Close()

	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
	resp.Body.Close()

	t.Run("update title on confirmed booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"title": "Updated title"})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		var updated map[string]any
		json.NewDecoder(resp.Body).Decode(&updated)
		if updated["title"] != "Updated title" {
			t.Errorf("expected updated title, got %v", updated["title"])
		}
	})

	t.Run("add item to confirmed booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"commercial_name": "Sibley", "quantity": 1})
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
		}
	})

	t.Run("booking now has 3 items", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/bookings/" + bookingID)
		defer resp.Body.Close()

		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)
		items := result["items"].([]any)
		if len(items) != 3 {
			t.Fatalf("expected 3 items, got %d", len(items))
		}
	})

	t.Run("change dates with no conflict keeps existing items assignable", func(t *testing.T) {
		// Move to a free date range - the booking's own 3 Sibley must not
		// be flagged as conflicting with themselves.
		b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-08-01", "end_date": nextYear + "-08-05"})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		resp2, _ := leader.Get("/api/v1/bookings/" + bookingID)
		defer resp2.Body.Close()
		var result map[string]any
		json.NewDecoder(resp2.Body).Decode(&result)
		items := result["items"].([]any)
		if len(items) != 3 {
			t.Fatalf("expected 3 items to remain, got %d", len(items))
		}
	})

	t.Run("change unit does not trigger availability check", func(t *testing.T) {
		// Moving a personal booking to a team the caller belongs to must not run
		// the item availability check (dates did not change). A booking can only
		// be reassigned to a team the caller is a member of.
		yggID := getTeamID(t, leader, "Yggdrasil")

		b, _ := json.Marshal(map[string]any{"used_by_team_id": yggID})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		var updated map[string]any
		json.NewDecoder(resp.Body).Decode(&updated)
		if updated["used_by_team_id"] != yggID {
			t.Errorf("expected used_by_team_id %v, got %v", yggID, updated["used_by_team_id"])
		}
	})

	t.Run("change dates fails when items not available", func(t *testing.T) {
		// Book all 3 Sibley for July 10-15 with another booking
		b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-07-10", "end_date": nextYear + "-07-15", "title": "Test booking"})
		resp, _ := manager.Post("/api/v1/bookings", bytes.NewReader(b))
		var otherBooking map[string]any
		json.NewDecoder(resp.Body).Decode(&otherBooking)
		resp.Body.Close()

		b, _ = json.Marshal(map[string]any{"commercial_name": "Sibley", "quantity": 3})
		resp, _ = manager.Post("/api/v1/bookings/"+otherBooking["id"].(string)+"/items", bytes.NewReader(b))
		resp.Body.Close()

		// Now try to move our booking to overlap with July 10-15
		b, _ = json.Marshal(map[string]any{"start_date": nextYear + "-07-10", "end_date": nextYear + "-07-15"})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusConflict {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 409, got %d: %s", resp.StatusCode, body)
		}

		// All 3 Sibley are unavailable simultaneously - the response must
		// report all of them, not just the first one found, so the frontend
		// can highlight every conflicting row in a single round trip.
		var body map[string]any
		json.NewDecoder(resp.Body).Decode(&body)
		if body["error"] != "articles_not_available_for_dates" {
			t.Errorf("expected plural error key, got %v", body["error"])
		}
		params, ok := body["params"].(map[string]any)
		if !ok {
			t.Fatalf("expected params object, got %v", body["params"])
		}
		if params["count"] != "3" {
			t.Errorf("expected count 3, got %v", params["count"])
		}
		ids := strings.Split(params["article_ids"].(string), ",")
		if len(ids) != 3 {
			t.Errorf("expected 3 article_ids, got %d: %v", len(ids), ids)
		}
	})
}

func TestBookingFlow_AccessControl(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
	})

	leaderYgg := env.ClientAs("leader-yggdrasil")
	leaderOrn := env.ClientAs("leader-flaskpost")

	// Create a personal booking (no unit)
	b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-08-01", "end_date": nextYear + "-08-05", "title": "Test booking"})
	resp, _ := leaderYgg.Post("/api/v1/bookings", bytes.NewReader(b))
	var booking map[string]any
	json.NewDecoder(resp.Body).Decode(&booking)
	resp.Body.Close()
	bookingID := booking["id"].(string)

	t.Run("creator can update own booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"title": "My booking"})
		resp, err := leaderYgg.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}
	})

	t.Run("other leader cannot update booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"title": "Hacked"})
		resp, err := leaderOrn.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", resp.StatusCode)
		}
	})

	t.Run("equipment manager can update any booking", func(t *testing.T) {
		manager := env.ClientAs("manager-equipment")
		b, _ := json.Marshal(map[string]any{"title": "Manager override"})
		resp, err := manager.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}
	})
}

func TestBookingFlow_CancelAndDeleteDraft(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
	})

	leader := env.ClientAs("leader-yggdrasil")

	t.Run("delete draft booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-09-01", "end_date": nextYear + "-09-03", "title": "Test booking"})
		resp, _ := leader.Post("/api/v1/bookings", bytes.NewReader(b))
		var booking map[string]any
		json.NewDecoder(resp.Body).Decode(&booking)
		resp.Body.Close()

		resp, err := leader.Post("/api/v1/bookings/"+booking["id"].(string)+"/cancel", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNoContent {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 204, got %d: %s", resp.StatusCode, body)
		}

		// Verify it's gone
		resp, _ = leader.Get("/api/v1/bookings/" + booking["id"].(string))
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 after delete, got %d", resp.StatusCode)
		}
	})

	t.Run("cancel confirmed booking", func(t *testing.T) {
		manager := env.ClientAs("manager-equipment")

		// Create an article so we can submit
		resp, _ := manager.Get("/api/v1/locations")
		var locations []map[string]any
		json.NewDecoder(resp.Body).Decode(&locations)
		resp.Body.Close()
		locID := locations[0]["id"].(string)

		resp, _ = manager.Get("/api/v1/categories")
		var categories []map[string]any
		json.NewDecoder(resp.Body).Decode(&categories)
		resp.Body.Close()
		catID := categories[0]["id"].(string)

		b, _ := json.Marshal(map[string]any{
			"commercial_name": "CancelTest", "common_name": "CancelTest 1",
			"category_id": catID, "location_id": locID, "individually_tracked": true,
		})
		resp, _ = manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()

		// Create, add item, submit
		b, _ = json.Marshal(map[string]any{"start_date": nextYear + "-09-10", "end_date": nextYear + "-09-12", "title": "Test booking"})
		resp, _ = leader.Post("/api/v1/bookings", bytes.NewReader(b))
		var booking map[string]any
		json.NewDecoder(resp.Body).Decode(&booking)
		resp.Body.Close()
		bookingID := booking["id"].(string)

		b, _ = json.Marshal(map[string]any{"commercial_name": "CancelTest", "quantity": 1})
		resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		resp.Body.Close()

		resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
		resp.Body.Close()

		// Cancel it
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/cancel", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		var cancelled map[string]any
		json.NewDecoder(resp.Body).Decode(&cancelled)
		if cancelled["status"] != "cancelled" {
			t.Errorf("expected cancelled, got %v", cancelled["status"])
		}
	})

	t.Run("cannot cancel picked_up booking", func(t *testing.T) {
		manager := env.ClientAs("manager-equipment")

		resp, _ := manager.Get("/api/v1/locations")
		var locations []map[string]any
		json.NewDecoder(resp.Body).Decode(&locations)
		resp.Body.Close()
		locID := locations[0]["id"].(string)

		resp, _ = manager.Get("/api/v1/categories")
		var categories []map[string]any
		json.NewDecoder(resp.Body).Decode(&categories)
		resp.Body.Close()
		catID := categories[0]["id"].(string)

		b, _ := json.Marshal(map[string]any{
			"commercial_name": "PickedUpCancelTest", "common_name": "PickedUpCancelTest 1",
			"category_id": catID, "location_id": locID, "individually_tracked": true,
		})
		resp, _ = manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()

		// Booked under the leader's own team - personal (no-team) bookings
		// always require approval regardless of article approval level, and
		// would never reach picked_up via a plain submit.
		teamID := getTeamID(t, leader, "Yggdrasil")
		b, _ = json.Marshal(map[string]any{"start_date": nextYear + "-09-20", "end_date": nextYear + "-09-22", "used_by_team_id": teamID, "title": "Test booking"})
		resp, _ = leader.Post("/api/v1/bookings", bytes.NewReader(b))
		var booking map[string]any
		json.NewDecoder(resp.Body).Decode(&booking)
		resp.Body.Close()
		bookingID := booking["id"].(string)

		b, _ = json.Marshal(map[string]any{"commercial_name": "PickedUpCancelTest", "quantity": 1})
		resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		resp.Body.Close()

		resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
		resp.Body.Close()

		tickFirstItem(t, leader, bookingID)

		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/cancel", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusBadRequest {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 400, got %d: %s", resp.StatusCode, body)
		}
	})
}

func TestBookingFlow_IncrementalAddNoDuplicates(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	// Setup: create 5 items of same type
	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()
	locID := locations[0]["id"].(string)

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	catID := categories[0]["id"].(string)

	for i := range 5 {
		b, _ := json.Marshal(map[string]any{
			"commercial_name":      "Handskar",
			"common_name":          "Handskar " + string(rune('1'+i)),
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": true,
		})
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()
	}

	// Create booking
	b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-10-01", "end_date": nextYear + "-10-03", "title": "Test booking"})
	resp, _ = leader.Post("/api/v1/bookings", bytes.NewReader(b))
	var booking map[string]any
	json.NewDecoder(resp.Body).Decode(&booking)
	resp.Body.Close()
	bookingID := booking["id"].(string)

	// Add 2, then 2 more, then 1 more — should get 5 unique articles
	for _, qty := range []int{2, 2, 1} {
		b, _ := json.Marshal(map[string]any{"commercial_name": "Handskar", "quantity": qty})
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
		}
		resp.Body.Close()
	}

	// Verify 5 unique items
	resp, _ = leader.Get("/api/v1/bookings/" + bookingID)
	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	resp.Body.Close()

	items := result["items"].([]any)
	if len(items) != 5 {
		t.Fatalf("expected 5 items, got %d", len(items))
	}

	// Verify all article IDs are unique
	seen := map[string]bool{}
	for _, item := range items {
		aid := item.(map[string]any)["article_id"].(string)
		if seen[aid] {
			t.Errorf("duplicate article_id: %s", aid)
		}
		seen[aid] = true
	}

	// Verify availability is now 0
	resp, _ = leader.Get("/api/v1/articles/availability?start_date=" + nextYear + "-10-01&end_date=" + nextYear + "-10-03")
	var avail []map[string]any
	json.NewDecoder(resp.Body).Decode(&avail)
	resp.Body.Close()

	for _, a := range avail {
		if a["commercial_name"] == "Handskar" {
			t.Errorf("expected Handskar to not appear in availability (0 left), but got %v", a["available_count"])
		}
	}

	// Adding 1 more should fail
	b, _ = json.Marshal(map[string]any{"commercial_name": "Handskar", "quantity": 1})
	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
	if resp.StatusCode != http.StatusConflict {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 409 when all booked, got %d: %s", resp.StatusCode, body)
	}
	resp.Body.Close()
}

func TestBookingFlow_LocationScopedAvailability(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	// Get seed location and category
	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()

	// Need two locations — seed has multiple
	if len(locations) < 2 {
		t.Skip("need at least 2 seed locations")
	}
	loc1ID := locations[0]["id"].(string)
	loc1Name := locations[0]["name"].(string)
	loc2ID := locations[1]["id"].(string)
	loc2Name := locations[1]["name"].(string)

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	catID := categories[0]["id"].(string)

	// Create 2 "Flaska" in location 1, 3 "Flaska" in location 2
	for i := range 2 {
		b, _ := json.Marshal(map[string]any{
			"commercial_name": "Flaska", "common_name": "Flaska L1-" + string(rune('1'+i)),
			"category_id": catID, "location_id": loc1ID, "individually_tracked": true,
		})
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()
	}
	for i := range 3 {
		b, _ := json.Marshal(map[string]any{
			"commercial_name": "Flaska", "common_name": "Flaska L2-" + string(rune('1'+i)),
			"category_id": catID, "location_id": loc2ID, "individually_tracked": true,
		})
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()
	}

	t.Run("availability shows two groups for same commercial_name", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/articles/availability?start_date=" + nextYear + "-11-01&end_date=" + nextYear + "-11-03")
		defer resp.Body.Close()

		var avail []map[string]any
		json.NewDecoder(resp.Body).Decode(&avail)

		flaskaGroups := 0
		for _, a := range avail {
			if a["commercial_name"] == "Flaska" {
				flaskaGroups++
				locName := a["location_name"].(string)
				count := int(a["available_count"].(float64))
				if locName == loc1Name && count != 2 {
					t.Errorf("expected 2 Flaska in %s, got %d", loc1Name, count)
				}
				if locName == loc2Name && count != 3 {
					t.Errorf("expected 3 Flaska in %s, got %d", loc2Name, count)
				}
			}
		}
		if flaskaGroups != 2 {
			t.Errorf("expected 2 Flaska groups (one per location), got %d", flaskaGroups)
		}
	})

	t.Run("booking from location 1 does not affect location 2 availability", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-11-01", "end_date": nextYear + "-11-03", "title": "Test booking"})
		resp, _ := leader.Post("/api/v1/bookings", bytes.NewReader(b))
		var booking map[string]any
		json.NewDecoder(resp.Body).Decode(&booking)
		resp.Body.Close()
		bookingID := booking["id"].(string)

		// Book 2 Flaska from location 1
		b, _ = json.Marshal(map[string]any{
			"commercial_name": "Flaska", "location_name": loc1Name, "quantity": 2,
		})
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		// Check availability — location 1 should have 0, location 2 still 3
		resp, _ = leader.Get("/api/v1/articles/availability?start_date=" + nextYear + "-11-01&end_date=" + nextYear + "-11-03")
		defer resp.Body.Close()

		var avail []map[string]any
		json.NewDecoder(resp.Body).Decode(&avail)

		for _, a := range avail {
			if a["commercial_name"] == "Flaska" {
				locName := a["location_name"].(string)
				count := int(a["available_count"].(float64))
				if locName == loc1Name {
					t.Errorf("expected Flaska in %s to not appear (0 available), but got %d", loc1Name, count)
				}
				if locName == loc2Name && count != 3 {
					t.Errorf("expected 3 Flaska in %s, got %d", loc2Name, count)
				}
			}
		}
	})
}

func TestBookingFlow_Copy(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	// Setup
	resp, _ := manager.Get("/api/v1/locations")
	var locations []map[string]any
	json.NewDecoder(resp.Body).Decode(&locations)
	resp.Body.Close()
	locID := locations[0]["id"].(string)

	resp, _ = manager.Get("/api/v1/categories")
	var categories []map[string]any
	json.NewDecoder(resp.Body).Decode(&categories)
	resp.Body.Close()
	catID := categories[0]["id"].(string)

	for i := range 3 {
		b, _ := json.Marshal(map[string]any{
			"commercial_name": "CopyTest", "common_name": "CopyTest " + string(rune('1'+i)),
			"category_id": catID, "location_id": locID, "individually_tracked": true,
		})
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		resp.Body.Close()
	}

	// Create booking with 2 items, submit, then cancel
	b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-12-01", "end_date": nextYear + "-12-03", "title": "Original"})
	resp, _ = leader.Post("/api/v1/bookings", bytes.NewReader(b))
	var booking map[string]any
	json.NewDecoder(resp.Body).Decode(&booking)
	resp.Body.Close()
	bookingID := booking["id"].(string)

	b, _ = json.Marshal(map[string]any{"commercial_name": "CopyTest", "quantity": 2})
	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
	resp.Body.Close()

	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
	resp.Body.Close()

	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/cancel", nil)
	resp.Body.Close()

	t.Run("copy cancelled booking creates new draft with same items", func(t *testing.T) {
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/copy", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
		}

		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)

		copied := int(result["items_copied"].(float64))
		if copied != 2 {
			t.Errorf("expected 2 items copied, got %d", copied)
		}

		newBooking := result["booking"].(map[string]any)
		if newBooking["status"] != "draft" {
			t.Errorf("expected draft, got %v", newBooking["status"])
		}
		if newBooking["title"] != "Original" {
			t.Errorf("expected title preserved, got %v", newBooking["title"])
		}

		// Verify the new booking has items
		newID := newBooking["id"].(string)
		resp2, _ := leader.Get("/api/v1/bookings/" + newID)
		var detail map[string]any
		json.NewDecoder(resp2.Body).Decode(&detail)
		resp2.Body.Close()

		items := detail["items"].([]any)
		if len(items) != 2 {
			t.Errorf("expected 2 items in copy, got %d", len(items))
		}
	})

	t.Run("copy then set new non-overlapping dates succeeds", func(t *testing.T) {
		resp, _ := leader.Post("/api/v1/bookings/"+bookingID+"/copy", nil)
		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		newID := result["booking"].(map[string]any)["id"].(string)

		b, _ := json.Marshal(map[string]any{
			"start_date": yearAfter + "-01-01", "end_date": yearAfter + "-01-03", "title": "Copy - new dates",
		})
		resp, err := leader.Put("/api/v1/bookings/"+newID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}
	})

	t.Run("copy then set dates overlapping the source's items conflicts", func(t *testing.T) {
		// Dates of its own, so that earlier copies hold none of the items.
		resp, _ := leader.Post("/api/v1/bookings/"+bookingID+"/copy", strings.NewReader(`{"start_date": "`+nextYear+`-01-10", "end_date": "`+nextYear+`-01-12"}`))
		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		newID := result["booking"].(map[string]any)["id"].(string)

		// Source items are held by another confirmed booking below (see next subtest setup);
		// here we exercise a straightforward conflict: submit+confirm a second booking with the
		// same items over a date range, then try to set the copy's dates to overlap it.
		b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-02-01", "end_date": nextYear + "-02-05", "title": "Holder"})
		resp, _ = leader.Post("/api/v1/bookings", bytes.NewReader(b))
		var holder map[string]any
		json.NewDecoder(resp.Body).Decode(&holder)
		resp.Body.Close()
		holderID := holder["id"].(string)

		b, _ = json.Marshal(map[string]any{"commercial_name": "CopyTest", "quantity": 2})
		resp, _ = leader.Post("/api/v1/bookings/"+holderID+"/items", bytes.NewReader(b))
		resp.Body.Close()
		resp, _ = leader.Post("/api/v1/bookings/"+holderID+"/submit", nil)
		resp.Body.Close()

		b, _ = json.Marshal(map[string]any{
			"start_date": nextYear + "-02-03", "end_date": nextYear + "-02-04", "title": "Copy - conflicting dates",
		})
		resp, err := leader.Put("/api/v1/bookings/"+newID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 409, got %d: %s", resp.StatusCode, body)
		}

		var errBody map[string]any
		json.NewDecoder(resp.Body).Decode(&errBody)
		if errBody["params"] == nil {
			t.Fatalf("expected params with conflicting article_ids, got %v", errBody)
		}
		params := errBody["params"].(map[string]any)
		if params["article_ids"] == nil || params["article_ids"] == "" {
			t.Errorf("expected non-empty article_ids, got %v", params["article_ids"])
		}
	})
}

func TestPersonalBookingAccess(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	perms := handler.NewPermissionCache(env.Queries)
	env.V1(func(r chi.Router) {
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")

	t.Run("book-level leader can create personal booking by default", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-10-01", "end_date": nextYear + "-10-03", "title": "Test booking"})
		resp, err := leader.Post("/api/v1/bookings", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
		}
	})

	t.Run("raising personal_booking_role blocks book-level leader", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"personal_booking_role": "trusted"})
		resp, _ := manager.Put("/api/v1/group-settings", bytes.NewReader(b))
		resp.Body.Close()

		b, _ = json.Marshal(map[string]any{"start_date": nextYear + "-10-05", "end_date": nextYear + "-10-07", "title": "Test booking"})
		resp, err := leader.Post("/api/v1/bookings", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 403, got %d: %s", resp.StatusCode, body)
		}
	})

	t.Run("manager can still create personal booking regardless of setting", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-10-10", "end_date": nextYear + "-10-12", "title": "Test booking"})
		resp, err := manager.Post("/api/v1/bookings", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 201, got %d: %s", resp.StatusCode, body)
		}
	})
}

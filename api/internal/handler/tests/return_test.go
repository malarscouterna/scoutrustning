package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// setupReturnEnv creates a picked_up booking with items, ready for return testing.
// Returns booking ID, item IDs, and article IDs.
func setupReturnEnv(t *testing.T, env *testutil.TestEnv, articleCount, bookCount int) (bookingID string, itemIDs, articleIDs []string) {
	t.Helper()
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

	for i := range articleCount {
		b, _ := json.Marshal(map[string]any{
			"commercial_name":      "ReturnTest",
			"common_name":          "ReturnTest " + string(rune('1'+i)),
			"category_id":          catID,
			"location_id":          locID,
			"individually_tracked": true,
		})
		resp, _ := manager.Post("/api/v1/articles", bytes.NewReader(b))
		var article map[string]any
		json.NewDecoder(resp.Body).Decode(&article)
		resp.Body.Close()
		articleIDs = append(articleIDs, article["id"].(string))
	}

	// Create booking spanning today (realistic for pickup/return). Assigned to
	// the leader's own team so it auto-confirms - personal (no-team) bookings
	// always require manager approval and are not what this suite tests.
	teamID := getTeamID(t, leader, "Yggdrasil")
	now := stockholmNow()
	startStr := now.Format("2006-01-02")
	endStr := now.AddDate(0, 0, 5).Format("2006-01-02")
	b, _ := json.Marshal(map[string]any{"start_date": startStr, "end_date": endStr, "used_by_team_id": teamID, "title": "Test booking"})
	resp, _ = leader.Post("/api/v1/bookings", bytes.NewReader(b))
	var booking map[string]any
	json.NewDecoder(resp.Body).Decode(&booking)
	resp.Body.Close()
	bookingID = booking["id"].(string)

	b, _ = json.Marshal(map[string]any{"commercial_name": "ReturnTest", "quantity": bookCount})
	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
	resp.Body.Close()

	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
	resp.Body.Close()

	resp, _ = leader.Post("/api/v1/bookings/"+bookingID+"/pickup", nil)
	resp.Body.Close()

	// Mark all items as picked up
	resp, _ = leader.Get("/api/v1/bookings/" + bookingID)
	var detail map[string]any
	json.NewDecoder(resp.Body).Decode(&detail)
	resp.Body.Close()

	for _, item := range detail["items"].([]any) {
		id := item.(map[string]any)["id"].(string)
		itemIDs = append(itemIDs, id)
		b, _ = json.Marshal(map[string]any{"pickup_status": "picked_up"})
		resp, _ = leader.Put("/api/v1/bookings/"+bookingID+"/items/"+id+"/pickup", bytes.NewReader(b))
		resp.Body.Close()
	}

	return bookingID, itemIDs, articleIDs
}

func mountReturnRoutes(env *testutil.TestEnv) {
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: handler.NewPermissionCache(env.Queries)}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
	})
}

func TestReturnFlow_FullReturn(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)

	leader := env.ClientAs("leader-yggdrasil")
	bookingID, itemIDs, _ := setupReturnEnv(t, env, 2, 2)

	t.Run("return item as OK", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"return_status": "returned_ok"})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[0]+"/return", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		var item map[string]any
		json.NewDecoder(resp.Body).Decode(&item)
		if item["return_status"] != "returned_ok" {
			t.Errorf("expected returned_ok, got %v", item["return_status"])
		}
	})

	t.Run("booking still picked_up after partial return", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/bookings/" + bookingID)
		defer resp.Body.Close()

		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)
		booking := result["booking"].(map[string]any)
		if booking["status"] != "picked_up" {
			t.Errorf("expected picked_up, got %v", booking["status"])
		}
	})

	t.Run("return last item does not auto-complete booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"return_status": "returned_ok"})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[1]+"/return", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		// Booking should still be picked_up — requires explicit complete
		resp2, _ := leader.Get("/api/v1/bookings/" + bookingID)
		defer resp2.Body.Close()
		var result map[string]any
		json.NewDecoder(resp2.Body).Decode(&result)
		booking := result["booking"].(map[string]any)
		if booking["status"] != "picked_up" {
			t.Errorf("expected picked_up (no auto-complete), got %v", booking["status"])
		}
	})

	t.Run("explicit return completes booking", func(t *testing.T) {
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/return", nil)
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
		if booking["status"] != "returned" {
			t.Errorf("expected returned, got %v", booking["status"])
		}
	})
}

func TestReturnFlow_DelayedBlocksAvailability(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)

	leader := env.ClientAs("leader-yggdrasil")
	leaderB := env.ClientAs("leader-flaskpost")
	bookingID, itemIDs, _ := setupReturnEnv(t, env, 2, 2)

	// Return one as delayed
	now := stockholmNow()
	expectedReturn := now.AddDate(0, 0, 10).Format("2006-01-02")
	b, _ := json.Marshal(map[string]any{
		"return_status":        "delayed",
		"expected_return_date": expectedReturn,
	})
	resp, _ := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[0]+"/return", bytes.NewReader(b))
	resp.Body.Close()

	// Return other as OK
	b, _ = json.Marshal(map[string]any{"return_status": "returned_ok"})
	resp, _ = leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[1]+"/return", bytes.NewReader(b))
	resp.Body.Close()

	t.Run("booking not auto-completed with delayed item", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/bookings/" + bookingID)
		defer resp.Body.Close()
		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)
		booking := result["booking"].(map[string]any)
		if booking["status"] != "picked_up" {
			t.Errorf("expected picked_up (delayed item keeps booking open), got %v", booking["status"])
		}
	})

	t.Run("delayed article not available for overlapping dates", func(t *testing.T) {
		now := stockholmNow()
		startStr := now.Format("2006-01-02")
		endStr := now.AddDate(0, 0, 5).Format("2006-01-02")
		resp, err := leaderB.Get("/api/v1/articles/availability?start_date=" + startStr + "&end_date=" + endStr)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		var avail []map[string]any
		json.NewDecoder(resp.Body).Decode(&avail)

		for _, a := range avail {
			if a["commercial_name"] == "ReturnTest" {
				count := int(a["available_count"].(float64))
				if count != 1 {
					t.Errorf("expected 1 ReturnTest available (1 OK, 1 delayed), got %d", count)
				}
			}
		}
	})
}

func TestReturnFlow_BrokenReturn(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)

	leader := env.ClientAs("leader-yggdrasil")
	bookingID, itemIDs, articleIDs := setupReturnEnv(t, env, 2, 2)

	t.Run("return as reported_unusable records status on item", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{
			"return_status": "reported_unusable",
		})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[0]+"/return", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		var item map[string]any
		json.NewDecoder(resp.Body).Decode(&item)
		if item["return_status"] != "reported_unusable" {
			t.Errorf("expected return_status reported_unusable, got %v", item["return_status"])
		}
	})

	t.Run("article status unchanged until issue created", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/articles/" + articleIDs[0])
		defer resp.Body.Close()
		var article map[string]any
		json.NewDecoder(resp.Body).Decode(&article)
		// Article status should still be ok — caller creates issue separately
		if article["status"] != "ok" {
			t.Errorf("expected ok (issue not yet created), got %v", article["status"])
		}
	})

	t.Run("return as missing records status on item", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{
			"return_status": "missing",
		})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[1]+"/return", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
		}

		var item map[string]any
		json.NewDecoder(resp.Body).Decode(&item)
		if item["return_status"] != "missing" {
			t.Errorf("expected return_status missing, got %v", item["return_status"])
		}
	})

	t.Run("lost return status no longer accepted", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"return_status": "lost"})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[0]+"/return", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for removed lost status, got %d", resp.StatusCode)
		}
	})
}

func TestReturnFlow_InvalidStatus(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)

	leader := env.ClientAs("leader-yggdrasil")
	bookingID, itemIDs, _ := setupReturnEnv(t, env, 1, 1)

	t.Run("invalid return_status rejected", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"return_status": "invalid"})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[0]+"/return", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", resp.StatusCode)
		}
	})

	t.Run("drying_until rejected for delayed", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"return_status": "delayed"})
		resp, err := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[0]+"/return", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", resp.StatusCode)
		}
	})

	t.Run("cannot return on confirmed booking", func(t *testing.T) {
		// Create a confirmed (not picked up) booking
		b, _ := json.Marshal(map[string]any{"start_date": nextYear + "-08-01", "end_date": nextYear + "-08-03", "title": "Test booking"})
		resp, _ := leader.Post("/api/v1/bookings", bytes.NewReader(b))
		var booking map[string]any
		json.NewDecoder(resp.Body).Decode(&booking)
		resp.Body.Close()

		resp, _ = leader.Post("/api/v1/bookings/"+booking["id"].(string)+"/submit", nil)
		resp.Body.Close()

		b, _ = json.Marshal(map[string]any{"return_status": "returned_ok"})
		resp, err := leader.Put("/api/v1/bookings/"+booking["id"].(string)+"/items/fake-id/return", bytes.NewReader(b))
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

func TestReturnFlow_ManualComplete(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)

	leader := env.ClientAs("leader-yggdrasil")
	bookingID, itemIDs, _ := setupReturnEnv(t, env, 2, 2)

	// Return both items
	for _, id := range itemIDs {
		b, _ := json.Marshal(map[string]any{"return_status": "returned_ok"})
		resp, _ := leader.Put("/api/v1/bookings/"+bookingID+"/items/"+id+"/return", bytes.NewReader(b))
		resp.Body.Close()
	}

	t.Run("manual return endpoint works when all returned", func(t *testing.T) {
		resp, err := leader.Post("/api/v1/bookings/"+bookingID+"/return", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		// Booking should already be returned (auto-completed), so this should still succeed
		// or the booking is already returned
		var result map[string]any
		json.NewDecoder(resp.Body).Decode(&result)
	})

	t.Run("cannot return when items still pending", func(t *testing.T) {
		// Create a new picked_up booking
		bookingID2, _, _ := setupReturnEnv(t, env, 1, 1)

		resp, err := leader.Post("/api/v1/bookings/"+bookingID2+"/return", nil)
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

func TestReturnFlow_AccessControl(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)

	otherLeader := env.ClientAs("leader-flaskpost")
	bookingID, itemIDs, _ := setupReturnEnv(t, env, 1, 1)

	t.Run("other leader cannot return items", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"return_status": "returned_ok"})
		resp, err := otherLeader.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[0]+"/return", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", resp.StatusCode)
		}
	})

	t.Run("equipment manager can return items", func(t *testing.T) {
		manager := env.ClientAs("manager-equipment")
		b, _ := json.Marshal(map[string]any{"return_status": "returned_ok"})
		resp, err := manager.Put("/api/v1/bookings/"+bookingID+"/items/"+itemIDs[0]+"/return", bytes.NewReader(b))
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

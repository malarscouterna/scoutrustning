package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// TestBookings_ProfileScopedToGroup covers the composite (id, group_id) users
// primary key: the same member ID in another group must never leak its profile
// into this group's bookings, events, or duplicate rows in the list.
func TestBookings_ProfileScopedToGroup(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	const memberID = "3000500"

	_, err := env.Pool.Exec(t.Context(), `
		INSERT INTO users (id, group_id, name, email, max_access_level) VALUES
			($1, '766', 'Rätt Namn', 'ratt@example.com', 'book'),
			($1, '999', 'Fel Namn', 'fel@example.com', 'book');
	`, memberID)
	if err != nil {
		t.Fatalf("seed duplicate profiles: %v", err)
	}

	member := env.ClientWithClaims(auth.Claims{
		MemberID:  memberID,
		GroupID:   "766",
		Name:      "Rätt Namn",
		Email:     "ratt@example.com",
		MaxAccess: auth.AccessBook,
	})

	b, _ := json.Marshal(map[string]any{
		"start_date": nextYear + "-12-01",
		"end_date":   nextYear + "-12-03",
		"title":      "Profiltest",
	})
	resp, err := member.Post("/api/v1/bookings", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusCreated)
	var created map[string]any
	json.NewDecoder(bytes.NewReader(body)).Decode(&created)
	bookingID := created["id"].(string)

	t.Run("list returns the booking once with the group's profile", func(t *testing.T) {
		resp, err := member.Get("/api/v1/bookings")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)

		count := 0
		for _, b := range bookings {
			if b["id"] == bookingID {
				count++
				if b["creator_name"] != "Rätt Namn" {
					t.Errorf("creator_name = %v, want Rätt Namn", b["creator_name"])
				}
			}
		}
		if count != 1 {
			t.Fatalf("expected the booking once, got %d (body %s)", count, body)
		}
	})

	t.Run("detail uses the group's profile", func(t *testing.T) {
		detail := bookingDetail(t, member, bookingID)
		booking := detail["booking"].(map[string]any)
		if booking["creator_name"] != "Rätt Namn" {
			t.Errorf("creator_name = %v, want Rätt Namn", booking["creator_name"])
		}
	})

	t.Run("events use the group's profile", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"message": "Hej"})
		resp, err := member.Post("/api/v1/bookings/"+bookingID+"/events", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusCreated)

		resp, err = member.Get("/api/v1/bookings/" + bookingID + "/events")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var events []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&events)
		if len(events) == 0 {
			t.Fatal("expected at least one event")
		}
		for _, e := range events {
			if e["actor_name"] != "Rätt Namn" {
				t.Errorf("actor_name = %v, want Rätt Namn", e["actor_name"])
			}
		}
	})
}

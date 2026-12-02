package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func mountCollaborative(env *testutil.TestEnv) {
	perms := handler.NewPermissionCache(env.Queries)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
		r.Mount("/users", (&handler.UserHandler{Q: env.Queries, Perms: perms}).Routes())
	})
}

// ensureUser makes one request so the auth middleware upserts the persona's
// user row - participant FKs require the user to exist in the group.
func ensureUser(t *testing.T, client *testutil.TestClient) {
	t.Helper()
	resp, err := client.Get("/api/v1/bookings")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func createApprovalArticle(t *testing.T, client *testutil.TestClient, name, approvalLevel, catID, locID string) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{
		"commercial_name":      name,
		"common_name":          name + " 1",
		"category_id":          catID,
		"location_id":          locID,
		"individually_tracked": true,
		"approval_level":       approvalLevel,
	})
	resp, err := client.Post("/api/v1/articles", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	expectStatus(t, resp, http.StatusCreated)
}

func createBookingWithDates(t *testing.T, client *testutil.TestClient, teamID, start, end string) string {
	t.Helper()
	b, _ := json.Marshal(map[string]any{
		"start_date": start, "end_date": end,
		"used_by_team_id": teamID, "title": "Collaborative test booking",
	})
	resp, err := client.Post("/api/v1/bookings", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusCreated)
	var booking map[string]any
	json.NewDecoder(bytes.NewReader(body)).Decode(&booking)
	return booking["id"].(string)
}

// addParticipant returns the updated participant list.
func addParticipant(t *testing.T, client *testutil.TestClient, bookingID string, payload map[string]any) []map[string]any {
	t.Helper()
	b, _ := json.Marshal(payload)
	resp, err := client.Post("/api/v1/bookings/"+bookingID+"/participants", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusCreated)
	var participants []map[string]any
	json.NewDecoder(bytes.NewReader(body)).Decode(&participants)
	return participants
}

func bookingDetail(t *testing.T, client *testutil.TestClient, bookingID string) map[string]any {
	t.Helper()
	resp, err := client.Get("/api/v1/bookings/" + bookingID)
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusOK)
	var detail map[string]any
	json.NewDecoder(bytes.NewReader(body)).Decode(&detail)
	return detail
}

func TestCollaborativeBookings_EditorCanManageBooking(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountCollaborative(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	editor := env.ClientAs("leader-flaskpost")
	ensureUser(t, editor)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, "2026-05-01", "2026-05-05")

	participants := addParticipant(t, owner, bookingID, map[string]any{
		"user_id": "3000006", "role": "editor",
	})
	if len(participants) != 1 || participants[0]["role"] != "editor" {
		t.Fatalf("expected one editor participant, got %+v", participants)
	}
	if participants[0]["user_id"] != "3000006" {
		t.Errorf("expected user_id 3000006, got %v", participants[0]["user_id"])
	}
	if participants[0]["name"] != "Fredrik Flaskpost" {
		t.Errorf("expected participant name, got %v", participants[0]["name"])
	}

	t.Run("editor sees the booking with editor role", func(t *testing.T) {
		detail := bookingDetail(t, editor, bookingID)
		if detail["caller_role"] != "editor" {
			t.Errorf("expected caller_role editor, got %v", detail["caller_role"])
		}
		if detail["can_manage_participants"] != false {
			t.Errorf("expected can_manage_participants false for editor, got %v", detail["can_manage_participants"])
		}
		if got := detail["participants"].([]any); len(got) != 1 {
			t.Errorf("expected 1 participant, got %d", len(got))
		}
	})

	t.Run("editor can update the booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"title": "Edited by collaborator"})
		resp, err := editor.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var updated map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&updated)
		if updated["title"] != "Edited by collaborator" {
			t.Errorf("expected updated title, got %v", updated["title"])
		}
	})

	t.Run("editor can add an item", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"commercial_name": "FreeGear", "quantity": 1})
		resp, err := editor.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusCreated)
	})

	t.Run("editor can submit and start pickup", func(t *testing.T) {
		resp, err := editor.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var booking map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&booking)
		if booking["status"] != "confirmed" {
			t.Fatalf("expected confirmed after submit, got %v", booking["status"])
		}

		resp, err = editor.Post("/api/v1/bookings/"+bookingID+"/pickup", nil)
		if err != nil {
			t.Fatal(err)
		}
		body = expectStatus(t, resp, http.StatusOK)
		json.NewDecoder(bytes.NewReader(body)).Decode(&booking)
		if booking["status"] != "picked_up" {
			t.Errorf("expected picked_up, got %v", booking["status"])
		}
	})
}

func TestCollaborativeBookings_ViewerIsReadOnly(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountCollaborative(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	viewer := env.ClientAs("project-leader")
	ensureUser(t, viewer)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, "2026-05-02", "2026-05-06")
	addParticipant(t, owner, bookingID, map[string]any{"user_id": "3000007", "role": "viewer"})

	t.Run("viewer can read the booking", func(t *testing.T) {
		detail := bookingDetail(t, viewer, bookingID)
		if detail["caller_role"] != "viewer" {
			t.Errorf("expected caller_role viewer, got %v", detail["caller_role"])
		}
	})

	t.Run("viewer can add a comment", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"message": "Vi hämtar tidigt"})
		resp, err := viewer.Post("/api/v1/bookings/"+bookingID+"/events", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusCreated)
	})

	t.Run("viewer cannot mutate the booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"title": "Nope"})
		resp, _ := viewer.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)

		b, _ = json.Marshal(map[string]any{"commercial_name": "FreeGear", "quantity": 1})
		resp, _ = viewer.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)

		resp, _ = viewer.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
		expectStatus(t, resp, http.StatusForbidden)

		resp, _ = viewer.Post("/api/v1/bookings/"+bookingID+"/pickup", nil)
		expectStatus(t, resp, http.StatusForbidden)
	})
}

func TestCollaborativeBookings_NonParticipantDenied(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountCollaborative(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	outsider := env.ClientWithClaims(auth.Claims{
		MemberID:  "u-outsider",
		GroupID:   "766",
		Name:      "Olle Utomstående",
		MaxAccess: auth.AccessBook,
		Teams: []auth.TeamMembership{
			{TeamName: "Spindlarna", TeamType: "troop", AccessLevel: auth.AccessBook},
		},
	})

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, "2026-05-03", "2026-05-07")

	t.Run("outsider cannot read or write", func(t *testing.T) {
		resp, _ := outsider.Get("/api/v1/bookings/" + bookingID)
		expectStatus(t, resp, http.StatusForbidden)

		b, _ := json.Marshal(map[string]any{"title": "Nope"})
		resp, _ = outsider.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)

		resp, _ = outsider.Get("/api/v1/bookings/" + bookingID + "/events")
		expectStatus(t, resp, http.StatusForbidden)
	})

	t.Run("outsider does not see the booking in their list", func(t *testing.T) {
		resp, err := outsider.Get("/api/v1/bookings")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		for _, b := range bookings {
			if b["id"] == bookingID {
				t.Error("outsider should not see the booking")
			}
		}
	})
}

func TestCollaborativeBookings_TeamParticipant(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountCollaborative(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	memberOfAddedTeam := env.ClientAs("project-leader")   // Valborgskommittén
	memberOfOtherTeam := env.ClientAs("leader-flaskpost") // Flaskpostorné
	ensureUser(t, memberOfAddedTeam)
	ensureUser(t, memberOfOtherTeam)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, "2026-05-04", "2026-05-08")

	valborgID := getTeamID(t, owner, "Valborgskommittén")
	addParticipant(t, owner, bookingID, map[string]any{"team_id": valborgID, "role": "viewer"})

	t.Run("member of the added team gets access", func(t *testing.T) {
		detail := bookingDetail(t, memberOfAddedTeam, bookingID)
		if detail["caller_role"] != "viewer" {
			t.Errorf("expected caller_role viewer, got %v", detail["caller_role"])
		}
	})

	t.Run("member of another team is still denied", func(t *testing.T) {
		resp, _ := memberOfOtherTeam.Get("/api/v1/bookings/" + bookingID)
		expectStatus(t, resp, http.StatusForbidden)
	})
}

func TestCollaborativeBookings_ParticipantManagement(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountCollaborative(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	editor := env.ClientAs("leader-flaskpost")
	viewer := env.ClientAs("project-leader")
	itLeader := env.ClientAs("leader-team-it")
	ensureUser(t, editor)
	ensureUser(t, viewer)
	ensureUser(t, itLeader)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, "2026-05-05", "2026-05-09")
	addParticipant(t, owner, bookingID, map[string]any{"user_id": "3000006", "role": "editor"})

	t.Run("editor and viewer cannot manage participants", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"user_id": "3000007", "role": "viewer"})
		resp, _ := editor.Post("/api/v1/bookings/"+bookingID+"/participants", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)

		resp, _ = viewer.Post("/api/v1/bookings/"+bookingID+"/participants", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)
	})

	t.Run("editor cannot cancel the booking", func(t *testing.T) {
		resp, _ := editor.Post("/api/v1/bookings/"+bookingID+"/cancel", nil)
		expectStatus(t, resp, http.StatusForbidden)
	})

	t.Run("owner and manager can manage participants", func(t *testing.T) {
		participants := addParticipant(t, owner, bookingID, map[string]any{
			"user_id": "3000007", "role": "viewer",
		})
		if len(participants) != 2 {
			t.Fatalf("expected 2 participants, got %d", len(participants))
		}

		participants = addParticipant(t, manager, bookingID, map[string]any{
			"user_id": "3000004", "role": "viewer",
		})
		if len(participants) != 3 {
			t.Fatalf("expected 3 participants, got %d", len(participants))
		}

		var viewerParticipantID string
		for _, p := range participants {
			if p["user_id"] == "3000007" {
				viewerParticipantID = p["id"].(string)
			}
		}
		if viewerParticipantID == "" {
			t.Fatal("viewer participant not found")
		}
		resp, _ := owner.Delete("/api/v1/bookings/" + bookingID + "/participants/" + viewerParticipantID)
		expectStatus(t, resp, http.StatusOK)
	})

	t.Run("participant removal rejects unknown ids", func(t *testing.T) {
		resp, _ := owner.Delete("/api/v1/bookings/" + bookingID + "/participants/00000000-0000-0000-0000-000000000000")
		expectStatus(t, resp, http.StatusNotFound)
	})

	t.Run("duplicate participant is a conflict", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"user_id": "3000006", "role": "viewer"})
		resp, _ := owner.Post("/api/v1/bookings/"+bookingID+"/participants", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusConflict)
	})

	t.Run("primary team and creator cannot be added", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"team_id": teamID, "role": "editor"})
		resp, _ := owner.Post("/api/v1/bookings/"+bookingID+"/participants", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusBadRequest)

		b, _ = json.Marshal(map[string]any{"user_id": "3000005", "role": "editor"})
		resp, _ = owner.Post("/api/v1/bookings/"+bookingID+"/participants", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusBadRequest)
	})
}

func TestCollaborativeBookings_ApprovalUsesPrimaryTeam(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountCollaborative(env)

	manager := env.ClientAs("manager-equipment")
	leaderBookTeam := env.ClientAs("leader-yggdrasil") // Yggdrasil: book
	trustedEditor := env.ClientAs("project-leader")    // Valborgskommittén: trusted
	ensureUser(t, trustedEditor)
	ensureUser(t, leaderBookTeam)

	locID, catID := seedIDs(t, manager)
	for range 3 {
		createApprovalArticle(t, manager, "LowGear", "low", catID, locID)
	}
	yggID := getTeamID(t, manager, "Yggdrasil")
	valborgID := getTeamID(t, manager, "Valborgskommittén")

	addItem := func(client *testutil.TestClient, bookingID string) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"commercial_name": "LowGear", "quantity": 1})
		resp, _ := client.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusCreated)
	}
	submit := func(client *testutil.TestClient, bookingID string) string {
		t.Helper()
		resp, _ := client.Post("/api/v1/bookings/"+bookingID+"/submit", nil)
		body := expectStatus(t, resp, http.StatusOK)
		var booking map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&booking)
		return booking["status"].(string)
	}

	t.Run("trusted primary team auto-confirms when a book-level editor submits", func(t *testing.T) {
		// Booking is for Valborgskommittén (trusted); the editor only belongs to
		// Yggdrasil (book). Approval must follow the primary team, not the actor.
		bookingID := createBookingWithDates(t, trustedEditor, valborgID, "2026-06-01", "2026-06-05")
		addParticipant(t, trustedEditor, bookingID, map[string]any{"user_id": "3000005", "role": "editor"})
		addItem(leaderBookTeam, bookingID)
		if status := submit(leaderBookTeam, bookingID); status != "confirmed" {
			t.Errorf("expected confirmed, got %s", status)
		}
	})

	t.Run("book-level primary team still needs approval when a trusted editor submits", func(t *testing.T) {
		bookingID := createBookingWithDates(t, leaderBookTeam, yggID, "2026-07-01", "2026-07-05")
		addParticipant(t, leaderBookTeam, bookingID, map[string]any{"user_id": "3000007", "role": "editor"})
		addItem(trustedEditor, bookingID)
		if status := submit(trustedEditor, bookingID); status != "submitted" {
			t.Errorf("expected submitted, got %s", status)
		}
	})

	t.Run("manager booking for a trusted team auto-confirms", func(t *testing.T) {
		bookingID := createBookingWithDates(t, manager, valborgID, "2026-08-01", "2026-08-05")
		addItem(manager, bookingID)
		if status := submit(manager, bookingID); status != "confirmed" {
			t.Errorf("expected confirmed, got %s", status)
		}
	})
}

func TestCollaborativeBookings_ParticipantVisibleInList(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountCollaborative(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	editor := env.ClientAs("leader-flaskpost")
	viewer := env.ClientAs("project-leader")
	ensureUser(t, editor)
	ensureUser(t, viewer)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, "2026-05-06", "2026-05-10")
	addParticipant(t, owner, bookingID, map[string]any{"user_id": "3000006", "role": "editor"})
	addParticipant(t, owner, bookingID, map[string]any{"user_id": "3000007", "role": "viewer"})

	find := func(bookings []map[string]any) map[string]any {
		for _, b := range bookings {
			if b["id"] == bookingID {
				return b
			}
		}
		return nil
	}

	t.Run("participant list entry marks is_participant", func(t *testing.T) {
		resp, _ := editor.Get("/api/v1/bookings")
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		b := find(bookings)
		if b == nil {
			t.Fatal("booking not in participant's list")
		}
		if b["is_participant"] != true {
			t.Errorf("expected is_participant true, got %v", b["is_participant"])
		}
		if b["participant_count"] != float64(2) {
			t.Errorf("expected participant_count 2, got %v", b["participant_count"])
		}
	})

	t.Run("owner entry is not marked as participant", func(t *testing.T) {
		resp, _ := owner.Get("/api/v1/bookings")
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		b := find(bookings)
		if b == nil {
			t.Fatal("booking not in owner's list")
		}
		if b["is_participant"] != false {
			t.Errorf("expected is_participant false for owner, got %v", b["is_participant"])
		}
		if b["participant_count"] != float64(2) {
			t.Errorf("expected participant_count 2, got %v", b["participant_count"])
		}
	})

	t.Run("manager list includes participant_count", func(t *testing.T) {
		resp, _ := manager.Get("/api/v1/bookings")
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		b := find(bookings)
		if b == nil {
			t.Fatal("booking not in manager's list")
		}
		if b["participant_count"] != float64(2) {
			t.Errorf("expected participant_count 2, got %v", b["participant_count"])
		}
	})
}

func TestCollaborativeBookings_UserSearch(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountCollaborative(env)

	leader := env.ClientAs("leader-yggdrasil")
	other := env.ClientAs("leader-flaskpost")
	otherGroup := env.ClientAs("other-kar-leader")
	viewer := env.ClientAs("view-only")
	ensureUser(t, leader)
	ensureUser(t, other)
	ensureUser(t, otherGroup)

	t.Run("book-level user can search group users without emails", func(t *testing.T) {
		resp, err := leader.Get("/api/v1/users/search?q=Flaskpost")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var users []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&users)
		if len(users) != 1 {
			t.Fatalf("expected 1 result, got %d: %s", len(users), body)
		}
		if users[0]["id"] != "3000006" {
			t.Errorf("expected Fredrik's id, got %v", users[0]["id"])
		}
		if _, ok := users[0]["email"]; ok {
			t.Error("search response must not include email")
		}
	})

	t.Run("caller is excluded from results", func(t *testing.T) {
		resp, err := leader.Get("/api/v1/users/search?q=Hanna")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var users []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&users)
		for _, u := range users {
			if u["id"] == "3000005" {
				t.Error("caller should not appear in search results")
			}
		}
	})

	t.Run("users from other groups are not returned", func(t *testing.T) {
		resp, err := leader.Get("/api/v1/users/search?q=Linn")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var users []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&users)
		if len(users) != 0 {
			t.Errorf("expected no cross-group results, got %s", body)
		}
	})

	t.Run("view-level user is rejected", func(t *testing.T) {
		resp, _ := viewer.Get("/api/v1/users/search?q=a")
		expectStatus(t, resp, http.StatusForbidden)
	})

	t.Run("empty query returns an empty list", func(t *testing.T) {
		resp, _ := leader.Get("/api/v1/users/search?q=")
		body := expectStatus(t, resp, http.StatusOK)
		var users []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&users)
		if len(users) != 0 {
			t.Errorf("expected empty list, got %s", body)
		}
	})
}

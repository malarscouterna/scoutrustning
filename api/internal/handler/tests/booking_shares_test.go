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

func mountBookingShares(env *testutil.TestEnv) {
	perms := handler.NewPermissionCache(env.Queries)
	env.V1(func(r chi.Router) {
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
		r.Mount("/users", (&handler.UserHandler{Q: env.Queries, Perms: perms}).Routes())
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
	})
}

// ensureUser makes one request so the auth middleware upserts the persona's
// user row - share FKs require the user to exist in the group.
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
		"used_by_team_id": teamID, "title": "Shared test booking",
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

// addShare returns the updated share list.
func addShare(t *testing.T, client *testutil.TestClient, bookingID string, payload map[string]any) []map[string]any {
	t.Helper()
	b, _ := json.Marshal(payload)
	resp, err := client.Post("/api/v1/bookings/"+bookingID+"/shares", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusCreated)
	var shares []map[string]any
	json.NewDecoder(bytes.NewReader(body)).Decode(&shares)
	return shares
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

func TestBookingShares_EditorCanManageBooking(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	editor := env.ClientAs("leader-flaskpost")
	ensureUser(t, editor)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-05-01", nextYear+"-05-05")

	shares := addShare(t, owner, bookingID, map[string]any{
		"user_id": "3000006", "permission": "edit",
	})
	if len(shares) != 1 || shares[0]["permission"] != "edit" {
		t.Fatalf("expected one edit share, got %+v", shares)
	}
	if shares[0]["user_id"] != "3000006" {
		t.Errorf("expected user_id 3000006, got %v", shares[0]["user_id"])
	}
	if shares[0]["name"] != "Fredrik Flaskpost" {
		t.Errorf("expected share name, got %v", shares[0]["name"])
	}

	t.Run("editor sees the booking with edit access", func(t *testing.T) {
		detail := bookingDetail(t, editor, bookingID)
		if detail["caller_access"] != "edit" {
			t.Errorf("expected caller_access edit, got %v", detail["caller_access"])
		}
		if detail["can_manage_shares"] != false {
			t.Errorf("expected can_manage_shares false for editor, got %v", detail["can_manage_shares"])
		}
		if got := detail["shares"].([]any); len(got) != 1 {
			t.Errorf("expected 1 share, got %d", len(got))
		}
	})

	t.Run("editor can update the booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"title": "Edited via share"})
		resp, err := editor.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var updated map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&updated)
		if updated["title"] != "Edited via share" {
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

		tickFirstItem(t, editor, bookingID)
		if got := getBookingStatus(t, editor, bookingID); got != "picked_up" {
			t.Errorf("expected picked_up, got %v", got)
		}
	})
}

func TestBookingShares_ViewerIsReadOnly(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	viewer := env.ClientAs("project-leader")
	ensureUser(t, viewer)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-05-02", nextYear+"-05-06")
	addShare(t, owner, bookingID, map[string]any{"user_id": "3000007", "permission": "view"})

	t.Run("viewer can read the booking", func(t *testing.T) {
		detail := bookingDetail(t, viewer, bookingID)
		if detail["caller_access"] != "view" {
			t.Errorf("expected caller_access view, got %v", detail["caller_access"])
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

func TestBookingShares_OutsiderDenied(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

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
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-05-03", nextYear+"-05-07")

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

func TestBookingShares_TeamShare(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	memberOfAddedTeam := env.ClientAs("project-leader")   // Valborgskommittén
	memberOfOtherTeam := env.ClientAs("leader-flaskpost") // Flaskpostorné
	ensureUser(t, memberOfAddedTeam)
	ensureUser(t, memberOfOtherTeam)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-05-04", nextYear+"-05-08")

	valborgID := getTeamID(t, owner, "Valborgskommittén")
	addShare(t, owner, bookingID, map[string]any{"team_id": valborgID, "permission": "view"})

	t.Run("member of the added team gets access", func(t *testing.T) {
		detail := bookingDetail(t, memberOfAddedTeam, bookingID)
		if detail["caller_access"] != "view" {
			t.Errorf("expected caller_access view, got %v", detail["caller_access"])
		}
	})

	t.Run("member of another team is still denied", func(t *testing.T) {
		resp, _ := memberOfOtherTeam.Get("/api/v1/bookings/" + bookingID)
		expectStatus(t, resp, http.StatusForbidden)
	})
}

func TestBookingShares_Management(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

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
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-05-05", nextYear+"-05-09")
	addShare(t, owner, bookingID, map[string]any{"user_id": "3000006", "permission": "edit"})
	addShare(t, owner, bookingID, map[string]any{"user_id": "3000007", "permission": "view"})

	viewerShareID := func(t *testing.T) string {
		t.Helper()
		detail := bookingDetail(t, owner, bookingID)
		for _, s := range detail["shares"].([]any) {
			share := s.(map[string]any)
			if share["user_id"] == "3000007" {
				return share["id"].(string)
			}
		}
		t.Fatal("viewer share not found")
		return ""
	}

	t.Run("editor and viewer cannot manage shares", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"user_id": "3000003", "permission": "view"})
		resp, _ := editor.Post("/api/v1/bookings/"+bookingID+"/shares", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)

		resp, _ = viewer.Post("/api/v1/bookings/"+bookingID+"/shares", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)

		// Removing a share is equally a management action, including removing
		// the viewer's own share.
		shareID := viewerShareID(t)
		resp, _ = editor.Delete("/api/v1/bookings/" + bookingID + "/shares/" + shareID)
		expectStatus(t, resp, http.StatusForbidden)
		resp, _ = viewer.Delete("/api/v1/bookings/" + bookingID + "/shares/" + shareID)
		expectStatus(t, resp, http.StatusForbidden)
	})

	t.Run("editor cannot cancel the booking", func(t *testing.T) {
		resp, _ := editor.Post("/api/v1/bookings/"+bookingID+"/cancel", nil)
		expectStatus(t, resp, http.StatusForbidden)
	})

	t.Run("owner and manager can manage shares", func(t *testing.T) {
		shares := addShare(t, owner, bookingID, map[string]any{
			"user_id": "3000004", "permission": "view",
		})
		if len(shares) != 3 {
			t.Fatalf("expected 3 shares, got %d", len(shares))
		}

		shares = addShare(t, manager, bookingID, map[string]any{
			"user_id": "3000002", "permission": "view",
		})
		if len(shares) != 4 {
			t.Fatalf("expected 4 shares, got %d", len(shares))
		}

		var viewerShare string
		for _, s := range shares {
			if s["user_id"] == "3000007" {
				viewerShare = s["id"].(string)
			}
		}
		if viewerShare == "" {
			t.Fatal("viewer share not found")
		}
		resp, _ := owner.Delete("/api/v1/bookings/" + bookingID + "/shares/" + viewerShare)
		expectStatus(t, resp, http.StatusOK)
	})

	t.Run("share removal rejects unknown ids", func(t *testing.T) {
		resp, _ := owner.Delete("/api/v1/bookings/" + bookingID + "/shares/00000000-0000-0000-0000-000000000000")
		expectStatus(t, resp, http.StatusNotFound)
	})

	t.Run("duplicate share is a conflict", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"user_id": "3000006", "permission": "view"})
		resp, _ := owner.Post("/api/v1/bookings/"+bookingID+"/shares", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusConflict)
	})

	t.Run("invalid permission is rejected", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"user_id": "3000007", "permission": "owner"})
		resp, _ := owner.Post("/api/v1/bookings/"+bookingID+"/shares", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusBadRequest)
	})

	t.Run("primary team and creator cannot be added", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"team_id": teamID, "permission": "edit"})
		resp, _ := owner.Post("/api/v1/bookings/"+bookingID+"/shares", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusBadRequest)

		b, _ = json.Marshal(map[string]any{"user_id": "3000005", "permission": "edit"})
		resp, _ = owner.Post("/api/v1/bookings/"+bookingID+"/shares", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusBadRequest)
	})
}

func TestBookingShares_EditorCannotChangeOwnership(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	editor := env.ClientAs("leader-flaskpost")
	ensureUser(t, editor)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	otherTeamID := getTeamID(t, owner, "Valborgskommittén")
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-05-11", nextYear+"-05-15")
	addShare(t, owner, bookingID, map[string]any{"user_id": "3000006", "permission": "edit"})

	usedByTeam := func() any {
		detail := bookingDetail(t, owner, bookingID)
		return detail["booking"].(map[string]any)["used_by_team_id"]
	}

	t.Run("editor can edit title, dates and items while resending the same team", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{
			"title":           "Edited via edit share",
			"start_date":      nextYear + "-05-12",
			"end_date":        nextYear + "-05-16",
			"used_by_team_id": teamID,
		})
		resp, err := editor.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var updated map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&updated)
		if updated["title"] != "Edited via edit share" {
			t.Errorf("expected updated title, got %v", updated["title"])
		}
		if updated["used_by_team_id"] != teamID {
			t.Errorf("expected ownership to stay with %s, got %v", teamID, updated["used_by_team_id"])
		}

		b, _ = json.Marshal(map[string]any{"commercial_name": "FreeGear", "quantity": 1})
		resp, err = editor.Post("/api/v1/bookings/"+bookingID+"/items", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusCreated)
	})

	t.Run("editor cannot move the booking to another team", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"used_by_team_id": otherTeamID})
		resp, _ := editor.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)
		if got := usedByTeam(); got != teamID {
			t.Errorf("ownership changed despite 403: got %v, want %s", got, teamID)
		}
	})

	t.Run("editor cannot clear the team to a personal booking", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{"used_by_team_id": ""})
		resp, _ := editor.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)
		if got := usedByTeam(); got != teamID {
			t.Errorf("ownership changed despite 403: got %v, want %s", got, teamID)
		}
	})

	t.Run("editor cannot set an external borrower", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{
			"used_by_external":         "Annan kår",
			"used_by_external_contact": "kontakt@example.com",
		})
		resp, _ := editor.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		expectStatus(t, resp, http.StatusForbidden)
		detail := bookingDetail(t, owner, bookingID)
		bk := detail["booking"].(map[string]any)
		if bk["used_by_external"] != nil && bk["used_by_external"] != "" {
			t.Errorf("external owner changed despite 403: %v", bk["used_by_external"])
		}
	})

	t.Run("editor can resend unchanged empty external values", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{
			"title":                    "External unchanged",
			"used_by_external":         "",
			"used_by_external_contact": "",
		})
		resp, _ := editor.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		expectStatus(t, resp, http.StatusOK)
	})
}

func TestBookingCopy_Permissions(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	viewer := env.ClientAs("project-leader")          // Valborgskommittén, not Yggdrasil
	bookEditor := env.ClientAs("leader-flaskpost")    // Flaskpostorné, book level
	teamMember := env.ClientAs("project-unit-leader") // Yggdrasil + Valborgskommittén
	ensureUser(t, viewer)
	ensureUser(t, bookEditor)
	ensureUser(t, teamMember)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "CopyGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	sourceID := createBookingWithDates(t, owner, teamID, nextYear+"-09-01", nextYear+"-09-05")
	addShare(t, owner, sourceID, map[string]any{"user_id": "3000007", "permission": "view"})
	// An edit share grants view too, so the copy rejection below is about
	// ownership, not a missing relationship to the source.
	addShare(t, owner, sourceID, map[string]any{"user_id": "3000006", "permission": "edit"})

	copyBooking := func(client *testutil.TestClient, bookingID string) int {
		t.Helper()
		resp, err := client.Post("/api/v1/bookings/"+bookingID+"/copy", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	t.Run("view share cannot copy", func(t *testing.T) {
		if status := copyBooking(viewer, sourceID); status != http.StatusForbidden {
			t.Errorf("expected 403 for view share, got %d", status)
		}
	})

	t.Run("book-level editor outside the source team cannot copy", func(t *testing.T) {
		if status := copyBooking(bookEditor, sourceID); status != http.StatusForbidden {
			t.Errorf("expected 403 for non-team editor, got %d", status)
		}
	})

	t.Run("member of the source team can copy", func(t *testing.T) {
		resp, err := teamMember.Post("/api/v1/bookings/"+sourceID+"/copy", nil)
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusCreated)
		var result map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&result)
		newBooking := result["booking"].(map[string]any)
		if newBooking["used_by_team_id"] != teamID {
			t.Errorf("expected copy owned by %s, got %v", teamID, newBooking["used_by_team_id"])
		}
	})

	t.Run("manager can copy", func(t *testing.T) {
		if status := copyBooking(manager, sourceID); status != http.StatusCreated {
			t.Errorf("expected 201 for manager, got %d", status)
		}
	})

	t.Run("personal booking copy follows the personal-booking permission", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{
			"start_date": nextYear + "-10-20", "end_date": nextYear + "-10-22", "title": "Personal source",
		})
		resp, err := manager.Post("/api/v1/bookings", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusCreated)
		var personal map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&personal)
		personalID := personal["id"].(string)
		addShare(t, manager, personalID, map[string]any{"user_id": "3000006", "permission": "view"})

		b, _ = json.Marshal(map[string]any{"personal_booking_role": "trusted"})
		resp, _ = manager.Put("/api/v1/group-settings", bytes.NewReader(b))
		expectStatus(t, resp, http.StatusOK)

		if status := copyBooking(bookEditor, personalID); status != http.StatusForbidden {
			t.Errorf("expected 403 for book-level personal copy, got %d", status)
		}
		if status := copyBooking(manager, personalID); status != http.StatusCreated {
			t.Errorf("expected 201 for manager personal copy, got %d", status)
		}
	})
}

func TestBookingShares_ApprovalUsesPrimaryTeam(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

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
		bookingID := createBookingWithDates(t, trustedEditor, valborgID, nextYear+"-06-01", nextYear+"-06-05")
		addShare(t, trustedEditor, bookingID, map[string]any{"user_id": "3000005", "permission": "edit"})
		addItem(leaderBookTeam, bookingID)
		if status := submit(leaderBookTeam, bookingID); status != "confirmed" {
			t.Errorf("expected confirmed, got %s", status)
		}
	})

	t.Run("book-level primary team still needs approval when a trusted editor submits", func(t *testing.T) {
		bookingID := createBookingWithDates(t, leaderBookTeam, yggID, nextYear+"-07-01", nextYear+"-07-05")
		addShare(t, leaderBookTeam, bookingID, map[string]any{"user_id": "3000007", "permission": "edit"})
		addItem(trustedEditor, bookingID)
		if status := submit(trustedEditor, bookingID); status != "submitted" {
			t.Errorf("expected submitted, got %s", status)
		}
	})

	t.Run("manager booking for a trusted team auto-confirms", func(t *testing.T) {
		bookingID := createBookingWithDates(t, manager, valborgID, nextYear+"-08-01", nextYear+"-08-05")
		addItem(manager, bookingID)
		if status := submit(manager, bookingID); status != "confirmed" {
			t.Errorf("expected confirmed, got %s", status)
		}
	})
}

func TestBookingShares_VisibleInList(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	editor := env.ClientAs("leader-flaskpost")
	viewer := env.ClientAs("project-leader")
	ensureUser(t, editor)
	ensureUser(t, viewer)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-05-06", nextYear+"-05-10")
	addShare(t, owner, bookingID, map[string]any{"user_id": "3000006", "permission": "edit"})
	addShare(t, owner, bookingID, map[string]any{"user_id": "3000007", "permission": "view"})

	find := func(bookings []map[string]any) map[string]any {
		for _, b := range bookings {
			if b["id"] == bookingID {
				return b
			}
		}
		return nil
	}

	t.Run("shared booking appears in the editor's list", func(t *testing.T) {
		resp, _ := editor.Get("/api/v1/bookings")
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		if find(bookings) == nil {
			t.Fatal("booking not in editor's list")
		}
	})

	t.Run("shared booking appears in the viewer's list", func(t *testing.T) {
		resp, _ := viewer.Get("/api/v1/bookings")
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		if find(bookings) == nil {
			t.Fatal("booking not in viewer's list")
		}
	})

	t.Run("owner still sees their booking", func(t *testing.T) {
		resp, _ := owner.Get("/api/v1/bookings")
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		if find(bookings) == nil {
			t.Fatal("booking not in owner's list")
		}
	})

	t.Run("manager sees the booking", func(t *testing.T) {
		resp, _ := manager.Get("/api/v1/bookings")
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		if find(bookings) == nil {
			t.Fatal("booking not in manager's list")
		}
	})
}

func TestBookingShares_UserSearch(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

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

// Managers may book for any team in their own group, but never for another
// tenant's team.
func TestBookingOwnership_CrossGroupTeamRejected(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	otherGroup := env.ClientAs("other-kar-leader")

	// Exists, but in group 999 rather than the caller's group 766.
	foreignTeamID := getTeamID(t, otherGroup, "Avdelning 1")

	t.Run("create rejects a team from another group", func(t *testing.T) {
		b, _ := json.Marshal(map[string]any{
			"start_date":      nextYear + "-11-01",
			"end_date":        nextYear + "-11-03",
			"title":           "Cross-group booking",
			"used_by_team_id": foreignTeamID,
		})
		resp, err := manager.Post("/api/v1/bookings", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusBadRequest)
	})

	t.Run("update rejects a team from another group and leaves ownership unchanged", func(t *testing.T) {
		ownTeamID := getTeamID(t, manager, "Yggdrasil")
		bookingID := createBookingWithDates(t, manager, ownTeamID, nextYear+"-11-05", nextYear+"-11-07")

		b, _ := json.Marshal(map[string]any{"used_by_team_id": foreignTeamID})
		resp, err := manager.Put("/api/v1/bookings/"+bookingID, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusBadRequest)

		detail := bookingDetail(t, manager, bookingID)
		if got := detail["booking"].(map[string]any)["used_by_team_id"]; got != ownTeamID {
			t.Errorf("ownership changed despite 400: got %v, want %s", got, ownTeamID)
		}
	})
}

func bookingEvents(t *testing.T, client *testutil.TestClient, bookingID string) []map[string]any {
	t.Helper()
	resp, err := client.Get("/api/v1/bookings/" + bookingID + "/events")
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusOK)
	var events []map[string]any
	if err := json.Unmarshal(body, &events); err != nil {
		t.Fatal(err)
	}
	return events
}

func shareEvents(t *testing.T, client *testutil.TestClient, bookingID string) []map[string]any {
	t.Helper()
	var events []map[string]any
	for _, e := range bookingEvents(t, client, bookingID) {
		if e["event_type"] == "shares_changed" {
			events = append(events, e)
		}
	}
	return events
}

func shareIDForUser(t *testing.T, client *testutil.TestClient, bookingID, userID string) string {
	t.Helper()
	detail := bookingDetail(t, client, bookingID)
	for _, s := range detail["shares"].([]any) {
		share := s.(map[string]any)
		if share["user_id"] == userID {
			return share["id"].(string)
		}
	}
	t.Fatalf("share for user %s not found", userID)
	return ""
}

func shareMetadataChanges(t *testing.T, event map[string]any) []any {
	t.Helper()
	metadata, ok := event["metadata"].(map[string]any)
	if !ok {
		t.Fatalf("event metadata is not an object: %+v", event["metadata"])
	}
	changes, ok := metadata["changes"].([]any)
	if !ok {
		t.Fatalf("event metadata has no changes array: %+v", metadata)
	}
	return changes
}

func TestBookingShareEvents_AddRemoveAndMerge(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")
	viewer := env.ClientAs("project-leader")
	fredrik := env.ClientAs("leader-flaskpost")
	ensureUser(t, viewer)
	ensureUser(t, fredrik)

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-12-01", nextYear+"-12-05")

	t.Run("adding a share logs a thread event", func(t *testing.T) {
		addShare(t, owner, bookingID, map[string]any{"user_id": "3000006", "permission": "edit"})

		events := shareEvents(t, owner, bookingID)
		if len(events) != 1 {
			t.Fatalf("expected 1 shares_changed event, got %d: %+v", len(events), events)
		}
		event := events[0]
		if event["message"] != "Delade bokningen med Fredrik Flaskpost (kan ändra)" {
			t.Errorf("unexpected message: %v", event["message"])
		}
		changes := shareMetadataChanges(t, event)
		if len(changes) != 1 {
			t.Fatalf("expected 1 change, got %+v", changes)
		}
		change := changes[0].(map[string]any)
		if change["action"] != "added" || change["target_type"] != "user" ||
			change["name"] != "Fredrik Flaskpost" || change["permission"] != "edit" {
			t.Errorf("unexpected change metadata: %+v", change)
		}
	})

	t.Run("a second add by the same actor merges into one event", func(t *testing.T) {
		addShare(t, owner, bookingID, map[string]any{"user_id": "3000007", "permission": "view"})

		events := shareEvents(t, owner, bookingID)
		if len(events) != 1 {
			t.Fatalf("expected the two adds to merge into 1 event, got %d: %+v", len(events), events)
		}
		want := "Delade bokningen med Fredrik Flaskpost (kan ändra) och Lovisa Valborg (kan bara se)"
		if events[0]["message"] != want {
			t.Errorf("message = %q, want %q", events[0]["message"], want)
		}
		if got := len(shareMetadataChanges(t, events[0])); got != 2 {
			t.Errorf("expected 2 merged changes, got %d", got)
		}
	})

	t.Run("a viewer can see the share event", func(t *testing.T) {
		events := shareEvents(t, viewer, bookingID)
		if len(events) != 1 || events[0]["message"] == "" {
			t.Errorf("expected the viewer to see the share event, got %+v", events)
		}
	})

	t.Run("removing a share a target cancels its addition", func(t *testing.T) {
		shareID := shareIDForUser(t, owner, bookingID, "3000007")
		resp, err := owner.Delete("/api/v1/bookings/" + bookingID + "/shares/" + shareID)
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusOK)

		events := shareEvents(t, owner, bookingID)
		if len(events) != 1 {
			t.Fatalf("expected the removal to merge into 1 event, got %d: %+v", len(events), events)
		}
		want := "Delade bokningen med Fredrik Flaskpost (kan ändra)"
		if events[0]["message"] != want {
			t.Errorf("message = %q, want %q", events[0]["message"], want)
		}
		changes := shareMetadataChanges(t, events[0])
		if len(changes) != 1 {
			t.Fatalf("expected only the remaining addition, got %+v", changes)
		}
		change := changes[0].(map[string]any)
		if change["action"] != "added" || change["name"] != "Fredrik Flaskpost" || change["permission"] != "edit" {
			t.Errorf("unexpected merged change: %+v", change)
		}
	})

	t.Run("a different actor starts a separate event", func(t *testing.T) {
		shareID := shareIDForUser(t, owner, bookingID, "3000006")
		resp, err := manager.Delete("/api/v1/bookings/" + bookingID + "/shares/" + shareID)
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusOK)

		events := shareEvents(t, owner, bookingID)
		if len(events) != 2 {
			t.Fatalf("expected a separate event for the manager, got %d: %+v", len(events), events)
		}
		second := events[1]
		if second["message"] != "Tog bort delningen med Fredrik Flaskpost" {
			t.Errorf("unexpected message: %v", second["message"])
		}
		if second["actor_id"] == events[0]["actor_id"] {
			t.Errorf("expected a different actor, got %v", second["actor_id"])
		}
	})

	t.Run("adding then removing the only change deletes the event", func(t *testing.T) {
		cleanID := createBookingWithDates(t, owner, teamID, nextYear+"-12-15", nextYear+"-12-17")

		addShare(t, owner, cleanID, map[string]any{"user_id": "3000007", "permission": "view"})
		if events := shareEvents(t, owner, cleanID); len(events) != 1 {
			t.Fatalf("expected 1 share event after the add, got %d", len(events))
		}

		shareID := shareIDForUser(t, owner, cleanID, "3000007")
		resp, err := owner.Delete("/api/v1/bookings/" + cleanID + "/shares/" + shareID)
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusOK)

		if events := shareEvents(t, owner, cleanID); len(events) != 0 {
			t.Errorf("expected the cancelled event to be deleted, got %+v", events)
		}
	})

	t.Run("removing then re-adding a target yields one addition with the new permission", func(t *testing.T) {
		reAddID := createBookingWithDates(t, owner, teamID, nextYear+"-12-18", nextYear+"-12-20")

		addShare(t, owner, reAddID, map[string]any{"user_id": "3000007", "permission": "view"})
		// A different actor removes the share, starting their own event.
		shareID := shareIDForUser(t, owner, reAddID, "3000007")
		resp, err := manager.Delete("/api/v1/bookings/" + reAddID + "/shares/" + shareID)
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusOK)

		// The same actor re-adds it with a different permission: the removal is
		// replaced by the addition instead of both being shown.
		addShare(t, manager, reAddID, map[string]any{"user_id": "3000007", "permission": "edit"})

		events := shareEvents(t, owner, reAddID)
		if len(events) != 2 {
			t.Fatalf("expected the owner's event plus the manager's merged event, got %d: %+v", len(events), events)
		}
		merged := events[1]
		if merged["message"] != "Delade bokningen med Lovisa Valborg (kan ändra)" {
			t.Errorf("unexpected message: %v", merged["message"])
		}
		changes := shareMetadataChanges(t, merged)
		if len(changes) != 1 {
			t.Fatalf("expected one net addition, got %+v", changes)
		}
		change := changes[0].(map[string]any)
		if change["action"] != "added" || change["name"] != "Lovisa Valborg" || change["permission"] != "edit" {
			t.Errorf("unexpected net change: %+v", change)
		}
	})
}

func TestBookingShareEvents_TeamShare(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")
	owner := env.ClientAs("leader-yggdrasil")

	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "FreeGear", "none", catID, locID)

	teamID := getTeamID(t, owner, "Yggdrasil")
	bookingID := createBookingWithDates(t, owner, teamID, nextYear+"-12-06", nextYear+"-12-10")

	valborgID := getTeamID(t, owner, "Valborgskommittén")
	addShare(t, owner, bookingID, map[string]any{"team_id": valborgID, "permission": "view"})

	events := shareEvents(t, owner, bookingID)
	if len(events) != 1 {
		t.Fatalf("expected 1 shares_changed event, got %d", len(events))
	}
	if events[0]["message"] != "Delade bokningen med Valborgskommittén (kan bara se)" {
		t.Errorf("unexpected message: %v", events[0]["message"])
	}
	change := shareMetadataChanges(t, events[0])[0].(map[string]any)
	if change["target_type"] != "team" || change["name"] != "Valborgskommittén" || change["permission"] != "view" {
		t.Errorf("unexpected change metadata: %+v", change)
	}
}

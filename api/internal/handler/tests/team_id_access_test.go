package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// TestBookingTeamAccess_UsesTeamIDNotName covers the collision that team names
// are only unique per (group, name, type): a troop and a role sharing a name
// must never grant each other's booking access.
func TestBookingTeamAccess_UsesTeamIDNotName(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountBookingShares(env)

	manager := env.ClientAs("manager-equipment")

	_, err := env.Pool.Exec(t.Context(), `
		INSERT INTO teams (group_id, name, type, access_level) VALUES
			('766', 'Dubbletten', 'troop', 'book'),
			('766', 'Dubbletten', 'role', 'trusted');
	`)
	if err != nil {
		t.Fatalf("seed same-name teams: %v", err)
	}

	teamIDByType := func(teamType string) string {
		t.Helper()
		resp, err := manager.Get("/api/v1/teams")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var teams []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&teams)
		for _, team := range teams {
			if team["name"] == "Dubbletten" && team["type"] == teamType {
				return team["id"].(string)
			}
		}
		t.Fatalf("team Dubbletten/%s not found", teamType)
		return ""
	}

	troopID := teamIDByType("troop")
	roleID := teamIDByType("role")
	bookingID := createBookingWithDates(t, manager, troopID, nextYear+"-11-01", nextYear+"-11-03")

	claimsFor := func(memberID, teamID, teamType string) *testutil.TestClient {
		return env.ClientWithClaims(auth.Claims{
			MemberID:  memberID,
			GroupID:   "766",
			Name:      memberID,
			MaxAccess: auth.AccessBook,
			Teams: []auth.TeamMembership{{
				TeamID:      teamID,
				TeamName:    "Dubbletten",
				TeamType:    teamType,
				AccessLevel: auth.AccessBook,
			}},
		})
	}

	troopMember := claimsFor("u-dubbletten-troop", troopID, "troop")
	roleMember := claimsFor("u-dubbletten-role", roleID, "role")

	t.Run("member of the owning team has access", func(t *testing.T) {
		detail := bookingDetail(t, troopMember, bookingID)
		if detail["caller_access"] != "manager" {
			t.Errorf("expected caller_access manager, got %v", detail["caller_access"])
		}
	})

	t.Run("same-name team of another type is denied", func(t *testing.T) {
		resp, err := roleMember.Get("/api/v1/bookings/" + bookingID)
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusForbidden)

		resp, err = roleMember.Get("/api/v1/bookings")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var bookings []map[string]any
		json.NewDecoder(bytes.NewReader(body)).Decode(&bookings)
		for _, b := range bookings {
			if b["id"] == bookingID {
				t.Error("same-name team of another type must not see the booking")
			}
		}
	})

	t.Run("team share still grants access by ID", func(t *testing.T) {
		addShare(t, manager, bookingID, map[string]any{"team_id": roleID, "permission": "view"})
		detail := bookingDetail(t, roleMember, bookingID)
		if detail["caller_access"] != "view" {
			t.Errorf("expected caller_access view after ID-based share, got %v", detail["caller_access"])
		}
	})
}

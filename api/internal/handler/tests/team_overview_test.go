package tests

import (
	"context"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

const overviewPath = "/api/v1/teams/overview"

func getList(t *testing.T, client *testutil.TestClient, path string) []map[string]any {
	t.Helper()
	resp, err := client.Get(path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	wantStatus(t, resp.StatusCode, http.StatusOK, body)
	return decodeList(t, body)
}

func overviewOf(t *testing.T, client *testutil.TestClient, name string) map[string]any {
	t.Helper()
	for _, team := range getList(t, client, overviewPath) {
		if team["name"] == name {
			return team
		}
	}
	t.Fatalf("team %q not in the overview", name)
	return nil
}

// signIn upserts the personas as users, as their first request would.
func signIn(t *testing.T, env *testutil.TestEnv, personas ...string) {
	t.Helper()
	for _, p := range personas {
		getList(t, env.ClientAs(p), "/api/v1/teams")
	}
}

// letScoutsBook makes scout-flaskpost a member of the troop, which a scout
// without a role only is while the troop lets its members book.
func letScoutsBook(t *testing.T, env *testutil.TestEnv) {
	t.Helper()
	if _, err := env.Pool.Exec(context.Background(),
		`UPDATE teams SET members_can_book = true WHERE group_id = '766' AND name = 'Flaskpostorné'`); err != nil {
		t.Fatal(err)
	}
}

func memberNames(members []map[string]any) []string {
	names := []string{}
	for _, m := range members {
		names = append(names, m["name"].(string))
	}
	return names
}

func TestTeamOverview(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
	})
	manager := env.ClientAs("manager-equipment")
	letScoutsBook(t, env)
	signIn(t, env, "scout-flaskpost", "leader-flaskpost", "project-unit-leader", "other-kar-leader")

	exec := func(t *testing.T, sql string, args ...any) {
		t.Helper()
		if _, err := env.Pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	flaskpost := getTeamID(t, manager, "Flaskpostorné")
	yggdrasil := getTeamID(t, manager, "Yggdrasil")
	otherTeam := getTeamID(t, env.ClientAs("other-kar-leader"), "Avdelning 1")

	// logSend writes a delivery to a team channel, as the dispatcher does.
	logSend := func(t *testing.T, teamID, channel, status, errText string) {
		t.Helper()
		sentinel := map[string]string{"email": "broadcast:", "gchat": "gchat:"}[channel] + teamID
		exec(t, `INSERT INTO notification_log (group_id, user_id, event_type, entity_id, channel, status, error)
			VALUES ('766', $1, 'booking_confirmed', gen_random_uuid(), $2, $3, NULLIF($4, ''))`,
			sentinel, channel, status, errText)
	}
	channel := func(t *testing.T, team, name string) map[string]any {
		t.Helper()
		return overviewOf(t, manager, team)[name].(map[string]any)
	}
	wantState := func(t *testing.T, team, name string, connected, used bool, failure string) {
		t.Helper()
		got := channel(t, team, name)
		var gotFailure string
		if f, ok := got["failure"].(map[string]any); ok {
			gotFailure = f["error"].(string)
			if f["at"] == "" {
				t.Errorf("%s %s: expected a time on the failure", team, name)
			}
		}
		if got["connected"] != connected || got["used"] != used || gotFailure != failure {
			t.Errorf("%s %s: expected connected=%v used=%v failure=%q, got %v", team, name, connected, used, failure, got)
		}
	}

	t.Run("only equipment managers", func(t *testing.T) {
		for _, persona := range []string{"leader-flaskpost", "scout-flaskpost", "other-kar-leader"} {
			client := env.ClientAs(persona)
			want(t, client, "GET", overviewPath, nil, http.StatusForbidden)
			want(t, client, "GET", "/api/v1/teams/"+flaskpost+"/members", nil, http.StatusForbidden)
		}
	})

	t.Run("fields and member counts", func(t *testing.T) {
		exec(t, `INSERT INTO team_claim_mappings (group_id, team_id, claim_scope, claim_id) VALUES ('766', $1, 'troop', '123')`, flaskpost)
		team := overviewOf(t, manager, "Flaskpostorné")
		if team["type"] != "troop" || team["access_level"] != "book" || team["members_can_book"] != true || team["member_count"] != float64(2) {
			t.Errorf("unexpected team: %v", team)
		}
		if mappings := team["claim_mappings"].([]any); len(mappings) != 1 || mappings[0].(map[string]any)["claim_id"] != "123" {
			t.Errorf("unexpected claim mappings: %v", mappings)
		}
		if got := overviewOf(t, manager, "Spindlarna")["member_count"]; got != float64(0) {
			t.Errorf("expected an empty team, got %v members", got)
		}
		// project-unit-leader also belongs to a team in the other group.
		if got := overviewOf(t, manager, "Yggdrasil")["member_count"]; got != float64(1) {
			t.Errorf("expected 1 member, got %v", got)
		}
	})

	t.Run("role holders first, without email addresses", func(t *testing.T) {
		members := getList(t, manager, "/api/v1/teams/"+flaskpost+"/members")
		if got := memberNames(members); !slices.Equal(got, []string{"Fredrik Flaskpost", "Ellen Flaskpost"}) {
			t.Fatalf("unexpected order: %v", got)
		}
		if members[0]["member_only"] != false || members[1]["member_only"] != true {
			t.Errorf("unexpected member_only flags: %v", members)
		}
		for _, m := range members {
			if _, ok := m["email"]; ok {
				t.Errorf("members must not carry email addresses: %v", m)
			}
		}
	})

	t.Run("group isolation", func(t *testing.T) {
		for _, team := range getList(t, manager, overviewPath) {
			if team["id"] == otherTeam {
				t.Errorf("another group's team in the overview: %v", team)
			}
		}
		want(t, manager, "GET", "/api/v1/teams/"+otherTeam+"/members", nil, http.StatusNotFound)
		want(t, manager, "GET", "/api/v1/teams/00000000-0000-0000-0000-000000000000/members", nil, http.StatusNotFound)
		want(t, manager, "GET", "/api/v1/teams/nonsense/members", nil, http.StatusBadRequest)
	})

	settingsPath := "/api/v1/teams/" + yggdrasil + "/notification-settings"
	setEmail := func(t *testing.T, address string) {
		t.Helper()
		want(t, manager, "PUT", settingsPath, map[string]any{"notification_email": address}, http.StatusNoContent)
	}

	t.Run("channel states", func(t *testing.T) {
		exec(t, `UPDATE group_settings SET default_gruppkanal_channels = '{email}' WHERE group_id = '766'`)
		wantState(t, "Yggdrasil", "email", false, false, "")
		wantState(t, "Yggdrasil", "gchat", false, false, "")

		// Inherits the group default.
		exec(t, `UPDATE teams SET notification_email = 'avd@test.example', gchat_space_id = 'spaces/abc' WHERE id = $1`, yggdrasil)
		wantState(t, "Yggdrasil", "email", true, true, "")
		wantState(t, "Yggdrasil", "gchat", true, false, "")

		exec(t, `UPDATE teams SET gruppkanal_channels = '{gchat}' WHERE id = $1`, yggdrasil)
		wantState(t, "Yggdrasil", "email", true, false, "")
		wantState(t, "Yggdrasil", "gchat", true, true, "")
		exec(t, `UPDATE teams SET gruppkanal_channels = '{email,gchat}' WHERE id = $1`, yggdrasil)
	})

	t.Run("the latest delivery decides the failure", func(t *testing.T) {
		logSend(t, yggdrasil, "email", "failed", "mailbox unavailable")
		wantState(t, "Yggdrasil", "email", true, true, "mailbox unavailable")
		wantState(t, "Yggdrasil", "gchat", true, true, "")

		logSend(t, yggdrasil, "email", "skipped", "")
		wantState(t, "Yggdrasil", "email", true, true, "mailbox unavailable")

		logSend(t, yggdrasil, "email", "sent", "")
		wantState(t, "Yggdrasil", "email", true, true, "")
		logSend(t, yggdrasil, "email", "skipped", "")
		wantState(t, "Yggdrasil", "email", true, true, "")
	})

	t.Run("a failure for a previous address is forgotten", func(t *testing.T) {
		logSend(t, yggdrasil, "email", "failed", "no such user")
		setEmail(t, "avd@test.example")
		wantState(t, "Yggdrasil", "email", true, true, "no such user")

		setEmail(t, "new@test.example")
		wantState(t, "Yggdrasil", "email", true, true, "")
		logSend(t, yggdrasil, "email", "failed", "still no such user")
		wantState(t, "Yggdrasil", "email", true, true, "still no such user")

		// Removing and re-adding is a change too.
		setEmail(t, "")
		wantState(t, "Yggdrasil", "email", false, false, "")
		setEmail(t, "new@test.example")
		wantState(t, "Yggdrasil", "email", true, true, "")

		logSend(t, yggdrasil, "email", "failed", "old address")
		if err := env.Queries.SetTeamNotificationEmail(context.Background(), db.SetTeamNotificationEmailParams{
			ID: parseTestUUID(t, yggdrasil), GroupID: "766", NotificationEmail: pgtype.Text{String: "seeded@test.example", Valid: true},
		}); err != nil {
			t.Fatal(err)
		}
		wantState(t, "Yggdrasil", "email", true, true, "")
	})

	t.Run("a failure for a previous chat space is forgotten", func(t *testing.T) {
		link := func(t *testing.T, space string) {
			t.Helper()
			if err := env.Queries.SetTeamGchatSpace(context.Background(), db.SetTeamGchatSpaceParams{
				ID: parseTestUUID(t, yggdrasil), GroupID: "766", GchatSpaceID: pgtype.Text{String: space, Valid: true},
			}); err != nil {
				t.Fatal(err)
			}
		}
		logSend(t, yggdrasil, "gchat", "failed", "bot removed")
		link(t, "spaces/abc")
		wantState(t, "Yggdrasil", "gchat", true, true, "bot removed")
		link(t, "spaces/def")
		wantState(t, "Yggdrasil", "gchat", true, true, "")

		logSend(t, yggdrasil, "gchat", "failed", "bot removed")
		want(t, manager, "DELETE", "/api/v1/teams/"+yggdrasil+"/gchat-space", nil, http.StatusNoContent)
		link(t, "spaces/def")
		wantState(t, "Yggdrasil", "gchat", true, true, "")

		logSend(t, yggdrasil, "gchat", "failed", "bot removed")
		if err := env.Queries.ClearAllGchatSpacesForGroup(context.Background(), "766"); err != nil {
			t.Fatal(err)
		}
		wantState(t, "Yggdrasil", "gchat", false, false, "")
		link(t, "spaces/def")
		wantState(t, "Yggdrasil", "gchat", true, true, "")
	})
}

func TestTeamOverviewDemoMode(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/teams", (&handler.TeamHandler{
			Q: env.Queries, DemoMode: true,
			PersonaIDs: map[string]bool{"3000006": true},
		}).Routes())
	})
	manager := env.ClientAs("manager-equipment")
	letScoutsBook(t, env)
	signIn(t, env, "scout-flaskpost", "leader-flaskpost")

	team := overviewOf(t, manager, "Flaskpostorné")
	if team["member_count"] != float64(1) {
		t.Errorf("expected only the persona to be counted, got %v", team["member_count"])
	}
	members := getList(t, manager, "/api/v1/teams/"+team["id"].(string)+"/members")
	if got := memberNames(members); !slices.Equal(got, []string{"Fredrik Flaskpost"}) {
		t.Errorf("expected only the persona, got %v", got)
	}
}

func parseTestUUID(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTeamListLeavesOutSettings(t *testing.T) {
	e := setupScoutEnv(t)
	want(t, e.manager, "PUT", "/api/v1/teams/"+e.yggdrasilID+"/notification-settings",
		map[string]any{"notification_email": "ygg@test.example"}, http.StatusNoContent)
	for _, team := range getList(t, e.member(t, "5000001", troop()), "/api/v1/teams") {
		for _, field := range []string{"notification_email", "notification_prefs", "gchat_space_id", "gruppkanal_channels"} {
			if _, ok := team[field]; ok {
				t.Errorf("%v: %s is visible to every member", team["name"], field)
			}
		}
	}
}

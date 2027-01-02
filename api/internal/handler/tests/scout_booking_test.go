package tests

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// scoutEnv serves the API with both dev personas and real JWT validation, so
// that the token's memberships claim is exercised end to end.
type scoutEnv struct {
	*testutil.TestEnv
	key         *rsa.PrivateKey
	manager     *testutil.TestClient
	yggdrasilID string
}

const yggdrasilTroopID = "17443"

func setupScoutEnv(t *testing.T) *scoutEnv {
	t.Helper()
	env := testutil.SetupTestEnv(t)

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": "test", "use": "sig", "alg": "RS256",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(jwks.Close)

	env.Router.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.Middleware(auth.MiddlewareConfig{
			DevMode:      true,
			PersonasPath: "../../../../dev-personas.json",
			JWKSURL:      jwks.URL,
			Resolver:     &handler.DBTeamResolver{Q: env.Queries},
		}))
		r.Use(handler.UpsertUserMiddleware(env.Queries))
		perms := handler.NewPermissionCache(env.Queries)
		r.Mount("/me", (&handler.MeHandler{Q: env.Queries, Perms: perms, NotifPrefs: &handler.NotificationPrefsHandler{Q: env.Queries}}).Routes())
		r.Mount("/users", (&handler.UserHandler{Q: env.Queries, Perms: perms}).Routes())
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
	})

	e := &scoutEnv{TestEnv: env, key: key, manager: env.ClientAs("manager-equipment")}
	e.yggdrasilID = getTeamID(t, e.manager, "Yggdrasil")
	e.mapClaim(t, "766", e.yggdrasilID, "troop", yggdrasilTroopID)
	return e
}

func (e *scoutEnv) mapClaim(t *testing.T, groupID, teamID, scope, claimID string) {
	t.Helper()
	if _, err := e.Pool.Exec(t.Context(),
		`INSERT INTO team_claim_mappings (group_id, team_id, claim_scope, claim_id) VALUES ($1, $2, $3, $4)`,
		groupID, teamID, scope, claimID); err != nil {
		t.Fatal(err)
	}
}

// setTeam updates a team as its group's manager.
func (e *scoutEnv) setTeam(t *testing.T, teamID string, fields map[string]any) {
	t.Helper()
	want(t, e.manager, "PUT", "/api/v1/teams/"+teamID, fields, http.StatusOK)
}

// member returns a client for a token with the given troop entries and group roles.
func (e *scoutEnv) member(t *testing.T, memberID string, troops map[string]any, groupRoles ...string) *testutil.TestClient {
	t.Helper()
	roles := []map[string]any{}
	for i, key := range groupRoles {
		roles = append(roles, map[string]any{"id": i + 1, "key": key, "name": key})
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"preferred_username": "scoutnet|" + memberID,
		"name":               "Member " + memberID,
		"email":              memberID + "@test.example",
		"iat":                time.Now().Unix(),
		"exp":                time.Now().Add(time.Hour).Unix(),
		"memberships": map[string]any{
			"groups": map[string]any{"766": map[string]any{"name": "Mälarscouterna", "roles": roles}},
			"troops": troops,
		},
	})
	token.Header["kid"] = "test"
	signed, err := token.SignedString(e.key)
	if err != nil {
		t.Fatal(err)
	}
	return e.ClientWithToken(signed)
}

// troop is one troop entry in the token; roleless when no role is given.
func troop(roles ...string) map[string]any {
	list := []map[string]any{}
	for i, key := range roles {
		list = append(list, map[string]any{"id": i + 1, "key": key, "name": key})
	}
	return map[string]any{yggdrasilTroopID: map[string]any{"name": "Yggdrasil", "groupId": 766, "roles": list}}
}

// want performs a request, checks the status and returns the decoded object.
func want(t *testing.T, client *testutil.TestClient, method, path string, body any, status int) map[string]any {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	resp, err := client.Do(method, path, reader)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != status {
		t.Fatalf("%s %s: expected %d, got %d: %s", method, path, status, resp.StatusCode, raw)
	}
	var out map[string]any
	json.Unmarshal(raw, &out) //nolint:errcheck // not every response is an object
	return out
}

type meTeam struct {
	TeamName    string `json:"team_name"`
	AccessLevel string `json:"access_level"`
	MemberOnly  bool   `json:"member_only"`
}

func meAccess(t *testing.T, client *testutil.TestClient) (teams []meTeam, maxAccess string) {
	t.Helper()
	resp, err := client.Get("/api/v1/me")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var me struct {
		Teams     []meTeam `json:"teams"`
		MaxAccess string   `json:"max_access"`
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/me: %d", resp.StatusCode)
	}
	json.NewDecoder(resp.Body).Decode(&me)
	return me.Teams, me.MaxAccess
}

func teamBookingBody(teamID string) map[string]any {
	return map[string]any{
		"start_date": nextYear + "-06-01", "end_date": nextYear + "-06-05",
		"used_by_team_id": teamID, "title": "Hajk",
	}
}

func (e *scoutEnv) lowArticle(t *testing.T, name string) string {
	t.Helper()
	locID, catID := seedIDs(t, e.manager)
	return want(t, e.manager, "POST", "/api/v1/articles", map[string]any{
		"commercial_name": name, "common_name": name + " 1", "category_id": catID,
		"location_id": locID, "individually_tracked": true, "approval_level": "low",
	}, http.StatusCreated)["id"].(string)
}

func TestScoutMembershipFromToken(t *testing.T) {
	e := setupScoutEnv(t)

	t.Run("no membership while the team does not let members book", func(t *testing.T) {
		teams, maxAccess := meAccess(t, e.member(t, "5000001", troop()))
		if len(teams) != 0 || maxAccess != "view" {
			t.Fatalf("got teams %+v, max %q", teams, maxAccess)
		}
	})

	e.setTeam(t, e.yggdrasilID, map[string]any{"members_can_book": true})

	t.Run("roles empty, null and missing are all a plain member", func(t *testing.T) {
		for name, entry := range map[string]map[string]any{
			"empty":   {"name": "Yggdrasil", "groupId": 766, "roles": []any{}},
			"null":    {"name": "Yggdrasil", "groupId": 766, "roles": nil},
			"missing": {"name": "Yggdrasil", "groupId": 766},
		} {
			teams, maxAccess := meAccess(t, e.member(t, "5000002", map[string]any{yggdrasilTroopID: entry}))
			if len(teams) != 1 || !teams[0].MemberOnly || teams[0].AccessLevel != "book" || maxAccess != "book" {
				t.Errorf("roles %s: got teams %+v, max %q", name, teams, maxAccess)
			}
		}
	})

	t.Run("capped at book for trusted and manager teams, never for view", func(t *testing.T) {
		for level, wantTeams := range map[string]int{"trusted": 1, "manager": 1, "view": 0} {
			e.setTeam(t, e.yggdrasilID, map[string]any{"access_level": level})
			scout := e.member(t, "5000002", troop())
			teams, maxAccess := meAccess(t, scout)
			if len(teams) != wantTeams || (wantTeams == 1 && (teams[0].AccessLevel != "book" || maxAccess != "book")) {
				t.Errorf("%s team: got teams %+v, max %q", level, teams, maxAccess)
			}
		}
		// A leader keeps the team's level.
		e.setTeam(t, e.yggdrasilID, map[string]any{"access_level": "trusted"})
		teams, _ := meAccess(t, e.member(t, "5000003", troop("leader")))
		if len(teams) != 1 || teams[0].MemberOnly || teams[0].AccessLevel != "trusted" {
			t.Errorf("leader: got teams %+v", teams)
		}
		// Others see the scout's affiliation marked and capped.
		meAccess(t, e.member(t, "5000002", troop()))
		profile := want(t, e.manager, "GET", "/api/v1/users/5000002", nil, http.StatusOK)
		affiliations := profile["teams"].([]any)
		if len(affiliations) != 1 {
			t.Fatalf("affiliations: %v", affiliations)
		}
		a := affiliations[0].(map[string]any)
		if a["member_only"] != true || a["access_level"] != "book" {
			t.Errorf("affiliation: %v", a)
		}
	})

	t.Run("a role wins over a roleless claim on the same team", func(t *testing.T) {
		e.mapClaim(t, "766", e.yggdrasilID, "troop", "555")
		e.mapClaim(t, "766", e.yggdrasilID, "group", "yggdrasil_helper")
		roleless := map[string]any{"name": "Yggdrasil", "groupId": 766, "roles": []any{}}
		// Troop entries come in no fixed order, so try a few times.
		for range 10 {
			twoTroops := troop("leader")
			twoTroops["555"] = roleless
			teams, _ := meAccess(t, e.member(t, "5000004", twoTroops))
			if len(teams) != 1 || teams[0].MemberOnly || teams[0].AccessLevel != "trusted" {
				t.Fatalf("two troop claims: got %+v", teams)
			}
		}
		teams, _ := meAccess(t, e.member(t, "5000004", troop(), "yggdrasil_helper"))
		if len(teams) != 1 || teams[0].MemberOnly {
			t.Fatalf("group role and roleless troop: got %+v", teams)
		}
	})

	t.Run("a roleless claim never creates a team", func(t *testing.T) {
		unknown := map[string]any{"777": map[string]any{"name": "Okänd", "groupId": 766, "roles": []any{}}}
		if teams, _ := meAccess(t, e.member(t, "5000005", unknown)); len(teams) != 0 {
			t.Fatalf("got %+v", teams)
		}
		var n int
		if err := e.Pool.QueryRow(t.Context(), `SELECT count(*) FROM teams WHERE name = 'Okänd'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("team was auto-created")
		}
	})
}

func TestScoutRights(t *testing.T) {
	e := setupScoutEnv(t)
	e.setTeam(t, e.yggdrasilID, map[string]any{"members_can_book": true})
	scout := e.member(t, "5000001", troop())
	leader := e.member(t, "5000002", troop("leader"))
	teamPath := "/api/v1/teams/" + e.yggdrasilID

	t.Run("books for the team and sees its other bookings", func(t *testing.T) {
		leaders := want(t, leader, "POST", "/api/v1/bookings", teamBookingBody(e.yggdrasilID), http.StatusCreated)["id"].(string)
		want(t, scout, "POST", "/api/v1/bookings", teamBookingBody(e.yggdrasilID), http.StatusCreated)
		want(t, scout, "GET", "/api/v1/bookings/"+leaders, nil, http.StatusOK)
	})

	t.Run("cannot touch team settings or name", func(t *testing.T) {
		want(t, scout, "GET", teamPath+"/notification-settings", nil, http.StatusForbidden)
		want(t, scout, "PUT", teamPath+"/notification-settings", map[string]any{}, http.StatusForbidden)
		want(t, scout, "PUT", teamPath+"/name", map[string]any{"name": "Scouternas"}, http.StatusForbidden)
		want(t, scout, "PUT", teamPath+"/members-can-book", map[string]any{"members_can_book": false}, http.StatusForbidden)
		want(t, scout, "PUT", teamPath+"/gchat-space", map[string]any{"gchat_space_id": "spaces/X"}, http.StatusForbidden)
		want(t, scout, "DELETE", teamPath+"/gchat-space", nil, http.StatusForbidden)
		want(t, leader, "GET", teamPath+"/notification-settings", nil, http.StatusOK)
		want(t, e.manager, "GET", teamPath+"/notification-settings", nil, http.StatusOK)
	})

	t.Run("only a troop can let its members book, and an omitted field is kept", func(t *testing.T) {
		role := getTeamID(t, e.manager, "Läger")
		want(t, e.manager, "PUT", "/api/v1/teams/"+role, map[string]any{"members_can_book": true}, http.StatusBadRequest)
		want(t, e.manager, "POST", "/api/v1/teams", map[string]any{"name": "R", "type": "role", "members_can_book": true}, http.StatusBadRequest)
		created := want(t, e.manager, "POST", "/api/v1/teams", map[string]any{"name": "Ny", "type": "troop", "members_can_book": true}, http.StatusCreated)
		path := "/api/v1/teams/" + created["id"].(string)
		if got := want(t, e.manager, "PUT", path, map[string]any{"name": "Nyare"}, http.StatusOK); got["members_can_book"] != true {
			t.Errorf("omitted field changed: %v", got)
		}
		if got := want(t, e.manager, "PUT", path, map[string]any{"type": "role"}, http.StatusOK); got["members_can_book"] != false {
			t.Errorf("role team kept members_can_book: %v", got)
		}
		want(t, scout, "PUT", teamPath, map[string]any{"members_can_book": false}, http.StatusForbidden)
	})

	t.Run("stays inside its group", func(t *testing.T) {
		other := env999Team(t, e)
		e.mapClaim(t, "999", other, "troop", yggdrasilTroopID)
		teams, _ := meAccess(t, scout)
		if len(teams) != 1 || teams[0].TeamName != "Yggdrasil" {
			t.Errorf("teams from another group leaked in: %+v", teams)
		}
		want(t, scout, "POST", "/api/v1/bookings", teamBookingBody(other), http.StatusBadRequest)
		want(t, e.manager, "PUT", "/api/v1/teams/"+other, map[string]any{"members_can_book": true}, http.StatusNotFound)
	})
}

func env999Team(t *testing.T, e *scoutEnv) string {
	t.Helper()
	var id string
	if err := e.Pool.QueryRow(t.Context(),
		`UPDATE teams SET members_can_book = true WHERE group_id = '999' AND name = 'Avdelning 1' RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestScoutApproval(t *testing.T) {
	e := setupScoutEnv(t)
	e.setTeam(t, e.yggdrasilID, map[string]any{"members_can_book": true, "access_level": "trusted"})
	scout := e.member(t, "5000001", troop())
	leader := e.member(t, "5000002", troop("leader"))

	booking := func(client *testutil.TestClient, product string) string {
		e.lowArticle(t, product)
		id := want(t, client, "POST", "/api/v1/bookings", teamBookingBody(e.yggdrasilID), http.StatusCreated)["id"].(string)
		want(t, client, "POST", "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": product, "quantity": 1}, http.StatusCreated)
		return id
	}
	submit := func(client *testutil.TestClient, id, status string) {
		t.Helper()
		got := want(t, client, "POST", "/api/v1/bookings/"+id+"/submit", nil, http.StatusOK)
		if got["status"] != status {
			t.Errorf("submit: status %v, want %s", got["status"], status)
		}
	}

	t.Run("scout submit needs approval, leader submit of the same booking does not", func(t *testing.T) {
		id := booking(scout, "Ett")
		path := "/api/v1/bookings/" + id
		if got := want(t, scout, "GET", path, nil, http.StatusOK); got["auto_approves"] != false {
			t.Errorf("scout auto_approves = %v", got["auto_approves"])
		}
		if got := want(t, leader, "GET", path, nil, http.StatusOK); got["auto_approves"] != true {
			t.Errorf("leader auto_approves = %v", got["auto_approves"])
		}
		submit(scout, id, "submitted")
		want(t, leader, "POST", path+"/reopen", nil, http.StatusOK)
		submit(leader, id, "confirmed")
	})

	t.Run("scout editing a leader's booking needs approval on resubmit", func(t *testing.T) {
		id := booking(leader, "Två")
		submit(leader, id, "confirmed")
		want(t, scout, "PUT", "/api/v1/bookings/"+id, map[string]any{"title": "Ändrad"}, http.StatusOK)
		submit(scout, id, "submitted")
	})

	t.Run("an equipment manager is not capped", func(t *testing.T) {
		mgr := e.member(t, "5000009", troop(), "material_responsible")
		e.mapClaim(t, "766", getTeamID(t, e.manager, "Utrustningsgruppen"), "group", "material_responsible")
		submit(mgr, booking(mgr, "Tre"), "confirmed")
	})
}

func TestTeamBookingNeedsBookAccess(t *testing.T) {
	e := setupScoutEnv(t)
	spindlarna := getTeamID(t, e.manager, "Spindlarna")
	// Book access through another team does not help in a view-level one.
	viewer := e.ClientWithClaims(auth.Claims{
		MemberID: "5000010", GroupID: "766", Name: "Viewer", Email: "v@test.example", MaxAccess: auth.AccessBook,
		Teams: []auth.TeamMembership{
			{TeamID: e.yggdrasilID, TeamName: "Yggdrasil", TeamType: "troop", AccessLevel: auth.AccessBook},
			{TeamID: spindlarna, TeamName: "Spindlarna", TeamType: "troop", AccessLevel: auth.AccessView},
		},
	})

	want(t, viewer, "POST", "/api/v1/bookings", teamBookingBody(spindlarna), http.StatusForbidden)
	own := want(t, viewer, "POST", "/api/v1/bookings", teamBookingBody(e.yggdrasilID), http.StatusCreated)["id"].(string)
	want(t, viewer, "PUT", "/api/v1/bookings/"+own, map[string]any{"used_by_team_id": spindlarna}, http.StatusForbidden)

	theirs := want(t, e.manager, "POST", "/api/v1/bookings", teamBookingBody(spindlarna), http.StatusCreated)["id"].(string)
	want(t, viewer, "POST", "/api/v1/bookings/"+theirs+"/copy", nil, http.StatusForbidden)
	// Resending the unchanged team is not a reassignment.
	want(t, viewer, "PUT", "/api/v1/bookings/"+theirs, map[string]any{"title": "Ny", "used_by_team_id": spindlarna}, http.StatusOK)

}

func TestTeamBookingNeedsGroupBookingRole(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountAll(env)
	if _, err := env.Pool.Exec(t.Context(), `UPDATE group_settings SET booking_role = 'trusted' WHERE group_id = '766'`); err != nil {
		t.Fatal(err)
	}
	yggdrasil := getTeamID(t, env.ClientAs("manager-equipment"), "Yggdrasil")
	want(t, env.ClientAs("leader-yggdrasil"), "POST", "/api/v1/bookings", teamBookingBody(yggdrasil), http.StatusForbidden)
}

func TestScoutNotifications(t *testing.T) {
	e := setupScoutEnv(t)
	flaskpostID := getTeamID(t, e.manager, "Flaskpostorné")
	e.setTeam(t, flaskpostID, map[string]any{"members_can_book": true})
	if _, err := e.Pool.Exec(t.Context(),
		`UPDATE teams SET notification_email = 'avd@test.example', gruppkanal_channels = '{email}' WHERE id = $1`,
		flaskpostID); err != nil {
		t.Fatal(err)
	}
	// The dev persona resolves to the same kind of membership as a token.
	scout := e.ClientAs("scout-flaskpost")
	if teams, _ := meAccess(t, scout); len(teams) != 1 || !teams[0].MemberOnly {
		t.Fatalf("scout persona: %+v", teams)
	}
	leader := e.ClientAs("leader-flaskpost")
	meAccess(t, leader)

	// send creates a booking and returns who heard of its confirmation.
	send := func(client *testutil.TestClient) []string {
		t.Helper()
		created := want(t, client, "POST", "/api/v1/bookings", teamBookingBody(flaskpostID), http.StatusCreated)
		var id pgtype.UUID
		if err := id.Scan(created["id"].(string)); err != nil {
			t.Fatal(err)
		}
		row, err := e.Queries.GetBooking(t.Context(), db.GetBookingParams{ID: id, GroupID: "766"})
		if err != nil {
			t.Fatal(err)
		}
		n := &notifications.CapturingNotifier{}
		notifications.SendBookingSubmitted(t.Context(), e.Queries, n, notifications.NoopNotifier{}, db.Booking{
			ID: row.ID, GroupID: "766", CreatedBy: row.CreatedBy, UsedByTeamID: row.UsedByTeamID,
			StartDate: row.StartDate, EndDate: row.EndDate, Title: row.Title, Status: "confirmed",
		}, notifications.Submission{}, "http://test.example")
		return recipientEmails(n.Messages())
	}
	has := func(list []string, addr string) bool {
		for _, a := range list {
			if a == addr {
				return true
			}
		}
		return false
	}

	own := send(scout)
	if !has(own, "avd@test.example") || !has(own, "ellen@example.com") || has(own, "fredrik@example.com") {
		t.Errorf("scout's own booking: got %v", own)
	}
	if others := send(leader); has(others, "ellen@example.com") {
		t.Errorf("scout heard about a leader's booking: %v", others)
	}

	if err := e.Queries.SetUserNotificationPrefs(t.Context(), db.SetUserNotificationPrefsParams{
		ID: "3000009", GroupID: "766",
		NotificationPrefs: []byte(`{"booking_confirmed":{"personal_email_policy":"never"}}`),
	}); err != nil {
		t.Fatal(err)
	}
	if muted := send(scout); has(muted, "ellen@example.com") {
		t.Errorf("never preference ignored: %v", muted)
	}
}

func TestLeaderSetsMembersCanBook(t *testing.T) {
	e := setupScoutEnv(t)
	leader := e.member(t, "5000001", troop("leader"))
	path := "/api/v1/teams/" + e.yggdrasilID + "/members-can-book"
	allow := map[string]any{"members_can_book": true}

	scoutTeams := func() int {
		teams, _ := meAccess(t, e.member(t, "5000002", troop()))
		return len(teams)
	}

	t.Run("a leader turns it on and off for the own team", func(t *testing.T) {
		want(t, leader, "PUT", path, allow, http.StatusOK)
		me := want(t, leader, "GET", "/api/v1/me", nil, http.StatusOK)
		if me["teams"].([]any)[0].(map[string]any)["members_can_book"] != true {
			t.Errorf("/me does not show the choice: %v", me["teams"])
		}
		if n := scoutTeams(); n != 1 {
			t.Errorf("scout has %d teams after turning it on", n)
		}
		want(t, leader, "PUT", path, map[string]any{"members_can_book": false}, http.StatusOK)
		if n := scoutTeams(); n != 0 {
			t.Errorf("scout has %d teams after turning it off", n)
		}
	})

	t.Run("managers may, leaders of other teams may not", func(t *testing.T) {
		want(t, e.manager, "PUT", path, allow, http.StatusOK)
		other := "/api/v1/teams/" + getTeamID(t, e.manager, "Spindlarna") + "/members-can-book"
		want(t, leader, "PUT", other, allow, http.StatusForbidden)
	})

	t.Run("only a troop, and only with a value", func(t *testing.T) {
		role := "/api/v1/teams/" + getTeamID(t, e.manager, "Utrustningsgruppen") + "/members-can-book"
		want(t, e.manager, "PUT", role, allow, http.StatusBadRequest)
		want(t, leader, "PUT", path, map[string]any{}, http.StatusBadRequest)
	})
}

func TestScoutIsNeverTrustedWithoutMembership(t *testing.T) {
	e := setupScoutEnv(t)
	e.setTeam(t, e.yggdrasilID, map[string]any{"members_can_book": true, "access_level": "trusted"})
	leader := e.member(t, "5000002", troop("leader"))
	other := want(t, e.manager, "POST", "/api/v1/teams", map[string]any{
		"name": "Annan", "type": "troop", "access_level": "book", "members_can_book": true,
	}, http.StatusCreated)["id"].(string)
	e.mapClaim(t, "766", other, "troop", "888")

	draft := func(t *testing.T, owner *testutil.TestClient, month string) string {
		t.Helper()
		body := teamBookingBody(e.yggdrasilID)
		body["start_date"], body["end_date"] = nextYear+"-"+month+"-01", nextYear+"-"+month+"-03"
		id := want(t, owner, "POST", "/api/v1/bookings", body, http.StatusCreated)["id"].(string)
		article := "Yxa " + month
		e.lowArticle(t, article)
		want(t, owner, "POST", "/api/v1/bookings/"+id+"/items",
			map[string]any{"commercial_name": article, "quantity": 1}, http.StatusCreated)
		return id
	}
	submit := func(t *testing.T, client *testutil.TestClient, id, status string) {
		t.Helper()
		if got := want(t, client, "POST", "/api/v1/bookings/"+id+"/submit", nil, http.StatusOK)["status"]; got != status {
			t.Errorf("expected %s, got %v", status, got)
		}
	}

	t.Run("edit share with a scout of another team", func(t *testing.T) {
		scout := e.member(t, "5000009", map[string]any{"888": map[string]any{"name": "Annan", "groupId": 766, "roles": []any{}}})
		meAccess(t, scout)
		for month, share := range map[string]map[string]any{
			"03": {"team_id": other, "permission": "edit"},
			"04": {"user_id": "5000009", "permission": "edit"},
		} {
			id := draft(t, leader, month)
			want(t, leader, "POST", "/api/v1/bookings/"+id+"/shares", share, http.StatusCreated)
			submit(t, scout, id, "submitted")
		}
	})

	t.Run("own draft after the team stopped letting scouts book", func(t *testing.T) {
		scout := e.member(t, "5000001", troop())
		id := draft(t, scout, "05")
		e.setTeam(t, e.yggdrasilID, map[string]any{"members_can_book": false})
		submit(t, scout, id, "submitted")
	})

	t.Run("a leader of the team is still trusted", func(t *testing.T) {
		submit(t, leader, draft(t, leader, "06"), "confirmed")
	})
}

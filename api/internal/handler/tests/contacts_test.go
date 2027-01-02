package tests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// seedContactUsers inserts a mix of manager-level users (with and without a
// notification email, and one in two manager teams), a regular book-level user
// who belongs to a manager team, an empty manager team, and a manager in
// another group, and gives the group's manager team a shared mailbox.
func seedContactUsers(t *testing.T, env *testutil.TestEnv) {
	t.Helper()

	_, err := env.Pool.Exec(t.Context(), `
		UPDATE teams SET notification_email = 'utrustning@example.com'
		WHERE group_id = '766' AND name = 'Utrustningsgruppen';

		INSERT INTO teams (group_id, name, type, access_level) VALUES
			('766', 'Kansliet', 'role', 'manager');

		INSERT INTO teams (group_id, name, type, access_level, notification_email) VALUES
			('999', 'Annans utrustningsgrupp', 'role', 'manager', 'annan@other.example.com');

		INSERT INTO users (id, group_id, name, email, picture, max_access_level, team_ids, notification_email) VALUES
			('3000002', '766', 'Gillis Utrustning', 'gillis@example.com', 'https://example.com/gillis.png', 'manager',
			 ARRAY[(SELECT id FROM teams WHERE group_id = '766' AND name = 'Utrustningsgruppen')],
			 'gillis.notify@example.com'),
			('3000004', '766', 'Teo IT-Yggdrasil', 'teo@example.com', NULL, 'manager',
			 ARRAY[(SELECT id FROM teams WHERE group_id = '766' AND name = 'IT-gruppen'),
			       (SELECT id FROM teams WHERE group_id = '766' AND name = 'Yggdrasil')],
			 NULL),
			('3000006', '766', 'Fredrik Flaskpost', 'fredrik@example.com', NULL, 'book',
			 ARRAY[(SELECT id FROM teams WHERE group_id = '766' AND name = 'Utrustningsgruppen')],
			 NULL),
			('3000099', '766', 'Tom Adress', '', NULL, 'manager',
			 ARRAY[(SELECT id FROM teams WHERE group_id = '766' AND name = 'Utrustningsgruppen')],
			 NULL),
			('3000010', '766', 'Multi Medlem', 'multi@example.com', NULL, 'manager',
			 ARRAY[(SELECT id FROM teams WHERE group_id = '766' AND name = 'Utrustningsgruppen'),
			       (SELECT id FROM teams WHERE group_id = '766' AND name = 'IT-gruppen')],
			 NULL),
			('4999999', '999', 'Annan Manager', 'annan@other.example.com', NULL, 'manager',
			 ARRAY[(SELECT id FROM teams WHERE group_id = '999' AND name = 'Annans utrustningsgrupp')],
			 NULL);

		UPDATE users SET role_team_ids = team_ids
	`)
	if err != nil {
		t.Fatalf("seed contact users: %v", err)
	}
}

type contactPerson struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Picture *string `json:"picture"`
	Email   string  `json:"email"`
}

type contactTeam struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Type              string          `json:"type"`
	NotificationEmail string          `json:"notification_email"`
	Members           []contactPerson `json:"members"`
}

type contactsResponse struct {
	Teams []contactTeam `json:"teams"`
}

func findContactTeam(t *testing.T, contacts contactsResponse, name string) contactTeam {
	t.Helper()
	for _, team := range contacts.Teams {
		if team.Name == name {
			return team
		}
	}
	t.Fatalf("team %q not in contacts response", name)
	return contactTeam{}
}

func findContactMember(t *testing.T, team contactTeam, id string) contactPerson {
	t.Helper()
	for _, member := range team.Members {
		if member.ID == id {
			return member
		}
	}
	t.Fatalf("member %q not in team %q", id, team.Name)
	return contactPerson{}
}

func TestManagerContacts(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{
			Q:     env.Queries,
			Pool:  env.Pool,
			Perms: handler.NewPermissionCache(env.Queries),
		}).Routes())
	})
	seedContactUsers(t, env)

	loadContacts := func(t *testing.T, client *testutil.TestClient) (contactsResponse, []byte) {
		t.Helper()
		resp, err := client.Get("/api/v1/group-settings/contacts")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		var contacts contactsResponse
		if err := json.Unmarshal(body, &contacts); err != nil {
			t.Fatal(err)
		}
		return contacts, body
	}

	t.Run("plain book-level member sees every manager team and its members", func(t *testing.T) {
		contacts, body := loadContacts(t, env.ClientAs("leader-yggdrasil"))
		if contacts.Teams == nil {
			t.Fatal("teams must be an array, not null")
		}

		if len(contacts.Teams) != 3 {
			t.Fatalf("expected 3 manager teams, got %d: %s", len(contacts.Teams), body)
		}
		if contacts.Teams[0].Name != "IT-gruppen" ||
			contacts.Teams[1].Name != "Kansliet" ||
			contacts.Teams[2].Name != "Utrustningsgruppen" {
			t.Errorf("expected teams ordered by name, got %+v", contacts.Teams)
		}

		// Team without a shared address: still present, email is empty.
		it := findContactTeam(t, contacts, "IT-gruppen")
		if it.NotificationEmail != "" {
			t.Errorf("expected empty notification_email, got %q", it.NotificationEmail)
		}
		if it.Type != "role" || it.ID == "" {
			t.Errorf("unexpected IT-gruppen fields: %+v", it)
		}
		if len(it.Members) != 2 || it.Members[0].Name != "Multi Medlem" || it.Members[1].Name != "Teo IT-Yggdrasil" {
			t.Errorf("expected members ordered by name, got %+v", it.Members)
		}

		// Team with no members: present with an empty (non-null) member list.
		kansli := findContactTeam(t, contacts, "Kansliet")
		if kansli.Members == nil {
			t.Error("members must be an array, not null")
		}
		if len(kansli.Members) != 0 || kansli.NotificationEmail != "" {
			t.Errorf("unexpected empty team: %+v", kansli)
		}

		utrustning := findContactTeam(t, contacts, "Utrustningsgruppen")
		if utrustning.NotificationEmail != "utrustning@example.com" {
			t.Errorf("unexpected shared address: %+v", utrustning)
		}
		if len(utrustning.Members) != 4 {
			t.Fatalf("expected 4 members, got %d: %+v", len(utrustning.Members), utrustning.Members)
		}
		for _, member := range utrustning.Members {
			if member.ID == "3000005" || member.ID == "3000004" {
				t.Errorf("non-member %s should not be listed", member.ID)
			}
			if member.ID == "4999999" {
				t.Error("manager from another group should not be listed")
			}
		}

		// Notification email takes precedence and the picture is passed through.
		gillis := findContactMember(t, utrustning, "3000002")
		if gillis.Name != "Gillis Utrustning" || gillis.Email != "gillis.notify@example.com" {
			t.Errorf("unexpected Gillis contact: %+v", gillis)
		}
		if gillis.Picture == nil || *gillis.Picture != "https://example.com/gillis.png" {
			t.Errorf("expected picture url, got %v", gillis.Picture)
		}
		if teo := findContactMember(t, it, "3000004"); teo.Email != "teo@example.com" || teo.Picture != nil {
			t.Errorf("expected teo to fall back to email with null picture, got %+v", teo)
		}

		// A book-level member of a manager team is still included: this list
		// is about who to contact, not the member's own computed access.
		fredrik := findContactMember(t, utrustning, "3000006")
		if fredrik.Email != "fredrik@example.com" {
			t.Errorf("unexpected book-level member: %+v", fredrik)
		}

		// A usable address is not required - the frontend hides the mailto.
		tom := findContactMember(t, utrustning, "3000099")
		if tom.Email != "" {
			t.Errorf("expected empty email, got %q", tom.Email)
		}
	})

	t.Run("a member of two manager teams appears under both", func(t *testing.T) {
		contacts, _ := loadContacts(t, env.ClientAs("leader-yggdrasil"))
		for _, teamName := range []string{"IT-gruppen", "Utrustningsgruppen"} {
			member := findContactMember(t, findContactTeam(t, contacts, teamName), "3000010")
			if member.Name != "Multi Medlem" {
				t.Errorf("unexpected member under %s: %+v", teamName, member)
			}
		}
	})

	t.Run("contacts are scoped to the caller's group", func(t *testing.T) {
		contacts, body := loadContacts(t, env.ClientAs("other-kar-leader"))
		if len(contacts.Teams) != 1 || contacts.Teams[0].Name != "Annans utrustningsgrupp" {
			t.Fatalf("expected only the other group's manager team, got %s", body)
		}
		team := contacts.Teams[0]
		if team.NotificationEmail != "annan@other.example.com" {
			t.Errorf("unexpected shared address: %+v", team)
		}
		if len(team.Members) != 1 || team.Members[0].ID != "4999999" {
			t.Errorf("expected only the other group's manager, got %s", body)
		}
	})

	t.Run("unauthenticated request is rejected", func(t *testing.T) {
		resp, err := http.Get(env.Server.URL + "/api/v1/group-settings/contacts")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", resp.StatusCode)
		}
	})
}

func TestManagerContactsDemoMode(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{
			Q:          env.Queries,
			Pool:       env.Pool,
			Perms:      handler.NewPermissionCache(env.Queries),
			DemoMode:   true,
			PersonaIDs: map[string]bool{"3000002": true},
		}).Routes())
	})
	seedContactUsers(t, env)

	resp, err := env.ClientAs("leader-yggdrasil").Get("/api/v1/group-settings/contacts")
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusOK)

	var contacts contactsResponse
	if err := json.Unmarshal(body, &contacts); err != nil {
		t.Fatal(err)
	}

	// Teams are not filtered by the persona allowlist - all three remain.
	if len(contacts.Teams) != 3 {
		t.Fatalf("expected all manager teams to remain, got %s", body)
	}
	// Members are filtered to personas: only Gillis survives, even though he
	// is not the only member of Utrustningsgruppen.
	utrustning := findContactTeam(t, contacts, "Utrustningsgruppen")
	if len(utrustning.Members) != 1 || utrustning.Members[0].ID != "3000002" {
		t.Errorf("expected only the persona member, got %+v", utrustning.Members)
	}
	for _, teamName := range []string{"IT-gruppen", "Kansliet"} {
		if members := findContactTeam(t, contacts, teamName).Members; len(members) != 0 {
			t.Errorf("expected no non-persona members under %s, got %+v", teamName, members)
		}
	}
}

// An unreadable persona file leaves the allowlist empty in demo mode. That must
// fail closed - no members at all - rather than expose every real member.
func TestManagerContactsDemoModeEmptyAllowlist(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{
			Q:        env.Queries,
			Pool:     env.Pool,
			Perms:    handler.NewPermissionCache(env.Queries),
			DemoMode: true,
			// PersonaIDs intentionally empty.
		}).Routes())
	})
	seedContactUsers(t, env)

	resp, err := env.ClientAs("leader-yggdrasil").Get("/api/v1/group-settings/contacts")
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusOK)

	var contacts contactsResponse
	if err := json.Unmarshal(body, &contacts); err != nil {
		t.Fatal(err)
	}
	if len(contacts.Teams) != 3 {
		t.Fatalf("expected all manager teams to remain, got %s", body)
	}
	for _, team := range contacts.Teams {
		if len(team.Members) != 0 {
			t.Errorf("expected no members with an empty persona allowlist, got %+v", team.Members)
		}
	}
}

func TestGroupSettingsAdminEmail(t *testing.T) {
	const adminEmail = "admin@system.example"

	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{
			Q:       env.Queries,
			Pool:    env.Pool,
			Perms:   handler.NewPermissionCache(env.Queries),
			AdminTo: adminEmail,
		}).Routes())
	})

	t.Run("manager sees the platform admin email", func(t *testing.T) {
		resp, err := env.ClientAs("manager-equipment").Get("/api/v1/group-settings")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)

		var settings map[string]any
		if err := json.Unmarshal(body, &settings); err != nil {
			t.Fatal(err)
		}
		if settings["admin_email"] != adminEmail {
			t.Errorf("admin_email = %v, want %s", settings["admin_email"], adminEmail)
		}
	})

	t.Run("non-manager is forbidden and cannot read it elsewhere", func(t *testing.T) {
		leader := env.ClientAs("leader-yggdrasil")

		resp, err := leader.Get("/api/v1/group-settings")
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusForbidden)

		// The member-facing contacts endpoint must never expose the platform
		// contact - it lists the group's own managers only.
		resp, err = leader.Get("/api/v1/group-settings/contacts")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)
		if strings.Contains(string(body), adminEmail) || strings.Contains(string(body), "admin_email") {
			t.Errorf("contacts endpoint leaked the platform contact: %s", body)
		}
	})
}

func TestJoinContact(t *testing.T) {
	env := testutil.SetupTestEnv(t)

	join := &handler.JoinHandler{AdminTo: "admin@system.example"}
	env.Router.Route("/api/v1/join", func(r chi.Router) {
		r.Use(auth.Middleware(auth.MiddlewareConfig{
			DevMode:       true,
			Resolver:      &handler.DBTeamResolver{Q: env.Queries},
			AllowUnmapped: true,
		}))
		r.Get("/contact", join.Contact)
	})

	// An authenticated but unmapped user: no registered group yet.
	applicant := env.ClientWithClaims(auth.Claims{
		MemberID:  "5000001",
		Name:      "Ny Person",
		Email:     "ny@example.com",
		MaxAccess: auth.AccessView,
	})

	t.Run("returns the configured admin email", func(t *testing.T) {
		resp, err := applicant.Get("/api/v1/join/contact")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)

		var got map[string]string
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if got["admin_email"] != "admin@system.example" {
			t.Errorf("admin_email = %q, want admin@system.example", got["admin_email"])
		}
		if len(got) != 1 {
			t.Errorf("expected only admin_email in response, got %v", got)
		}
	})

	t.Run("empty string when unset", func(t *testing.T) {
		join.AdminTo = ""
		resp, err := applicant.Get("/api/v1/join/contact")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)

		var got map[string]string
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if got["admin_email"] != "" {
			t.Errorf("admin_email = %q, want empty", got["admin_email"])
		}
	})

	t.Run("mapped member is forbidden", func(t *testing.T) {
		// A member with a registered group already has their own group contacts;
		// the platform address is for applicants only.
		mapped := env.ClientWithClaims(auth.Claims{
			MemberID:  "3000005",
			GroupID:   "766",
			Name:      "Hanna Yggdrasil",
			Email:     "hanna@example.com",
			MaxAccess: auth.AccessBook,
		})
		resp, err := mapped.Get("/api/v1/join/contact")
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, resp, http.StatusForbidden)
	})

	t.Run("unauthenticated request is rejected", func(t *testing.T) {
		resp, err := http.Get(env.Server.URL + "/api/v1/join/contact")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", resp.StatusCode)
		}
	})
}

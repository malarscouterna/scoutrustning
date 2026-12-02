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
// notification email), a regular book-level user, and a manager in another
// group, and gives the group's manager team a shared mailbox.
func seedContactUsers(t *testing.T, env *testutil.TestEnv) {
	t.Helper()

	_, err := env.Pool.Exec(t.Context(), `
		UPDATE teams SET notification_email = 'utrustning@example.com'
		WHERE group_id = '766' AND name = 'Utrustningsgruppen';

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
			('3000099', '766', 'Tom Adress', '', NULL, 'manager',
			 ARRAY[(SELECT id FROM teams WHERE group_id = '766' AND name = 'Utrustningsgruppen')],
			 NULL),
			('4999999', '999', 'Annan Manager', 'annan@other.example.com', NULL, 'manager',
			 ARRAY[(SELECT id FROM teams WHERE group_id = '999' AND name = 'Annans utrustningsgrupp')],
			 NULL)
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
	ID                string `json:"id"`
	Name              string `json:"name"`
	Type              string `json:"type"`
	NotificationEmail string `json:"notification_email"`
}

type contactsResponse struct {
	People []contactPerson `json:"people"`
	Teams  []contactTeam   `json:"teams"`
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

	t.Run("plain book-level member sees manager users and shared mailbox", func(t *testing.T) {
		resp, err := env.ClientAs("leader-yggdrasil").Get("/api/v1/group-settings/contacts")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)

		var contacts contactsResponse
		if err := json.Unmarshal(body, &contacts); err != nil {
			t.Fatal(err)
		}

		if len(contacts.People) != 2 {
			t.Fatalf("expected 2 manager contacts, got %d: %s", len(contacts.People), body)
		}
		gillis, teo := contacts.People[0], contacts.People[1]
		if gillis.ID != "3000002" || gillis.Name != "Gillis Utrustning" {
			t.Errorf("unexpected first contact: %+v", gillis)
		}
		if gillis.Email != "gillis.notify@example.com" {
			t.Errorf("expected notification_email to take precedence, got %q", gillis.Email)
		}
		if gillis.Picture == nil || *gillis.Picture != "https://example.com/gillis.png" {
			t.Errorf("expected picture url, got %v", gillis.Picture)
		}
		if teo.ID != "3000004" || teo.Email != "teo@example.com" {
			t.Errorf("expected teo to fall back to email, got %+v", teo)
		}
		if teo.Picture != nil {
			t.Errorf("expected null picture, got %v", *teo.Picture)
		}

		for _, p := range contacts.People {
			if p.ID == "3000005" {
				t.Error("non-manager user should not be listed")
			}
			if p.ID == "3000099" {
				t.Error("manager without a usable email should not be listed")
			}
			if p.ID == "4999999" {
				t.Error("manager from another group should not be listed")
			}
		}

		if len(contacts.Teams) != 1 {
			t.Fatalf("expected 1 manager team with a shared address, got %d: %s", len(contacts.Teams), body)
		}
		team := contacts.Teams[0]
		if team.Name != "Utrustningsgruppen" || team.Type != "role" || team.NotificationEmail != "utrustning@example.com" {
			t.Errorf("unexpected team: %+v", team)
		}
		if team.ID == "" {
			t.Error("expected team id")
		}
	})

	t.Run("contacts are scoped to the caller's group", func(t *testing.T) {
		resp, err := env.ClientAs("other-kar-leader").Get("/api/v1/group-settings/contacts")
		if err != nil {
			t.Fatal(err)
		}
		body := expectStatus(t, resp, http.StatusOK)

		var contacts contactsResponse
		if err := json.Unmarshal(body, &contacts); err != nil {
			t.Fatal(err)
		}
		if len(contacts.People) != 1 || contacts.People[0].ID != "4999999" {
			t.Errorf("expected only the other group's manager, got %s", body)
		}
		if len(contacts.Teams) != 1 || contacts.Teams[0].Name != "Annans utrustningsgrupp" {
			t.Errorf("expected only the other group's manager team, got %s", body)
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

	// 3000004 is a manager but not a persona, so demo mode must hide them.
	if len(contacts.People) != 1 || contacts.People[0].ID != "3000002" {
		t.Errorf("expected only the persona contact, got %s", body)
	}
	// Teams are not filtered by the persona allowlist.
	if len(contacts.Teams) != 1 || contacts.Teams[0].Name != "Utrustningsgruppen" {
		t.Errorf("expected manager team unaffected, got %s", body)
	}
}

// An unreadable persona file leaves the allowlist empty in demo mode. That must
// fail closed - no people at all - rather than expose every real manager.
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
	if len(contacts.People) != 0 {
		t.Errorf("expected no people with an empty persona allowlist, got %s", body)
	}
	if len(contacts.Teams) != 1 || contacts.Teams[0].Name != "Utrustningsgruppen" {
		t.Errorf("expected manager team unaffected, got %s", body)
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

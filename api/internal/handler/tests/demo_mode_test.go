package tests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// TestDemoModeLockedSettings covers the settings nobody may change in demo
// mode, and that ordinary settings can still be tried out.
func TestDemoModeLockedSettings(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	perms := handler.NewPermissionCache(env.Queries)
	env.V1(func(r chi.Router) {
		logo := &handler.LogoHandler{Q: env.Queries, ImageDir: t.TempDir(), DemoMode: true}
		r.Mount("/me", (&handler.MeHandler{Q: env.Queries, Perms: perms, NotifPrefs: &handler.NotificationPrefsHandler{Q: env.Queries}, DemoMode: true}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries, DemoMode: true}).Routes())
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{Q: env.Queries, Pool: env.Pool, Perms: perms, DemoMode: true}).Routes())
		r.Mount("/group-settings/logo", logo.Routes())
		r.Mount("/group-settings/logo-square", logo.SquareRoutes())
	})
	manager := env.ClientAs("manager-equipment")

	const team = "/api/v1/teams/00000000-0000-0000-0000-000000000001"
	for _, tc := range []struct{ method, path, wantErr string }{
		{"POST", "/api/v1/group-settings/gchat-key", "not_allowed_in_demo"},
		{"DELETE", "/api/v1/group-settings/gchat-key", "not_allowed_in_demo"},
		{"POST", "/api/v1/group-settings/smtp-test", "smtp_not_allowed_in_demo"},
		{"POST", "/api/v1/group-settings/logo", "not_allowed_in_demo"},
		{"DELETE", "/api/v1/group-settings/logo", "not_allowed_in_demo"},
		{"POST", "/api/v1/group-settings/logo-square", "not_allowed_in_demo"},
		{"DELETE", "/api/v1/group-settings/logo-square", "not_allowed_in_demo"},
		{"PUT", team + "/notification-settings", "not_allowed_in_demo"},
		{"PUT", team + "/gchat-space", "not_allowed_in_demo"},
		{"DELETE", team + "/gchat-space", "not_allowed_in_demo"},
		{"DELETE", "/api/v1/me", "not_allowed_in_demo"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			resp, err := manager.Do(tc.method, tc.path, strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var body struct {
				Error string `json:"error"`
			}
			json.NewDecoder(resp.Body).Decode(&body)
			if resp.StatusCode != http.StatusForbidden || body.Error != tc.wantErr {
				t.Errorf("got %d %q, want 403 %q", resp.StatusCode, body.Error, tc.wantErr)
			}
		})
	}

	resp, err := manager.Put("/api/v1/group-settings", strings.NewReader(`{"draft_archive_days":5}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("ordinary settings: got %d, want 200", resp.StatusCode)
	}
}

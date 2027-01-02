package tests

import (
	"net/http"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func TestTeamNotificationSettings(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	env.V1(func(r chi.Router) {
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
	})

	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")
	outsider := env.ClientAs("leader-flaskpost")
	otherGroup := env.ClientAs("other-kar-leader")

	path := func(name string) string {
		return "/api/v1/teams/" + getTeamID(t, manager, name) + "/notification-settings"
	}
	yggdrasil := path("Yggdrasil")

	get := func(t *testing.T, p string) map[string]any {
		t.Helper()
		return want(t, manager, "GET", p, nil, http.StatusOK)
	}
	put := func(t *testing.T, p string, body map[string]any) {
		t.Helper()
		want(t, manager, "PUT", p, body, http.StatusNoContent)
	}
	// channels returns nil while the team inherits the group default.
	channels := func(t *testing.T, p string) []string {
		t.Helper()
		raw, ok := get(t, p)["gruppkanal_channels"].([]any)
		if !ok {
			return nil
		}
		out := []string{}
		for _, ch := range raw {
			out = append(out, ch.(string))
		}
		return out
	}
	wantChannels := func(t *testing.T, p string, expected []string) {
		t.Helper()
		got := channels(t, p)
		if (got == nil) != (expected == nil) || !slices.Equal(got, expected) {
			t.Errorf("gruppkanal_channels: expected %#v, got %#v", expected, got)
		}
	}

	t.Run("a leader reads and writes the own team", func(t *testing.T) {
		want(t, leader, "GET", yggdrasil, nil, http.StatusOK)
		want(t, leader, "PUT", yggdrasil, map[string]any{
			"notification_prefs": map[string]any{"booking_confirmed": map[string]any{"gruppkanal": false}},
		}, http.StatusNoContent)
		prefs := get(t, yggdrasil)["notification_prefs"].(map[string]any)
		if prefs["booking_confirmed"] == nil {
			t.Errorf("expected the leader's choice to be stored, got %v", prefs)
		}
		wantChannels(t, yggdrasil, nil)
	})

	t.Run("outsiders are refused", func(t *testing.T) {
		body := map[string]any{"notification_email": "intruder@example.com"}
		want(t, outsider, "GET", yggdrasil, nil, http.StatusForbidden)
		want(t, outsider, "PUT", yggdrasil, body, http.StatusForbidden)
		want(t, otherGroup, "GET", yggdrasil, nil, http.StatusForbidden)
		want(t, otherGroup, "PUT", yggdrasil, body, http.StatusForbidden)
		if got := get(t, yggdrasil)["notification_email"]; got != "" {
			t.Errorf("expected no address after refused writes, got %v", got)
		}
	})

	t.Run("a manager of another group cannot reach the team", func(t *testing.T) {
		foreign := "/api/v1/teams/" + getTeamID(t, otherGroup, "Avdelning 1") + "/notification-settings"
		want(t, manager, "GET", foreign, nil, http.StatusNotFound)
		want(t, manager, "PUT", foreign, map[string]any{"notification_email": "a@example.com"}, http.StatusNotFound)
		settings := want(t, otherGroup, "GET", foreign, nil, http.StatusOK)
		if settings["notification_email"] != "" {
			t.Errorf("another group's team was changed: %v", settings)
		}
	})

	t.Run("the first address turns email on", func(t *testing.T) {
		put(t, yggdrasil, map[string]any{"notification_email": "  ygg@example.com "})
		settings := get(t, yggdrasil)
		if settings["notification_email"] != "ygg@example.com" {
			t.Errorf("expected a trimmed address, got %q", settings["notification_email"])
		}
		wantChannels(t, yggdrasil, []string{"email"})
		if settings["notification_prefs"].(map[string]any)["booking_confirmed"] == nil {
			t.Error("setting the address must keep the per-event choices")
		}
	})

	t.Run("replacing or clearing the address keeps the channel choice", func(t *testing.T) {
		put(t, yggdrasil, map[string]any{"gruppkanal_channels": []string{}})
		put(t, yggdrasil, map[string]any{"notification_email": "new@example.com"})
		wantChannels(t, yggdrasil, []string{})
		put(t, yggdrasil, map[string]any{"notification_email": ""})
		wantChannels(t, yggdrasil, []string{})
		if got := get(t, yggdrasil)["notification_email"]; got != "" {
			t.Errorf("expected the address to be cleared, got %v", got)
		}
	})

	t.Run("an explicit channel choice wins over auto-enable", func(t *testing.T) {
		p := path("Spindlarna")
		put(t, p, map[string]any{"notification_email": "spindel@example.com", "gruppkanal_channels": []string{}})
		wantChannels(t, p, []string{})
	})

	t.Run("a partial update keeps the other fields", func(t *testing.T) {
		p := path("Flaskpostorné")
		put(t, p, map[string]any{"notification_email": "flaska@example.com"})
		put(t, p, map[string]any{
			"notification_prefs": map[string]any{"booking_reminder": map[string]any{"personal_email_policy": "never"}},
		})
		settings := get(t, p)
		if settings["notification_email"] != "flaska@example.com" {
			t.Errorf("address lost: %v", settings)
		}
		wantChannels(t, p, []string{"email"})
		put(t, p, map[string]any{"gruppkanal_channels": []string{}})
		if get(t, p)["notification_prefs"].(map[string]any)["booking_reminder"] == nil {
			t.Error("per-event choices lost")
		}
	})

	t.Run("an invalid address is refused", func(t *testing.T) {
		p := path("Läger")
		body := want(t, manager, "PUT", p, map[string]any{"notification_email": "not-an-address"}, http.StatusBadRequest)
		if body["error"] != "invalid email address" {
			t.Errorf("unexpected error key: %v", body["error"])
		}
		if got := get(t, p)["notification_email"]; got != "" {
			t.Errorf("expected nothing stored, got %v", got)
		}
		wantChannels(t, p, nil)
	})
}

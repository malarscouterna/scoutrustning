package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// history returns the package's events oldest first as "type detail" strings.
func (f *pkgFixture) history(t *testing.T, id string) []string {
	t.Helper()
	status, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+id+"/events", nil)
	wantStatus(t, status, http.StatusOK, body)
	events := decodeList(t, body)
	out := make([]string, len(events))
	for i, e := range events {
		if e["user_name"] == "" {
			t.Errorf("event without a user name: %+v", e)
		}
		d := e["detail"].(map[string]any)
		entry := e["event_type"].(string)
		for _, key := range []string{"name", "from", "to", "commercial_name", "location_name", "old_quantity", "quantity"} {
			if v, ok := d[key]; ok {
				entry += fmt.Sprintf(" %v", v)
			}
		}
		out[len(events)-1-i] = entry
	}
	return out
}

func TestPackageFlow_History(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Sibley", "Sibley 1", "Kammaren")
	f.article(t, "Stormkök", "Stormkök 1", "Ladan")

	pkg := f.create(t, map[string]any{"name": "Hajk", "items": []any{f.line("Sibley", "Kammaren", 1)}})
	id := pkg["id"].(string)
	put := func(payload map[string]any) {
		t.Helper()
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, payload)
		wantStatus(t, status, http.StatusOK, body)
	}
	put(map[string]any{"name": "Vårhajk", "visibility": "trusted", "items": []any{
		f.line("Sibley", "Kammaren", 3), f.line("Stormkök", "Ladan", 2),
	}})
	// Saving without changes adds nothing to the history.
	put(map[string]any{"name": "Vårhajk", "description": "Ny text", "items": []any{
		f.line("Sibley", "Kammaren", 3), f.line("Stormkök", "Ladan", 2),
	}})
	put(map[string]any{"name": "Vårhajk", "items": []any{f.line("Sibley", "Kammaren", 3)}})
	put(map[string]any{"name": "Vårhajk", "archived": true})
	put(map[string]any{"name": "Vårhajk", "archived": false})

	want := []string{
		"created Hajk",
		"renamed Hajk Vårhajk",
		"visibility_changed book trusted",
		"item_quantity_changed Sibley Kammaren 1 3",
		"item_added Stormkök Ladan 2",
		"item_removed Stormkök Ladan 2",
		"archived",
		"unarchived",
	}
	if got := f.history(t, id); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// Only those who manage packages see the history, and only of packages
	// they can see, within their own group.
	status, body := doJSON(t, f.env.ClientAs("leader-yggdrasil"), "GET", "/api/v1/packages/"+id+"/events", nil)
	wantStatus(t, status, http.StatusForbidden, body)
	secret := f.create(t, map[string]any{"name": "Hemligt", "visibility": "manager"})["id"].(string)
	status, body = doJSON(t, f.env.ClientAs("project-leader"), "GET", "/api/v1/packages/"+secret+"/events", nil)
	wantStatus(t, status, http.StatusNotFound, body)
	var otherPkg string
	if err := f.env.Pool.QueryRow(context.Background(), `INSERT INTO packages (group_id, name) VALUES ('999', 'Främmande') RETURNING id`).Scan(&otherPkg); err != nil {
		t.Fatal(err)
	}
	status, body = doJSON(t, f.manager, "GET", "/api/v1/packages/"+otherPkg+"/events", nil)
	wantStatus(t, status, http.StatusNotFound, body)

	// The history goes away with the package.
	put(map[string]any{"name": "Vårhajk", "archived": true})
	status, body = doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+id, nil)
	wantStatus(t, status, http.StatusNoContent, body)
	var left int
	if err := f.env.Pool.QueryRow(context.Background(), `SELECT count(*) FROM package_events WHERE package_id = $1`, id).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("expected the history to be deleted, %d events left", left)
	}
}

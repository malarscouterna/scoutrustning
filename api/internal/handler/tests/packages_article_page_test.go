package tests

import (
	"net/http"
	"testing"
)

// The article page creates a kit with one line, and changes or removes that
// line by sending the whole kit back without touching its other fields.
func TestPackageFlow_FromArticlePage(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Sibley", "Sibley 1", "Kammaren")
	f.article(t, "Stormkök", "Stormkök 1", "Ladan")
	trusted := f.env.ClientAs("project-leader")

	status, body := doJSON(t, trusted, "POST", "/api/v1/packages", map[string]any{
		"name": "Nytt", "visibility": "trusted", "tags": []any{"Vinter"},
		"items": []any{f.line("Sibley", "Kammaren", 2)},
	})
	wantStatus(t, status, http.StatusCreated, body)
	id := decodeMap(t, body)["id"].(string)

	put := func(items ...any) map[string]any {
		t.Helper()
		status, body := doJSON(t, trusted, "PUT", "/api/v1/packages/"+id, map[string]any{
			"name": "Nytt", "description": "", "items": append([]any{}, items...),
		})
		wantStatus(t, status, http.StatusOK, body)
		pkg := decodeMap(t, body)
		if pkg["visibility"] != "trusted" || len(pkg["tags"].([]any)) != 1 {
			t.Errorf("a line change altered other fields: %s", body)
		}
		return pkg
	}
	put(f.line("Sibley", "Kammaren", 5), f.line("Stormkök", "Ladan", 1))
	expectLines(t, f.packageLines(t, id), map[string]float64{"Sibley@Kammaren": 5, "Stormkök@Ladan": 1})
	put(f.line("Stormkök", "Ladan", 1))
	expectLines(t, f.packageLines(t, id), map[string]float64{"Stormkök@Ladan": 1})
	put()
	expectLines(t, f.packageLines(t, id), map[string]float64{})

	// Neither is possible below package_manage_role.
	leader := f.env.ClientAs("leader-yggdrasil")
	status, body = doJSON(t, leader, "POST", "/api/v1/packages", map[string]any{"name": "Nej", "items": []any{f.line("Sibley", "Kammaren", 1)}})
	wantStatus(t, status, http.StatusForbidden, body)
	status, body = doJSON(t, leader, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Nytt", "items": []any{}})
	wantStatus(t, status, http.StatusForbidden, body)
}

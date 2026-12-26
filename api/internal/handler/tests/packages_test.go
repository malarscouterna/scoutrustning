package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/images"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func mountPackages(env *testutil.TestEnv, imageDir string) {
	perms := handler.NewPermissionCache(env.Queries)
	env.V1(func(r chi.Router) {
		r.Mount("/me", (&handler.MeHandler{Q: env.Queries, Perms: perms, NotifPrefs: &handler.NotificationPrefsHandler{Q: env.Queries}}).Routes())
		r.Mount("/articles", (&handler.ArticleHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/locations", (&handler.LocationHandler{Q: env.Queries}).Routes())
		r.Mount("/categories", (&handler.CategoryHandler{Q: env.Queries}).Routes())
		r.Mount("/bookings", (&handler.BookingHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/teams", (&handler.TeamHandler{Q: env.Queries}).Routes())
		r.Mount("/users", (&handler.UserHandler{Q: env.Queries, Perms: perms}).Routes())
		r.Mount("/group-settings", (&handler.GroupSettingsHandler{Q: env.Queries, Pool: env.Pool, Perms: perms}).Routes())
		r.Mount("/images", (&images.Handler{Q: env.Queries, ImageDir: imageDir}).Routes())
		r.Mount("/packages", (&handler.PackageHandler{Q: env.Queries, Pool: env.Pool, Perms: perms, ImageDir: imageDir}).Routes())
	})
}

type pkgFixture struct {
	env     *testutil.TestEnv
	manager *testutil.TestClient
	catID   string
	locs    map[string]string // location name -> id
	imgDir  string
}

func newPkgFixture(t *testing.T) *pkgFixture {
	t.Helper()
	env := testutil.SetupTestEnv(t)
	imgDir := t.TempDir()
	mountPackages(env, imgDir)
	manager := env.ClientAs("manager-equipment")
	f := &pkgFixture{env: env, manager: manager, locs: map[string]string{}, imgDir: imgDir}
	_, f.catID = seedIDs(t, manager)
	resp, _ := manager.Get("/api/v1/locations")
	var locs []map[string]any
	json.NewDecoder(resp.Body).Decode(&locs)
	resp.Body.Close()
	for _, l := range locs {
		f.locs[l["name"].(string)] = l["id"].(string)
	}
	return f
}

// article creates one article and returns its ID.
func (f *pkgFixture) article(t *testing.T, commercial, common, location string) string {
	t.Helper()
	return f.articleWithApproval(t, commercial, common, location, "none")
}

func (f *pkgFixture) articleWithApproval(t *testing.T, commercial, common, location, approval string) string {
	t.Helper()
	b, _ := json.Marshal(map[string]any{
		"commercial_name": commercial, "common_name": common,
		"category_id": f.catID, "location_id": f.locs[location],
		"individually_tracked": true, "approval_level": approval,
	})
	resp, err := f.manager.Post("/api/v1/articles", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	body := expectStatus(t, resp, http.StatusCreated)
	var a map[string]any
	json.Unmarshal(body, &a)
	return a["id"].(string)
}

func (f *pkgFixture) archiveArticle(t *testing.T, id string) {
	t.Helper()
	if _, err := f.env.Pool.Exec(context.Background(), `UPDATE articles SET status = 'archived' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func (f *pkgFixture) line(name, location string, qty int) map[string]any {
	return map[string]any{"commercial_name": name, "location_id": f.locs[location], "quantity": qty}
}

func doJSON(t *testing.T, c *testutil.TestClient, method, path string, payload any) (int, []byte) {
	t.Helper()
	var body *bytes.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	} else {
		body = bytes.NewReader(nil)
	}
	resp, err := c.Do(method, path, body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(resp.Body)
	return resp.StatusCode, buf.Bytes()
}

// doJSONNoFatal is doJSON for goroutines: it must not call t.Fatal.
func doJSONNoFatal(c *testutil.TestClient, method, path string, payload any) (int, []byte) {
	b, _ := json.Marshal(payload)
	resp, err := c.Do(method, path, bytes.NewReader(b))
	if err != nil {
		return 0, []byte(err.Error())
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(resp.Body)
	return resp.StatusCode, buf.Bytes()
}

func wantStatus(t *testing.T, got, want int, body []byte) {
	t.Helper()
	if got != want {
		t.Fatalf("expected %d, got %d: %s", want, got, body)
	}
}

func decodeMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return m
}

func decodeList(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var l []map[string]any
	if err := json.Unmarshal(body, &l); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return l
}

func (f *pkgFixture) create(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	status, body := doJSON(t, f.manager, "POST", "/api/v1/packages", payload)
	wantStatus(t, status, http.StatusCreated, body)
	return decodeMap(t, body)
}

func TestPackageFlow_CRUD(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")
	f.article(t, "Stormkök", "Stormkök 1", "Östergården")
	f.article(t, "Yxa", "Yxa 1", "Kammaren")

	pkg := f.create(t, map[string]any{
		"name": "  Spårarhajk ", "description": "Allt för en hajk",
		"items": []any{f.line("Tält", "Kammaren", 3), f.line("Stormkök", "Östergården", 1)},
	})
	id := pkg["id"].(string)
	if pkg["name"] != "Spårarhajk" || pkg["description"] != "Allt för en hajk" {
		t.Errorf("unexpected name/description: %v / %v", pkg["name"], pkg["description"])
	}
	if pkg["visibility"] != "book" || pkg["archived"] != false {
		t.Errorf("expected defaults visibility=book archived=false, got %v %v", pkg["visibility"], pkg["archived"])
	}
	if pkg["created_by"] != "3000002" {
		t.Errorf("expected created_by 3000002, got %v", pkg["created_by"])
	}
	items := pkg["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	// Ordered by commercial_name: Stormkök, Tält.
	first := items[0].(map[string]any)
	if first["commercial_name"] != "Stormkök" || first["location_name"] != "Östergården" ||
		first["quantity"] != float64(1) || first["available_articles"] != float64(1) || first["stale"] != false {
		t.Errorf("unexpected first item: %v", first)
	}
	tentID := items[1].(map[string]any)["id"].(string)

	t.Run("get and list", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
		wantStatus(t, status, http.StatusOK, body)
		if got := decodeMap(t, body); len(got["items"].([]any)) != 2 {
			t.Errorf("expected 2 items on get, got %v", got["items"])
		}
		status, body = doJSON(t, f.manager, "GET", "/api/v1/packages", nil)
		wantStatus(t, status, http.StatusOK, body)
		list := decodeList(t, body)
		if len(list) != 1 || len(list[0]["items"].([]any)) != 2 {
			t.Errorf("expected one package with 2 items in list, got %s", body)
		}
	})

	t.Run("update replaces lines and keeps retained line ids", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{
			"name": "Spårarhajk 2", "description": "",
			"items": []any{f.line("Tält", "Kammaren", 5), f.line("Yxa", "Kammaren", 2)},
		})
		wantStatus(t, status, http.StatusOK, body)
		got := decodeMap(t, body)
		if got["name"] != "Spårarhajk 2" || got["description"] != "" || got["visibility"] != "book" {
			t.Errorf("unexpected fields after update: %v", got)
		}
		items := got["items"].([]any)
		if len(items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(items))
		}
		var tent map[string]any
		for _, it := range items {
			m := it.(map[string]any)
			if m["commercial_name"] == "Stormkök" {
				t.Errorf("Stormkök line should be gone")
			}
			if m["commercial_name"] == "Tält" {
				tent = m
			}
		}
		if tent["id"] != tentID || tent["quantity"] != float64(5) {
			t.Errorf("expected retained Tält line id %s with quantity 5, got %v", tentID, tent)
		}
	})

	t.Run("update without items keeps the lines", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Spårarhajk 3"})
		wantStatus(t, status, http.StatusOK, body)
		if got := decodeMap(t, body); len(got["items"].([]any)) != 2 {
			t.Errorf("expected lines kept, got %v", got["items"])
		}
	})

	t.Run("empty items array clears the lines", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Spårarhajk 3", "items": []any{}})
		wantStatus(t, status, http.StatusOK, body)
		if got := decodeMap(t, body); len(got["items"].([]any)) != 0 {
			t.Errorf("expected no lines, got %v", got["items"])
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		cases := []struct {
			name    string
			payload map[string]any
			want    int
			key     string
		}{
			{"empty name", map[string]any{"name": "  "}, 400, "name_required"},
			{"name too long", map[string]any{"name": strings.Repeat("x", 201)}, 400, "name_too_long"},
			{"invalid visibility", map[string]any{"name": "x", "visibility": "everyone"}, 400, "invalid_visibility"},
			{"zero quantity", map[string]any{"name": "x", "items": []any{f.line("Tält", "Kammaren", 0)}}, 400, "invalid_quantity"},
			{"quantity cap", map[string]any{"name": "x", "items": []any{f.line("Tält", "Kammaren", 1000)}}, 400, "invalid_quantity"},
			{"missing name", map[string]any{"name": "x", "items": []any{map[string]any{"location_id": f.locs["Kammaren"], "quantity": 1}}}, 400, "commercial_name_required"},
			{"bad location id", map[string]any{"name": "x", "items": []any{map[string]any{"commercial_name": "Tält", "location_id": "nope", "quantity": 1}}}, 400, "invalid_location_id"},
			{"duplicate line", map[string]any{"name": "x", "items": []any{f.line("Tält", "Kammaren", 1), f.line("Tält", "Kammaren", 2)}}, 400, "duplicate_item"},
			{"same name other location is not a duplicate but unknown here", map[string]any{"name": "x", "items": []any{f.line("Tält", "Kammaren", 1), f.line("Tält", "Östergården", 1)}}, 400, "unknown_article_group"},
			{"unknown product", map[string]any{"name": "x", "items": []any{f.line("Finns inte", "Kammaren", 1)}}, 400, "unknown_article_group"},
		}
		for _, tc := range cases {
			status, body := doJSON(t, f.manager, "POST", "/api/v1/packages", tc.payload)
			if status != tc.want {
				t.Errorf("%s: expected %d, got %d: %s", tc.name, tc.want, status, body)
				continue
			}
			if tc.key != "" && decodeMap(t, body)["error"] != tc.key {
				t.Errorf("%s: expected error %q, got %s", tc.name, tc.key, body)
			}
		}
		// A failed create must not leave a package behind.
		_, body := doJSON(t, f.manager, "GET", "/api/v1/packages", nil)
		if list := decodeList(t, body); len(list) != 1 {
			t.Errorf("expected only the original package, got %d", len(list))
		}
		// A failed update must not change the package.
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{
			"name": "Ska inte sparas", "items": []any{f.line("Finns inte", "Kammaren", 1)},
		})
		wantStatus(t, status, http.StatusBadRequest, body)
		_, body = doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
		if decodeMap(t, body)["name"] != "Spårarhajk 3" {
			t.Errorf("failed update changed the package: %s", body)
		}
	})

	t.Run("invalid ids", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "GET", "/api/v1/packages/not-a-uuid", nil)
		wantStatus(t, status, http.StatusBadRequest, body)
		status, body = doJSON(t, f.manager, "GET", "/api/v1/packages/00000000-0000-0000-0000-000000000000", nil)
		wantStatus(t, status, http.StatusNotFound, body)
	})
}

func TestPackageFlow_ArchiveAndDelete(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")
	leader := f.env.ClientAs("leader-yggdrasil")

	pkg := f.create(t, map[string]any{"name": "Gammalt", "items": []any{f.line("Tält", "Kammaren", 1)}})
	id := pkg["id"].(string)

	status, body := doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+id, nil)
	wantStatus(t, status, http.StatusConflict, body)
	if decodeMap(t, body)["error"] != "package_not_archived" {
		t.Errorf("unexpected error: %s", body)
	}

	// Archive via PUT; lines and other fields stay.
	status, body = doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Gammalt", "archived": true})
	wantStatus(t, status, http.StatusOK, body)
	got := decodeMap(t, body)
	if got["archived"] != true || len(got["items"].([]any)) != 1 {
		t.Errorf("expected archived with its line kept, got %v", got)
	}

	t.Run("archived hidden from list unless a manager asks", func(t *testing.T) {
		_, body := doJSON(t, f.manager, "GET", "/api/v1/packages", nil)
		if n := len(decodeList(t, body)); n != 0 {
			t.Errorf("expected archived package hidden by default, got %d", n)
		}
		_, body = doJSON(t, f.manager, "GET", "/api/v1/packages?include_archived=true", nil)
		if n := len(decodeList(t, body)); n != 1 {
			t.Errorf("expected archived package with include_archived, got %d", n)
		}
		_, body = doJSON(t, leader, "GET", "/api/v1/packages?include_archived=true", nil)
		if n := len(decodeList(t, body)); n != 0 {
			t.Errorf("include_archived must be ignored below package_manage_role, got %d", n)
		}
		status, _ := doJSON(t, leader, "GET", "/api/v1/packages/"+id, nil)
		if status != http.StatusNotFound {
			t.Errorf("expected 404 for archived package below package_manage_role, got %d", status)
		}
		status, body = doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
		wantStatus(t, status, http.StatusOK, body)
	})

	t.Run("unarchive via PUT", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Gammalt", "archived": false})
		wantStatus(t, status, http.StatusOK, body)
		if decodeMap(t, body)["archived"] != false {
			t.Errorf("expected unarchived, got %s", body)
		}
		status, body = doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+id, nil)
		wantStatus(t, status, http.StatusConflict, body)
	})

	t.Run("delete archived package removes it and its lines", func(t *testing.T) {
		doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Gammalt", "archived": true})
		status, body := doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+id, nil)
		wantStatus(t, status, http.StatusNoContent, body)
		status, body = doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
		wantStatus(t, status, http.StatusNotFound, body)
		var n int
		f.env.Pool.QueryRow(context.Background(), `SELECT count(*) FROM package_items`).Scan(&n)
		if n != 0 {
			t.Errorf("expected lines deleted with the package, got %d", n)
		}
		status, body = doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+id, nil)
		wantStatus(t, status, http.StatusNotFound, body)
	})
}

func TestPackageFlow_AccessControl(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")
	pkg := f.create(t, map[string]any{"name": "Basic", "visibility": "view", "items": []any{f.line("Tält", "Kammaren", 1)}})
	id := pkg["id"].(string)

	personas := map[string]*testutil.TestClient{
		"view":    f.env.ClientAs("view-only"),
		"book":    f.env.ClientAs("leader-yggdrasil"),
		"trusted": f.env.ClientAs("project-leader"),
		"manager": f.manager,
	}
	// The default package_manage_role is trusted.
	canEdit := map[string]bool{"view": false, "book": false, "trusted": true, "manager": true}

	check := func(t *testing.T, canEdit map[string]bool) {
		t.Helper()
		for level, c := range personas {
			status, body := doJSON(t, c, "GET", "/api/v1/packages", nil)
			if status != http.StatusOK {
				t.Errorf("%s: list expected 200, got %d: %s", level, status, body)
			}
			status, _ = doJSON(t, c, "GET", "/api/v1/packages/"+id, nil)
			if status != http.StatusOK {
				t.Errorf("%s: get expected 200, got %d", level, status)
			}
			want := func(ok bool, success int) int {
				if ok {
					return success
				}
				return http.StatusForbidden
			}
			status, body = doJSON(t, c, "POST", "/api/v1/packages", map[string]any{"name": "By " + level})
			if status != want(canEdit[level], http.StatusCreated) {
				t.Errorf("%s: create got %d: %s", level, status, body)
			}
			status, body = doJSON(t, c, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Basic", "visibility": "view"})
			if status != want(canEdit[level], http.StatusOK) {
				t.Errorf("%s: update got %d: %s", level, status, body)
			}
			// Deleting needs an archived package; a non-archived one gives 409 for
			// editors and 403 for everyone else, before the lookup.
			status, body = doJSON(t, c, "DELETE", "/api/v1/packages/"+id, nil)
			if status != want(canEdit[level], http.StatusConflict) {
				t.Errorf("%s: delete got %d: %s", level, status, body)
			}
		}
	}

	t.Run("default trusted", func(t *testing.T) { check(t, canEdit) })

	setRole := func(role string) (int, []byte) {
		return doJSON(t, f.manager, "PUT", "/api/v1/group-settings", map[string]any{"package_manage_role": role})
	}

	t.Run("setting is manager-only and validated", func(t *testing.T) {
		status, body := doJSON(t, personas["trusted"], "PUT", "/api/v1/group-settings", map[string]any{"package_manage_role": "book"})
		wantStatus(t, status, http.StatusForbidden, body)
		status, body = setRole("view")
		wantStatus(t, status, http.StatusBadRequest, body)
		status, body = setRole("owner")
		wantStatus(t, status, http.StatusBadRequest, body)
		status, body = doJSON(t, f.manager, "GET", "/api/v1/group-settings", nil)
		wantStatus(t, status, http.StatusOK, body)
		if decodeMap(t, body)["package_manage_role"] != "trusted" {
			t.Errorf("expected default trusted in group settings, got %s", body)
		}
	})

	t.Run("book", func(t *testing.T) {
		status, body := setRole("book")
		wantStatus(t, status, http.StatusOK, body)
		if decodeMap(t, body)["package_manage_role"] != "book" {
			t.Errorf("expected book in response, got %s", body)
		}
		check(t, map[string]bool{"view": false, "book": true, "trusted": true, "manager": true})
	})

	t.Run("manager", func(t *testing.T) {
		status, body := setRole("manager")
		wantStatus(t, status, http.StatusOK, body)
		check(t, map[string]bool{"view": false, "book": false, "trusted": false, "manager": true})
	})

	t.Run("partial settings update keeps the role", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/group-settings", map[string]any{"draft_archive_days": 5})
		wantStatus(t, status, http.StatusOK, body)
		if decodeMap(t, body)["package_manage_role"] != "manager" {
			t.Errorf("expected role kept, got %s", body)
		}
	})

	t.Run("/me exposes the role to every member", func(t *testing.T) {
		for level, c := range personas {
			status, body := doJSON(t, c, "GET", "/api/v1/me", nil)
			wantStatus(t, status, http.StatusOK, body)
			perms := decodeMap(t, body)["permissions"].(map[string]any)
			if perms["package_manage"] != "manager" {
				t.Errorf("%s: expected permissions.package_manage=manager, got %v", level, perms["package_manage"])
			}
		}
	})
}

func TestPackageFlow_Visibility(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")

	ids := map[string]string{}
	for _, level := range []string{"view", "book", "trusted", "manager"} {
		ids[level] = f.create(t, map[string]any{"name": level + " only", "visibility": level})["id"].(string)
	}

	clients := []struct {
		level string
		c     *testutil.TestClient
		sees  int
	}{
		{"view", f.env.ClientAs("view-only"), 1},
		{"book", f.env.ClientAs("leader-yggdrasil"), 2},
		{"trusted", f.env.ClientAs("project-leader"), 3},
		{"manager", f.manager, 4},
	}
	order := []string{"view", "book", "trusted", "manager"}
	for _, tc := range clients {
		t.Run("list and get as "+tc.level, func(t *testing.T) {
			_, body := doJSON(t, tc.c, "GET", "/api/v1/packages", nil)
			if n := len(decodeList(t, body)); n != tc.sees {
				t.Errorf("expected %d visible packages, got %d", tc.sees, n)
			}
			for i, level := range order {
				status, _ := doJSON(t, tc.c, "GET", "/api/v1/packages/"+ids[level], nil)
				want := http.StatusOK
				if i >= tc.sees {
					want = http.StatusNotFound
				}
				if status != want {
					t.Errorf("get %s-only package: expected %d, got %d", level, want, status)
				}
			}
		})
	}

	trusted := f.env.ClientAs("project-leader")

	t.Run("editor cannot update or delete a package they cannot see", func(t *testing.T) {
		status, body := doJSON(t, trusted, "PUT", "/api/v1/packages/"+ids["manager"], map[string]any{"name": "Hijack"})
		wantStatus(t, status, http.StatusNotFound, body)
		// Also when the request would raise visibility: still a 404, not a 403.
		status, body = doJSON(t, trusted, "PUT", "/api/v1/packages/"+ids["manager"], map[string]any{"name": "Hijack", "visibility": "manager"})
		wantStatus(t, status, http.StatusNotFound, body)
		doJSON(t, f.manager, "PUT", "/api/v1/packages/"+ids["manager"], map[string]any{"name": "manager only", "archived": true})
		status, body = doJSON(t, trusted, "DELETE", "/api/v1/packages/"+ids["manager"], nil)
		wantStatus(t, status, http.StatusNotFound, body)
		_, body = doJSON(t, f.manager, "GET", "/api/v1/packages/"+ids["manager"], nil)
		if got := decodeMap(t, body); got["name"] != "manager only" || got["archived"] != true {
			t.Errorf("package was modified: %v", got)
		}
	})

	t.Run("editor cannot set a visibility above their own level", func(t *testing.T) {
		status, body := doJSON(t, trusted, "POST", "/api/v1/packages", map[string]any{"name": "Too high", "visibility": "manager"})
		wantStatus(t, status, http.StatusForbidden, body)
		if decodeMap(t, body)["error"] != "visibility_above_access" {
			t.Errorf("unexpected error: %s", body)
		}
		status, body = doJSON(t, trusted, "PUT", "/api/v1/packages/"+ids["book"], map[string]any{"name": "book only", "visibility": "manager"})
		wantStatus(t, status, http.StatusForbidden, body)
		status, body = doJSON(t, trusted, "PUT", "/api/v1/packages/"+ids["book"], map[string]any{"name": "book only", "visibility": "trusted"})
		wantStatus(t, status, http.StatusOK, body)
		// Lowering it is fine.
		status, body = doJSON(t, trusted, "PUT", "/api/v1/packages/"+ids["trusted"], map[string]any{"name": "trusted only", "visibility": "view"})
		wantStatus(t, status, http.StatusOK, body)
	})
}

func TestPackageFlow_TenantIsolation(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")
	ctx := context.Background()

	// A package and an article in another group, created directly.
	var otherLoc, otherPkg string
	if err := f.env.Pool.QueryRow(ctx, `SELECT id FROM locations WHERE group_id = '999'`).Scan(&otherLoc); err != nil {
		t.Fatal(err)
	}
	if err := f.env.Pool.QueryRow(ctx, `INSERT INTO packages (group_id, name, archived) VALUES ('999', 'Främmande', true) RETURNING id`).Scan(&otherPkg); err != nil {
		t.Fatal(err)
	}
	if _, err := f.env.Pool.Exec(ctx, `INSERT INTO articles (group_id, commercial_name, common_name, category_id, location_id)
		SELECT '999', 'Tält', 'Tält X', (SELECT id FROM categories WHERE group_id = '999'), $1`, otherLoc); err != nil {
		t.Fatal(err)
	}

	t.Run("other group's package is invisible and untouchable", func(t *testing.T) {
		_, body := doJSON(t, f.manager, "GET", "/api/v1/packages?include_archived=true", nil)
		if n := len(decodeList(t, body)); n != 0 {
			t.Errorf("expected no packages from another group, got %d", n)
		}
		status, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+otherPkg, nil)
		wantStatus(t, status, http.StatusNotFound, body)
		status, body = doJSON(t, f.manager, "PUT", "/api/v1/packages/"+otherPkg, map[string]any{"name": "Min"})
		wantStatus(t, status, http.StatusNotFound, body)
		status, body = doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+otherPkg, nil)
		wantStatus(t, status, http.StatusNotFound, body)
		var name string
		f.env.Pool.QueryRow(ctx, `SELECT name FROM packages WHERE id = $1`, otherPkg).Scan(&name)
		if name != "Främmande" {
			t.Errorf("other group's package was modified: %q", name)
		}
	})

	t.Run("a line cannot point at another group's location", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "POST", "/api/v1/packages", map[string]any{
			"name":  "Läcka",
			"items": []any{map[string]any{"commercial_name": "Tält", "location_id": otherLoc, "quantity": 1}},
		})
		wantStatus(t, status, http.StatusBadRequest, body)
		if decodeMap(t, body)["error"] != "unknown_article_group" {
			t.Errorf("unexpected error: %s", body)
		}
		// Also when updating an existing package.
		pkg := f.create(t, map[string]any{"name": "Egen", "items": []any{f.line("Tält", "Kammaren", 1)}})
		status, body = doJSON(t, f.manager, "PUT", "/api/v1/packages/"+pkg["id"].(string), map[string]any{
			"name":  "Egen",
			"items": []any{map[string]any{"commercial_name": "Tält", "location_id": otherLoc, "quantity": 1}},
		})
		wantStatus(t, status, http.StatusBadRequest, body)
	})

	t.Run("other group's articles do not count towards a line", func(t *testing.T) {
		// Same name exists in group 999 at its own location only.
		status, body := doJSON(t, f.manager, "POST", "/api/v1/packages", map[string]any{
			"name": "Fel plats", "items": []any{f.line("Tält", "Östergården", 1)},
		})
		wantStatus(t, status, http.StatusBadRequest, body)
	})

	t.Run("applying another group's package is a 404", func(t *testing.T) {
		leader := f.env.ClientAs("leader-yggdrasil")
		bookingID := createBookingWithDates(t, leader, getTeamID(t, leader, "Yggdrasil"), nextYear+"-05-01", nextYear+"-05-03")
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": otherPkg})
		wantStatus(t, status, http.StatusNotFound, body)
	})
}

func TestPackageFlow_StaleLines(t *testing.T) {
	f := newPkgFixture(t)
	tent := f.article(t, "Tält", "Tält 1", "Kammaren")
	f.article(t, "Yxa", "Yxa 1", "Kammaren")

	pkg := f.create(t, map[string]any{"name": "Hajk", "items": []any{f.line("Tält", "Kammaren", 2), f.line("Yxa", "Kammaren", 1)}})
	id := pkg["id"].(string)
	f.archiveArticle(t, tent)

	t.Run("lines without non-archived articles are flagged", func(t *testing.T) {
		_, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
		for _, it := range decodeMap(t, body)["items"].([]any) {
			m := it.(map[string]any)
			wantStale := m["commercial_name"] == "Tält"
			wantCount := float64(1)
			if wantStale {
				wantCount = 0
			}
			if m["stale"] != wantStale || m["available_articles"] != wantCount {
				t.Errorf("%v: expected stale=%v available_articles=%v, got %v", m["commercial_name"], wantStale, wantCount, m)
			}
		}
		_, body = doJSON(t, f.manager, "GET", "/api/v1/packages", nil)
		if list := decodeList(t, body); len(list[0]["items"].([]any)) != 2 {
			t.Errorf("list should carry stale lines too: %s", body)
		}
	})

	t.Run("a package with a stale line can still be saved", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{
			"name": "Hajk", "description": "ändrad",
			"items": []any{f.line("Tält", "Kammaren", 4), f.line("Yxa", "Kammaren", 1)},
		})
		wantStatus(t, status, http.StatusOK, body)
	})

	t.Run("a stale line cannot be newly added", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "POST", "/api/v1/packages", map[string]any{
			"name": "Nytt", "items": []any{f.line("Tält", "Kammaren", 1)},
		})
		wantStatus(t, status, http.StatusBadRequest, body)
	})

	t.Run("a line recovers when new stock appears", func(t *testing.T) {
		f.article(t, "Tält", "Tält 2", "Kammaren")
		_, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
		for _, it := range decodeMap(t, body)["items"].([]any) {
			if m := it.(map[string]any); m["commercial_name"] == "Tält" && (m["stale"] != false || m["available_articles"] != float64(1)) {
				t.Errorf("expected recovered line, got %v", m)
			}
		}
	})
}

func TestPackageFlow_ProductTypeWithoutCommercialName(t *testing.T) {
	f := newPkgFixture(t)
	// Articles without a commercial name are grouped by common name in
	// availability, so a line uses the common name.
	f.article(t, "", "Spade", "Kammaren")
	f.article(t, "", "Spade", "Kammaren")

	pkg := f.create(t, map[string]any{"name": "Läger", "items": []any{f.line("Spade", "Kammaren", 2)}})
	item := pkg["items"].([]any)[0].(map[string]any)
	if item["commercial_name"] != "Spade" || item["available_articles"] != float64(2) {
		t.Errorf("unexpected line: %v", item)
	}

	leader := f.env.ClientAs("leader-yggdrasil")
	bookingID := createBookingWithDates(t, leader, getTeamID(t, leader, "Yggdrasil"), nextYear+"-05-01", nextYear+"-05-03")
	status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": pkg["id"]})
	wantStatus(t, status, http.StatusOK, body)
	if got := decodeMap(t, body); got["added"] != float64(2) {
		t.Errorf("expected 2 added, got %s", body)
	}
}

func TestPackageFlow_LocationDelete(t *testing.T) {
	f := newPkgFixture(t)
	art := f.article(t, "Tält", "Tält 1", "Verkstan")
	f.article(t, "Yxa", "Yxa 1", "Kammaren")
	pkg := f.create(t, map[string]any{"name": "Hajk", "items": []any{f.line("Tält", "Verkstan", 1), f.line("Yxa", "Kammaren", 1)}})

	// A location with articles still cannot be deleted.
	status, body := doJSON(t, f.manager, "DELETE", "/api/v1/locations/"+f.locs["Verkstan"], nil)
	wantStatus(t, status, http.StatusConflict, body)

	// Once its last article is gone it can be deleted, and its lines go with it.
	status, body = doJSON(t, f.manager, "DELETE", "/api/v1/articles/"+art, nil)
	wantStatus(t, status, http.StatusNoContent, body)
	status, body = doJSON(t, f.manager, "DELETE", "/api/v1/locations/"+f.locs["Verkstan"], nil)
	wantStatus(t, status, http.StatusNoContent, body)

	_, body = doJSON(t, f.manager, "GET", "/api/v1/packages/"+pkg["id"].(string), nil)
	items := decodeMap(t, body)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["commercial_name"] != "Yxa" {
		t.Errorf("expected only the Yxa line to remain, got %v", items)
	}
}

// bookingItemCountsByName returns the number of booking items per commercial name.
func bookingItemCountsByName(t *testing.T, c *testutil.TestClient, bookingID string) map[string]int {
	t.Helper()
	detail := bookingDetail(t, c, bookingID)
	counts := map[string]int{}
	for _, it := range detail["items"].([]any) {
		counts[it.(map[string]any)["commercial_name"].(string)]++
	}
	return counts
}

func bookingEventsOfType(t *testing.T, c *testutil.TestClient, bookingID, eventType string) []map[string]any {
	t.Helper()
	status, body := doJSON(t, c, "GET", "/api/v1/bookings/"+bookingID+"/events", nil)
	wantStatus(t, status, http.StatusOK, body)
	var out []map[string]any
	for _, e := range decodeList(t, body) {
		if e["event_type"] == eventType {
			out = append(out, e)
		}
	}
	return out
}

func lineResult(t *testing.T, resp map[string]any, name string) map[string]any {
	t.Helper()
	for _, it := range resp["items"].([]any) {
		if m := it.(map[string]any); m["commercial_name"] == name {
			return m
		}
	}
	t.Fatalf("no result line for %s in %v", name, resp)
	return nil
}

func TestPackageFlow_Apply(t *testing.T) {
	f := newPkgFixture(t)
	for _, n := range []string{"Tält 1", "Tält 2", "Tält 3"} {
		f.article(t, "Tält", n, "Kammaren")
	}
	f.article(t, "Stormkök", "Stormkök 1", "Kammaren")
	f.article(t, "Spade", "Spade 1", "Östergården")
	f.article(t, "Spade", "Spade 2", "Östergården")
	old := f.article(t, "Gammal", "Gammal 1", "Kammaren")
	f.articleWithApproval(t, "Kanot", "Kanot 1", "Kammaren", "high")

	pkg := f.create(t, map[string]any{"name": "Hajk", "items": []any{
		f.line("Tält", "Kammaren", 2), f.line("Stormkök", "Kammaren", 2), f.line("Spade", "Östergården", 1),
		f.line("Gammal", "Kammaren", 1), f.line("Kanot", "Kammaren", 1),
	}})
	pkgID := pkg["id"].(string)
	f.archiveArticle(t, old)

	leader := f.env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")
	bookingID := createBookingWithDates(t, leader, teamID, nextYear+"-05-01", nextYear+"-05-05")
	apply := func(c *testutil.TestClient, bookingID, packageID string) (int, []byte) {
		return doJSON(t, c, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": packageID})
	}

	t.Run("adds what is available and reports the rest per line", func(t *testing.T) {
		status, body := apply(leader, bookingID, pkgID)
		wantStatus(t, status, http.StatusOK, body)
		resp := decodeMap(t, body)
		if resp["added"] != float64(5) {
			t.Errorf("expected 5 added in total (2 tents, 1 stove, 1 spade, 1 canoe), got %v", resp["added"])
		}
		if n := len(resp["items"].([]any)); n != 5 {
			t.Fatalf("expected a result per line (5), got %d", n)
		}
		expect := map[string]struct {
			requested, added float64
			reason           string
		}{
			"Tält":     {2, 2, ""},
			"Stormkök": {2, 1, "insufficient_availability"},
			"Spade":    {1, 1, ""},
			"Gammal":   {1, 0, "stale"},
			"Kanot":    {1, 1, ""}, // needing approval does not block adding
		}
		for name, want := range expect {
			got := lineResult(t, resp, name)
			if got["requested"] != want.requested || got["added"] != want.added || got["reason"] != want.reason {
				t.Errorf("%s: expected %+v, got %v", name, want, got)
			}
			if got["location_name"] == "" {
				t.Errorf("%s: missing location_name", name)
			}
		}
		counts := bookingItemCountsByName(t, leader, bookingID)
		if counts["Tält"] != 2 || counts["Stormkök"] != 1 || counts["Spade"] != 1 || counts["Kanot"] != 1 || counts["Gammal"] != 0 {
			t.Errorf("unexpected booking items: %v", counts)
		}
	})

	t.Run("one change event for the whole package", func(t *testing.T) {
		events := bookingEventsOfType(t, leader, bookingID, "items_changed")
		if len(events) != 1 {
			t.Fatalf("expected a single items_changed event, got %d", len(events))
		}
		meta := events[0]["metadata"].(map[string]any)
		if meta["added"] != float64(5) {
			t.Errorf("expected metadata.added=5, got %v", meta)
		}
	})

	t.Run("applying again is additive", func(t *testing.T) {
		status, body := apply(leader, bookingID, pkgID)
		wantStatus(t, status, http.StatusOK, body)
		resp := decodeMap(t, body)
		// 3 tents exist: 2 on the booking, so 1 more; the stove is taken; one
		// spade left; the canoe is taken.
		for name, want := range map[string]struct {
			added  float64
			reason string
		}{
			"Tält": {1, "insufficient_availability"}, "Stormkök": {0, "insufficient_availability"},
			"Spade": {1, ""}, "Gammal": {0, "stale"}, "Kanot": {0, "insufficient_availability"},
		} {
			if got := lineResult(t, resp, name); got["added"] != want.added || got["reason"] != want.reason {
				t.Errorf("%s: expected %+v, got %v", name, want, got)
			}
		}
		counts := bookingItemCountsByName(t, leader, bookingID)
		if counts["Tält"] != 3 || counts["Spade"] != 2 || counts["Stormkök"] != 1 {
			t.Errorf("unexpected booking items: %v", counts)
		}
		if n := len(bookingEventsOfType(t, leader, bookingID, "items_changed")); n != 1 {
			t.Errorf("expected the second apply to merge into the same event, got %d events", n)
		}
	})

	t.Run("archived package is rejected", func(t *testing.T) {
		archived := f.create(t, map[string]any{"name": "Arkiv", "items": []any{f.line("Spade", "Östergården", 1)}})
		doJSON(t, f.manager, "PUT", "/api/v1/packages/"+archived["id"].(string), map[string]any{"name": "Arkiv", "archived": true})
		status, body := apply(leader, bookingID, archived["id"].(string))
		wantStatus(t, status, http.StatusConflict, body)
		if decodeMap(t, body)["error"] != "package_archived" {
			t.Errorf("unexpected error: %s", body)
		}
	})

	t.Run("package below the caller's access level is a 404", func(t *testing.T) {
		hidden := f.create(t, map[string]any{"name": "Hemligt", "visibility": "manager", "items": []any{f.line("Spade", "Östergården", 1)}})
		status, body := apply(leader, bookingID, hidden["id"].(string))
		wantStatus(t, status, http.StatusNotFound, body)
	})

	t.Run("validation", func(t *testing.T) {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": "nope"})
		wantStatus(t, status, http.StatusBadRequest, body)
		status, body = doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{})
		wantStatus(t, status, http.StatusBadRequest, body)
		status, body = apply(leader, "00000000-0000-0000-0000-000000000000", pkgID)
		wantStatus(t, status, http.StatusNotFound, body)
	})
}

func TestPackageFlow_ApplyBookingAccess(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Spade", "Spade 1", "Kammaren")
	f.article(t, "Spade", "Spade 2", "Kammaren")
	pkg := f.create(t, map[string]any{"name": "Grävning", "items": []any{f.line("Spade", "Kammaren", 1)}})
	pkgID := pkg["id"].(string)

	owner := f.env.ClientAs("leader-yggdrasil")
	other := f.env.ClientAs("leader-flaskpost")
	ensureUser(t, other)
	bookingID := createBookingWithDates(t, owner, getTeamID(t, owner, "Yggdrasil"), nextYear+"-05-01", nextYear+"-05-05")
	apply := func(c *testutil.TestClient) (int, []byte) {
		return doJSON(t, c, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": pkgID})
	}

	status, body := apply(other)
	wantStatus(t, status, http.StatusForbidden, body)

	shares := addShare(t, owner, bookingID, map[string]any{"user_id": "3000006", "permission": "view"})
	status, body = apply(other)
	wantStatus(t, status, http.StatusForbidden, body)
	if n := bookingItemCountsByName(t, owner, bookingID)["Spade"]; n != 0 {
		t.Errorf("a forbidden apply must not add items, got %d", n)
	}

	status, body = doJSON(t, owner, "DELETE", "/api/v1/bookings/"+bookingID+"/shares/"+shares[0]["id"].(string), nil)
	wantStatus(t, status, http.StatusOK, body)
	addShare(t, owner, bookingID, map[string]any{"user_id": "3000006", "permission": "edit"})
	status, body = apply(other)
	wantStatus(t, status, http.StatusOK, body)
	if n := bookingItemCountsByName(t, owner, bookingID)["Spade"]; n != 1 {
		t.Errorf("expected the edit-share holder to add a spade, got %d", n)
	}

	// Package visibility is checked on top of booking access.
	hidden := f.create(t, map[string]any{"name": "Hemligt", "visibility": "trusted", "items": []any{f.line("Spade", "Kammaren", 1)}})
	status, body = doJSON(t, other, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": hidden["id"]})
	wantStatus(t, status, http.StatusNotFound, body)

	// A caller with no access level above view cannot reach edit rights either.
	viewer := f.env.ClientAs("view-only")
	status, body = doJSON(t, viewer, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": pkgID})
	wantStatus(t, status, http.StatusForbidden, body)
}

func TestPackageFlow_ApplyReopensBooking(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Spade", "Spade 1", "Kammaren")
	f.article(t, "Spade", "Spade 2", "Kammaren")
	f.article(t, "Gammal", "Gammal 1", "Kammaren")
	stale := f.create(t, map[string]any{"name": "Bara gammalt", "items": []any{f.line("Gammal", "Kammaren", 1)}})
	pkg := f.create(t, map[string]any{"name": "Grävning", "items": []any{f.line("Spade", "Kammaren", 1)}})
	var oldID string
	f.env.Pool.QueryRow(context.Background(), `SELECT id FROM articles WHERE common_name = 'Gammal 1'`).Scan(&oldID)
	f.archiveArticle(t, oldID)

	leader := f.env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")

	// Manager-approved booking: forced approval, then approved by a manager.
	bookingID := createBookingWithDates(t, leader, teamID, nextYear+"-06-01", nextYear+"-06-05")
	status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/items", map[string]any{"commercial_name": "Spade", "quantity": 1})
	wantStatus(t, status, http.StatusCreated, body)
	status, body = doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/submit", map[string]any{"force_approval": true})
	wantStatus(t, status, http.StatusOK, body)
	status, body = doJSON(t, f.manager, "POST", "/api/v1/bookings/"+bookingID+"/approve", map[string]any{"message": "ok"})
	wantStatus(t, status, http.StatusOK, body)
	if got := getBookingStatus(t, leader, bookingID); got != "confirmed" {
		t.Fatalf("expected confirmed after approval, got %s", got)
	}

	t.Run("nothing added leaves the status untouched", func(t *testing.T) {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": stale["id"]})
		wantStatus(t, status, http.StatusOK, body)
		resp := decodeMap(t, body)
		if resp["added"] != float64(0) || lineResult(t, resp, "Gammal")["reason"] != "stale" {
			t.Errorf("unexpected response: %s", body)
		}
		if got := getBookingStatus(t, leader, bookingID); got != "confirmed" {
			t.Errorf("expected status unchanged (confirmed), got %s", got)
		}
		if n := len(bookingEventsOfType(t, leader, bookingID, "reopened")); n != 0 {
			t.Errorf("expected no reopened event, got %d", n)
		}
	})

	t.Run("adding items reopens an approved (confirmed) booking as one change", func(t *testing.T) {
		changesBefore := len(bookingEventsOfType(t, leader, bookingID, "items_changed"))
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": pkg["id"]})
		wantStatus(t, status, http.StatusOK, body)
		if decodeMap(t, body)["added"] != float64(1) {
			t.Errorf("expected 1 added, got %s", body)
		}
		if got := getBookingStatus(t, leader, bookingID); got != "draft" {
			t.Errorf("expected draft after apply, got %s", got)
		}
		reopened := bookingEventsOfType(t, leader, bookingID, "reopened")
		if len(reopened) != 1 || reopened[0]["metadata"].(map[string]any)["from"] != "confirmed" {
			t.Errorf("expected one reopened event from confirmed, got %v", reopened)
		}
		changes := bookingEventsOfType(t, leader, bookingID, "items_changed")
		if len(changes) != changesBefore+1 {
			t.Errorf("expected one new items_changed event, got %d", len(changes)-changesBefore)
		}
		if n := bookingItemCountsByName(t, leader, bookingID)["Spade"]; n != 2 {
			t.Errorf("expected 2 spades on the booking, got %d", n)
		}
	})
}

func TestPackageFlow_Catalog(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")
	f.article(t, "Tält", "Tält 2", "Kammaren")
	f.article(t, "Tält", "Tält 3", "Östergården")
	f.article(t, "", "Spade", "Kammaren")
	gone := f.article(t, "Kanot", "Kanot 1", "Kammaren")
	f.archiveArticle(t, gone)
	// Under repair and booked-out articles are part of the catalogue: it does not depend on dates.
	repair := f.article(t, "Sticka", "Sticka 1", "Kammaren")
	f.env.Pool.Exec(context.Background(), `UPDATE articles SET status = 'under_repair' WHERE id = $1`, repair)

	status, body := doJSON(t, f.manager, "GET", "/api/v1/packages/catalog", nil)
	wantStatus(t, status, http.StatusOK, body)
	groups := decodeList(t, body)
	type key struct{ name, loc string }
	got := map[key]float64{}
	for _, g := range groups {
		got[key{g["commercial_name"].(string), g["location_name"].(string)}] = g["article_count"].(float64)
		if g["category_name"] != "Övrigt" || g["location_id"] != f.locs[g["location_name"].(string)] {
			t.Errorf("unexpected category/location fields: %v", g)
		}
	}
	want := map[key]float64{
		{"Tält", "Kammaren"}: 2, {"Tält", "Östergården"}: 1, {"Spade", "Kammaren"}: 1, {"Sticka", "Kammaren"}: 1,
	}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%v: expected %v, got %v", k, n, got[k])
		}
	}

	t.Run("every catalogue group is accepted as a new line", func(t *testing.T) {
		var items []any
		for _, g := range groups {
			items = append(items, map[string]any{"commercial_name": g["commercial_name"], "location_id": g["location_id"], "quantity": 1})
		}
		status, body := doJSON(t, f.manager, "POST", "/api/v1/packages", map[string]any{"name": "Allt", "items": items})
		wantStatus(t, status, http.StatusCreated, body)
	})

	t.Run("limited to package_manage_role", func(t *testing.T) {
		for persona, want := range map[string]int{"view-only": 403, "leader-yggdrasil": 403, "project-leader": 200} {
			status, _ := doJSON(t, f.env.ClientAs(persona), "GET", "/api/v1/packages/catalog", nil)
			if status != want {
				t.Errorf("%s: expected %d, got %d", persona, want, status)
			}
		}
	})

	t.Run("another group's articles are not listed", func(t *testing.T) {
		ctx := context.Background()
		if _, err := f.env.Pool.Exec(ctx, `INSERT INTO articles (group_id, commercial_name, common_name, category_id, location_id)
			SELECT '999', 'Främmande', 'Främmande 1', (SELECT id FROM categories WHERE group_id = '999'), (SELECT id FROM locations WHERE group_id = '999')`); err != nil {
			t.Fatal(err)
		}
		status, body := doJSON(t, f.manager, "GET", "/api/v1/packages/catalog", nil)
		wantStatus(t, status, http.StatusOK, body)
		if n := len(decodeList(t, body)); n != len(want) {
			t.Errorf("expected %d groups, got %d", len(want), n)
		}
	})

	t.Run("lowering package_manage_role opens it up", func(t *testing.T) {
		doJSON(t, f.manager, "PUT", "/api/v1/group-settings", map[string]any{"package_manage_role": "book"})
		status, body := doJSON(t, f.env.ClientAs("leader-yggdrasil"), "GET", "/api/v1/packages/catalog", nil)
		wantStatus(t, status, http.StatusOK, body)
	})
}

// articleBody is a full article update payload for the given names and location.
func (f *pkgFixture) articleBody(commercial, common, location string) map[string]any {
	return map[string]any{
		"commercial_name": commercial, "common_name": common,
		"category_id": f.catID, "location_id": f.locs[location],
		"status": "ok", "individually_tracked": true, "approval_level": "none",
	}
}

func (f *pkgFixture) updateArticle(t *testing.T, id string, body map[string]any, query string) {
	t.Helper()
	status, resp := doJSON(t, f.manager, "PUT", "/api/v1/articles/"+id+query, body)
	wantStatus(t, status, http.StatusOK, resp)
}

// packageLines returns "name@location" -> quantity for a package.
func (f *pkgFixture) packageLines(t *testing.T, id string) map[string]float64 {
	t.Helper()
	status, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
	wantStatus(t, status, http.StatusOK, body)
	lines := map[string]float64{}
	for _, it := range decodeMap(t, body)["items"].([]any) {
		m := it.(map[string]any)
		lines[m["commercial_name"].(string)+"@"+m["location_name"].(string)] = m["quantity"].(float64)
	}
	return lines
}

func expectLines(t *testing.T, got, want map[string]float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("expected lines %v, got %v", want, got)
	}
	for k, q := range want {
		if got[k] != q {
			t.Fatalf("expected lines %v, got %v", want, got)
		}
	}
}

func TestPackageFlow_RenameMovesLines(t *testing.T) {
	t.Run("renaming the last copy moves the line", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		f.updateArticle(t, a, f.articleBody("Stortält", "Tält 1", "Kammaren"), "")
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Stortält@Kammaren": 2})
		_, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+pkg["id"].(string), nil)
		if decodeMap(t, body)["items"].([]any)[0].(map[string]any)["stale"] != false {
			t.Errorf("moved line should not be stale: %s", body)
		}
	})

	t.Run("a remaining copy keeps the line; an archived one does not", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		b := f.article(t, "Tält", "Tält 2", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		id := pkg["id"].(string)
		f.updateArticle(t, a, f.articleBody("Stortält", "Tält 1", "Kammaren"), "")
		expectLines(t, f.packageLines(t, id), map[string]float64{"Tält@Kammaren": 2})
		f.archiveArticle(t, b)
		c := f.article(t, "Tält", "Tält 3", "Kammaren")
		f.archiveArticle(t, c)
		// Only archived copies remain under the old name besides the renamed one.
		f.updateArticle(t, a, f.articleBody("Stortält", "Tält 1", "Kammaren"), "")
		f.updateArticle(t, a, f.articleBody("Allra störst", "Tält 1", "Kammaren"), "")
		expectLines(t, f.packageLines(t, id), map[string]float64{"Tält@Kammaren": 2})
	})

	t.Run("lines are per location", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		f.article(t, "Tält", "Tält 2", "Östergården")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 1), f.line("Tält", "Östergården", 3)}})
		f.updateArticle(t, a, f.articleBody("Stortält", "Tält 1", "Kammaren"), "")
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Stortält@Kammaren": 1, "Tält@Östergården": 3})
	})

	t.Run("an existing target line is merged by summing, capped", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		f.article(t, "Stortält", "Stortält 1", "Kammaren")
		both := f.create(t, map[string]any{"name": "Both", "items": []any{f.line("Tält", "Kammaren", 3), f.line("Stortält", "Kammaren", 4)}})
		big := f.create(t, map[string]any{"name": "Big", "items": []any{f.line("Tält", "Kammaren", 600), f.line("Stortält", "Kammaren", 600)}})
		only := f.create(t, map[string]any{"name": "Only", "items": []any{f.line("Tält", "Kammaren", 5)}})
		other := f.create(t, map[string]any{"name": "Other", "items": []any{f.line("Stortält", "Kammaren", 2)}})
		f.updateArticle(t, a, f.articleBody("Stortält", "Tält 1", "Kammaren"), "")
		expectLines(t, f.packageLines(t, both["id"].(string)), map[string]float64{"Stortält@Kammaren": 7})
		expectLines(t, f.packageLines(t, big["id"].(string)), map[string]float64{"Stortält@Kammaren": 999})
		expectLines(t, f.packageLines(t, only["id"].(string)), map[string]float64{"Stortält@Kammaren": 5})
		expectLines(t, f.packageLines(t, other["id"].(string)), map[string]float64{"Stortält@Kammaren": 2})
	})

	t.Run("group rename and a location move", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "Tält", "Tält 1", "Kammaren")
		f.article(t, "Tält", "Tält 2", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
		id := pkg["id"].(string)
		f.updateArticle(t, a, f.articleBody("Stortält", "Tält 1", "Kammaren"), "?group=true")
		expectLines(t, f.packageLines(t, id), map[string]float64{"Stortält@Kammaren": 2})
		f.updateArticle(t, a, f.articleBody("Stortält", "Tält 1", "Östergården"), "?group=true")
		expectLines(t, f.packageLines(t, id), map[string]float64{"Stortält@Östergården": 2})
	})

	t.Run("unnamed articles renamed through common_name", func(t *testing.T) {
		f := newPkgFixture(t)
		a := f.article(t, "", "Spade", "Kammaren")
		pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Spade", "Kammaren", 1)}})
		f.updateArticle(t, a, f.articleBody("", "Skyffel", "Kammaren"), "")
		expectLines(t, f.packageLines(t, pkg["id"].(string)), map[string]float64{"Skyffel@Kammaren": 1})
	})
}

func TestPackageFlow_ApplyOnOtherStatuses(t *testing.T) {
	f := newPkgFixture(t)
	for _, n := range []string{"Spade 1", "Spade 2", "Spade 3"} {
		f.article(t, "Spade", n, "Kammaren")
	}
	f.article(t, "Stormkök", "Stormkök 1", "Kammaren")
	pkg := f.create(t, map[string]any{"name": "Grävning", "items": []any{f.line("Spade", "Kammaren", 1)}})
	leader := f.env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")

	newBooking := func(start, end string) string {
		id := createBookingWithDates(t, leader, teamID, start, end)
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Stormkök", "quantity": 1})
		wantStatus(t, status, http.StatusCreated, body)
		return id
	}
	submit := func(id string) {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/submit", map[string]any{"force_approval": true})
		wantStatus(t, status, http.StatusOK, body)
	}
	apply := func(id string) {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/apply-package", map[string]any{"package_id": pkg["id"]})
		wantStatus(t, status, http.StatusOK, body)
		if decodeMap(t, body)["added"] != float64(1) {
			t.Fatalf("expected 1 added, got %s", body)
		}
	}

	t.Run("submitted", func(t *testing.T) {
		id := newBooking(nextYear+"-07-01", nextYear+"-07-03")
		submit(id)
		if got := getBookingStatus(t, leader, id); got != "submitted" {
			t.Fatalf("expected submitted, got %s", got)
		}
		apply(id)
		if got := getBookingStatus(t, leader, id); got != "draft" {
			t.Errorf("expected draft, got %s", got)
		}
		if reopened := bookingEventsOfType(t, leader, id, "reopened"); len(reopened) != 1 || reopened[0]["metadata"].(map[string]any)["from"] != "submitted" {
			t.Errorf("expected one reopened event from submitted, got %v", reopened)
		}
	})

	t.Run("rejected", func(t *testing.T) {
		id := newBooking(nextYear+"-08-01", nextYear+"-08-03")
		submit(id)
		status, body := doJSON(t, f.manager, "POST", "/api/v1/bookings/"+id+"/reject", map[string]any{"message": "nej"})
		wantStatus(t, status, http.StatusOK, body)
		if got := getBookingStatus(t, leader, id); got != "rejected" {
			t.Fatalf("expected rejected, got %s", got)
		}
		apply(id)
		if got := getBookingStatus(t, leader, id); got != "draft" {
			t.Errorf("expected draft, got %s", got)
		}
		if n := len(bookingEventsOfType(t, leader, id, "reopened")); n != 0 {
			t.Errorf("rejected bookings log no reopened event, got %d", n)
		}
	})
}

func TestPackageFlow_ApplyPickedUpSkipsApprovalItems(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Stormkök", "Stormkök 1", "Kammaren")
	f.article(t, "Spade", "Spade 1", "Kammaren")
	f.article(t, "Spade", "Spade 2", "Kammaren")
	f.articleWithApproval(t, "Spade", "Spade 3", "Kammaren", "low")
	f.articleWithApproval(t, "Kanot", "Kanot 1", "Kammaren", "high")
	f.article(t, "Hammare", "Hammare 1", "Kammaren")
	pkg := f.create(t, map[string]any{"name": "Allt", "items": []any{
		f.line("Spade", "Kammaren", 3), f.line("Kanot", "Kammaren", 1), f.line("Hammare", "Kammaren", 2),
	}})

	leader := f.env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")
	apply := func(id string) map[string]any {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/apply-package", map[string]any{"package_id": pkg["id"]})
		wantStatus(t, status, http.StatusOK, body)
		return decodeMap(t, body)
	}
	confirmed := func(start, end string) string {
		id := createBookingWithDates(t, leader, teamID, start, end)
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Stormkök", "quantity": 1})
		wantStatus(t, status, http.StatusCreated, body)
		status, body = doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/submit", map[string]any{})
		wantStatus(t, status, http.StatusOK, body)
		if got := getBookingStatus(t, leader, id); got != "confirmed" {
			t.Fatalf("expected confirmed, got %s", got)
		}
		return id
	}

	t.Run("picked_up: only articles needing no approval, with requires_approval reported", func(t *testing.T) {
		id := confirmed(nextYear+"-09-01", nextYear+"-09-03")
		tickFirstItem(t, leader, id)
		resp := apply(id)
		if resp["added"] != float64(3) {
			t.Errorf("expected 3 added (2 spades + 1 hammer), got %v", resp)
		}
		spade := lineResult(t, resp, "Spade")
		if spade["added"] != float64(2) || spade["reason"] != "requires_approval" {
			t.Errorf("Spade: %v", spade)
		}
		kanot := lineResult(t, resp, "Kanot")
		if kanot["added"] != float64(0) || kanot["reason"] != "requires_approval" {
			t.Errorf("Kanot: %v", kanot)
		}
		hammare := lineResult(t, resp, "Hammare")
		if hammare["added"] != float64(1) || hammare["reason"] != "insufficient_availability" {
			t.Errorf("Hammare (only one exists, no approval involved): %v", hammare)
		}
		if got := getBookingStatus(t, leader, id); got != "picked_up" {
			t.Errorf("expected status unchanged, got %s", got)
		}
		counts := bookingItemCountsByName(t, leader, id)
		if counts["Spade"] != 2 || counts["Kanot"] != 0 {
			t.Errorf("unexpected items: %v", counts)
		}
	})

	t.Run("other statuses are unchanged: approval items are added", func(t *testing.T) {
		id := confirmed(nextYear+"-10-01", nextYear+"-10-03")
		resp := apply(id)
		if resp["added"] != float64(5) {
			t.Errorf("expected 5 added, got %v", resp)
		}
		if got := lineResult(t, resp, "Kanot"); got["added"] != float64(1) || got["reason"] != "" {
			t.Errorf("Kanot: %v", got)
		}
	})
}

func TestPackageFlow_UnnamedArticles(t *testing.T) {
	f := newPkgFixture(t)
	k1 := f.article(t, "", "Spade", "Kammaren")
	k2 := f.article(t, "", "Spade", "Kammaren")
	o1 := f.article(t, "", "Spade", "Östergården")
	f.article(t, "", "Hacka", "Kammaren")
	f.article(t, "Hammare", "Hammare 1", "Kammaren")
	pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Spade", "Kammaren", 2)}})

	leader := f.env.ClientAs("leader-yggdrasil")
	bookingID := createBookingWithDates(t, leader, getTeamID(t, leader, "Yggdrasil"), nextYear+"-05-01", nextYear+"-05-03")
	itemArticleIDs := func() map[string]bool {
		ids := map[string]bool{}
		for _, it := range bookingDetail(t, leader, bookingID)["items"].([]any) {
			ids[it.(map[string]any)["article_id"].(string)] = true
		}
		return ids
	}

	status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/apply-package", map[string]any{"package_id": pkg["id"]})
	wantStatus(t, status, http.StatusOK, body)
	ids := itemArticleIDs()
	if len(ids) != 2 || !ids[k1] || !ids[k2] {
		t.Errorf("expected exactly the two Kammaren spades %s and %s, got %v", k1, k2, ids)
	}

	t.Run("POST items matches unnamed articles by common name", func(t *testing.T) {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/items", map[string]any{
			"commercial_name": "Spade", "location_name": "Östergården", "quantity": 1,
		})
		wantStatus(t, status, http.StatusCreated, body)
		if ids := itemArticleIDs(); len(ids) != 3 || !ids[o1] {
			t.Errorf("expected the Östergården spade to be added, got %v", ids)
		}
		// Only one Kammaren-less match was left: asking for more is still a conflict.
		status, body = doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/items", map[string]any{"commercial_name": "Spade", "quantity": 1})
		wantStatus(t, status, http.StatusConflict, body)
	})

	t.Run("named articles behave as before", func(t *testing.T) {
		status, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/items", map[string]any{"commercial_name": "Hammare", "quantity": 1})
		wantStatus(t, status, http.StatusCreated, body)
		status, body = doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/items", map[string]any{"commercial_name": "Hammare", "quantity": 1})
		wantStatus(t, status, http.StatusConflict, body)
		status, body = doJSON(t, leader, "POST", "/api/v1/bookings/"+bookingID+"/items", map[string]any{"commercial_name": "Hacka", "quantity": 1})
		wantStatus(t, status, http.StatusCreated, body)
	})
}

func TestPackageFlow_ConcurrentApplies(t *testing.T) {
	f := newPkgFixture(t)
	for i := range 4 {
		f.article(t, "Tält", "Tält "+string(rune('1'+i)), "Kammaren")
	}
	pkg := f.create(t, map[string]any{"name": "P", "items": []any{f.line("Tält", "Kammaren", 2)}})
	leader := f.env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")

	runApplies := func(t *testing.T, bookingIDs ...string) []map[string]any {
		t.Helper()
		type result struct {
			status int
			body   []byte
		}
		results := make([]result, len(bookingIDs))
		start := make(chan struct{})
		done := make(chan int, len(bookingIDs))
		for i, id := range bookingIDs {
			go func() {
				<-start
				s, b := doJSONNoFatal(leader, "POST", "/api/v1/bookings/"+id+"/apply-package", map[string]any{"package_id": pkg["id"]})
				results[i] = result{s, b}
				done <- i
			}()
		}
		close(start)
		for range bookingIDs {
			<-done
		}
		out := make([]map[string]any, len(results))
		for i, r := range results {
			if r.status != http.StatusOK {
				t.Fatalf("apply %d: expected 200, got %d: %s", i, r.status, r.body)
			}
			out[i] = decodeMap(t, r.body)
		}
		return out
	}

	t.Run("same booking", func(t *testing.T) {
		for round := range 5 {
			if _, err := f.env.Pool.Exec(context.Background(), `DELETE FROM booking_items; DELETE FROM bookings`); err != nil {
				t.Fatal(err)
			}
			id := createBookingWithDates(t, leader, teamID, nextYear+"-05-01", nextYear+"-05-03")
			resp := runApplies(t, id, id)
			if got := resp[0]["added"].(float64) + resp[1]["added"].(float64); got != 4 {
				t.Fatalf("round %d: expected 4 articles added in total, got %v", round, got)
			}
			var n, distinct int
			f.env.Pool.QueryRow(context.Background(), `SELECT count(*), count(DISTINCT article_id) FROM booking_items`).Scan(&n, &distinct)
			if n != 4 || distinct != 4 {
				t.Fatalf("round %d: expected 4 distinct articles, got %d rows / %d distinct", round, n, distinct)
			}
		}
	})

	t.Run("different bookings never share an article", func(t *testing.T) {
		for round := range 5 {
			if _, err := f.env.Pool.Exec(context.Background(), `DELETE FROM booking_items; DELETE FROM bookings`); err != nil {
				t.Fatal(err)
			}
			// Three overlapping bookings compete for 4 tents wanted 2 at a time.
			a := createBookingWithDates(t, leader, teamID, nextYear+"-05-01", nextYear+"-05-03")
			b := createBookingWithDates(t, leader, teamID, nextYear+"-05-02", nextYear+"-05-04")
			c := createBookingWithDates(t, leader, teamID, nextYear+"-05-03", nextYear+"-05-05")
			resp := runApplies(t, a, b, c)
			total := resp[0]["added"].(float64) + resp[1]["added"].(float64) + resp[2]["added"].(float64)
			var n, distinct int
			f.env.Pool.QueryRow(context.Background(), `SELECT count(*), count(DISTINCT article_id) FROM booking_items`).Scan(&n, &distinct)
			if n != distinct || float64(n) != total || n != 4 {
				t.Fatalf("round %d: expected 4 distinct articles in total, got %d rows / %d distinct (reported %v)", round, n, distinct, total)
			}
		}
	})
}

func TestPackageFlow_Tags(t *testing.T) {
	f := newPkgFixture(t)
	tagsOf := func(t *testing.T, body []byte) []any {
		t.Helper()
		tags, ok := decodeMap(t, body)["tags"].([]any)
		if !ok {
			t.Fatalf("tags must be an array, got %s", body)
		}
		return tags
	}
	asStrings := func(in []any) []string {
		out := make([]string, len(in))
		for i, v := range in {
			out[i] = v.(string)
		}
		return out
	}
	expectTags := func(t *testing.T, body []byte, want ...string) {
		t.Helper()
		got := asStrings(tagsOf(t, body))
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("expected tags %q, got %q", want, got)
		}
	}
	create := func(tags any) (int, []byte) {
		return doJSON(t, f.manager, "POST", "/api/v1/packages", map[string]any{"name": "P", "tags": tags})
	}

	t.Run("no tags gives an empty array, never null", func(t *testing.T) {
		pkg := f.create(t, map[string]any{"name": "Utan"})
		if tags, ok := pkg["tags"].([]any); !ok || len(tags) != 0 {
			t.Errorf("expected [], got %v", pkg["tags"])
		}
		_, body := doJSON(t, f.manager, "GET", "/api/v1/packages", nil)
		if tags, ok := decodeList(t, body)[0]["tags"].([]any); !ok || len(tags) != 0 {
			t.Errorf("list: expected [], got %v", decodeList(t, body)[0]["tags"])
		}
	})

	t.Run("normalising", func(t *testing.T) {
		status, body := create([]string{"  Hajk ", "hajk", "Sommar   läger", "", "   ", "HAJK", "Läger  Plats"})
		wantStatus(t, status, http.StatusCreated, body)
		expectTags(t, body, "Hajk", "Sommar läger", "Läger Plats")
	})

	t.Run("spelling is kept as typed, also when other packages use another casing", func(t *testing.T) {
		f.create(t, map[string]any{"name": "Förebild", "tags": []string{"Vinter"}})
		status, body := create([]string{"vinter", "Nytt"})
		wantStatus(t, status, http.StatusCreated, body)
		expectTags(t, body, "vinter", "Nytt")
	})

	t.Run("a package can change the casing of its own tag", func(t *testing.T) {
		pkg := f.create(t, map[string]any{"name": "Ensam", "tags": []string{"Unik"}})
		f.create(t, map[string]any{"name": "Annan", "tags": []string{"Unik"}})
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+pkg["id"].(string), map[string]any{"name": "Ensam", "tags": []string{"UNIK"}})
		wantStatus(t, status, http.StatusOK, body)
		expectTags(t, body, "UNIK")
		// Omitting tags on update keeps the stored ones.
		status, body = doJSON(t, f.manager, "PUT", "/api/v1/packages/"+pkg["id"].(string), map[string]any{"name": "Ensam"})
		wantStatus(t, status, http.StatusOK, body)
		expectTags(t, body, "UNIK")
	})

	t.Run("limits", func(t *testing.T) {
		eleven := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}
		status, body := create(eleven)
		wantStatus(t, status, http.StatusBadRequest, body)
		if decodeMap(t, body)["error"] != "too_many_tags" {
			t.Errorf("unexpected: %s", body)
		}
		status, body = create(eleven[:10])
		wantStatus(t, status, http.StatusCreated, body)
		// Duplicates and empties do not count towards the limit.
		status, body = create(append(append([]string{}, eleven[:10]...), "A", " ", "b"))
		wantStatus(t, status, http.StatusCreated, body)

		status, body = create([]string{strings.Repeat("x", 41)})
		wantStatus(t, status, http.StatusBadRequest, body)
		if decodeMap(t, body)["error"] != "tag_too_long" {
			t.Errorf("unexpected: %s", body)
		}
		status, body = create([]string{strings.Repeat("x", 40)})
		wantStatus(t, status, http.StatusCreated, body)
		// Characters, not bytes: 40 two-byte letters fit, 41 do not.
		status, body = create([]string{strings.Repeat("å", 40)})
		wantStatus(t, status, http.StatusCreated, body)
		status, body = create([]string{strings.Repeat("å", 41)})
		wantStatus(t, status, http.StatusBadRequest, body)
	})

	t.Run("update: omitted keeps, empty clears, new value replaces", func(t *testing.T) {
		pkg := f.create(t, map[string]any{"name": "Taggad", "tags": []string{"Ett", "Två"}})
		id := pkg["id"].(string)
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Taggad 2"})
		wantStatus(t, status, http.StatusOK, body)
		expectTags(t, body, "Ett", "Två")
		status, body = doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Taggad 2", "tags": []string{"Tre"}})
		wantStatus(t, status, http.StatusOK, body)
		expectTags(t, body, "Tre")
		status, body = doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Taggad 2", "tags": []string{}})
		wantStatus(t, status, http.StatusOK, body)
		expectTags(t, body)
		status, body = doJSON(t, f.manager, "PUT", "/api/v1/packages/"+id, map[string]any{"name": "Taggad 2", "tags": []string{strings.Repeat("x", 41)}})
		wantStatus(t, status, http.StatusBadRequest, body)
		_, body = doJSON(t, f.manager, "GET", "/api/v1/packages/"+id, nil)
		expectTags(t, body)
	})
}

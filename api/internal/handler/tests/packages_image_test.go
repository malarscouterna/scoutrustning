package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/malarscouterna/scoutrustning/api/internal/images"
)

// uploadCover posts a multipart cover upload as the given persona.
func (f *pkgFixture) uploadCover(t *testing.T, persona, pkgID string, file []byte, fields map[string]string) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if file != nil {
		fw, _ := w.CreateFormFile("file", "cover.jpg")
		fw.Write(file)
	}
	for k, v := range fields {
		w.WriteField(k, v)
	}
	w.Close()
	req, _ := http.NewRequest("POST", f.env.Server.URL+"/api/v1/packages/"+pkgID+"/image", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Dev-Role-Override", persona)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out bytes.Buffer
	out.ReadFrom(resp.Body)
	return resp.StatusCode, out.Bytes()
}

func (f *pkgFixture) fileExists(fileID string) bool {
	_, err := os.Stat(filepath.Join(f.imgDir, fileID+".webp"))
	return err == nil
}

func (f *pkgFixture) imageRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.env.Pool.QueryRow(context.Background(), `SELECT count(*) FROM product_images`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// cover returns the package's image object (nil when none).
func (f *pkgFixture) cover(t *testing.T, pkgID string) map[string]any {
	t.Helper()
	status, body := doJSON(t, f.manager, "GET", "/api/v1/packages/"+pkgID, nil)
	wantStatus(t, status, http.StatusOK, body)
	img, _ := decodeMap(t, body)["image"].(map[string]any)
	return img
}

func (f *pkgFixture) mustUploadCover(t *testing.T, pkgID string, file []byte, fields map[string]string) map[string]any {
	t.Helper()
	status, body := f.uploadCover(t, "manager-equipment", pkgID, file, fields)
	wantStatus(t, status, http.StatusOK, body)
	img, ok := decodeMap(t, body)["image"].(map[string]any)
	if !ok {
		t.Fatalf("expected an image in %s", body)
	}
	return img
}

func TestPackageImage_Lifecycle(t *testing.T) {
	f := newPkgFixture(t)
	jpg := createTestJPEG(t)
	pkg := f.create(t, map[string]any{"name": "Hajk"})
	id := pkg["id"].(string)

	if pkg["image"] != nil {
		t.Errorf("expected image null on a new package, got %v", pkg["image"])
	}

	first := f.mustUploadCover(t, id, jpg, map[string]string{"title": "Framsidan", "attribution": "Foto: Anna", "format": "landscape"})
	if first["title"] != "Framsidan" || first["attribution"] != "Foto: Anna" || first["format"] != "landscape" ||
		first["id"] == "" || first["file_id"] != first["id"] {
		t.Errorf("unexpected image: %v", first)
	}
	firstFile := first["file_id"].(string)
	if !f.fileExists(firstFile) || f.imageRows(t) != 1 {
		t.Fatalf("expected the file on disk and one product_images row")
	}
	if got := f.cover(t, id); got["id"] != first["id"] {
		t.Errorf("GET should return the cover, got %v", got)
	}
	_, body := doJSON(t, f.manager, "GET", "/api/v1/packages", nil)
	if list := decodeList(t, body); list[0]["image"] == nil {
		t.Errorf("list should carry the cover: %s", body)
	}

	t.Run("replacing removes the old row and its files", func(t *testing.T) {
		second := f.mustUploadCover(t, id, jpg, map[string]string{"format": "square"})
		if second["file_id"] == firstFile || second["format"] != "square" {
			t.Errorf("unexpected replacement: %v", second)
		}
		if f.fileExists(firstFile) {
			t.Errorf("old files should be deleted")
		}
		if !f.fileExists(second["file_id"].(string)) || f.imageRows(t) != 1 {
			t.Errorf("expected only the new cover to remain")
		}
	})

	t.Run("delete is idempotent and removes the files", func(t *testing.T) {
		cur := f.cover(t, id)["file_id"].(string)
		status, body := doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+id+"/image", nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if f.cover(t, id) != nil || f.fileExists(cur) || f.imageRows(t) != 0 {
			t.Errorf("expected cover, files and row gone")
		}
		status, body = doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+id+"/image", nil)
		wantStatus(t, status, http.StatusNoContent, body)
	})

	t.Run("upload errors use the product image keys", func(t *testing.T) {
		cases := []struct {
			name   string
			file   []byte
			fields map[string]string
			key    string
		}{
			{"no file", nil, nil, "file_required"},
			{"not an image", []byte("hello world, definitely not an image"), nil, "invalid_file_type"},
			{"bad format", jpg, map[string]string{"format": "wide"}, "invalid_format"},
			{"corrupt image", append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 64)...), nil, "image_processing_failed"},
		}
		for _, tc := range cases {
			status, body := f.uploadCover(t, "manager-equipment", id, tc.file, tc.fields)
			if status != http.StatusBadRequest || decodeMap(t, body)["error"] != tc.key {
				t.Errorf("%s: expected 400 %s, got %d %s", tc.name, tc.key, status, body)
			}
		}
		if f.imageRows(t) != 0 {
			t.Errorf("failed uploads must not leave rows behind")
		}
		entries, _ := os.ReadDir(f.imgDir)
		if len(entries) != 0 {
			t.Errorf("failed uploads must not leave files behind: %v", entries)
		}
	})

	t.Run("file too large", func(t *testing.T) {
		big := make([]byte, images.MaxUploadSize+2048)
		copy(big, jpg)
		status, body := f.uploadCover(t, "manager-equipment", id, big, nil)
		if status != http.StatusBadRequest || decodeMap(t, body)["error"] != "file_too_large" {
			t.Errorf("expected 400 file_too_large, got %d %s", status, body)
		}
	})
}

func TestPackageImage_AccessAndTenancy(t *testing.T) {
	f := newPkgFixture(t)
	jpg := createTestJPEG(t)
	visible := f.create(t, map[string]any{"name": "Synligt"})["id"].(string)
	hidden := f.create(t, map[string]any{"name": "Dolt", "visibility": "manager"})["id"].(string)
	cover := f.mustUploadCover(t, visible, jpg, nil)

	var otherPkg string
	if err := f.env.Pool.QueryRow(context.Background(), `INSERT INTO packages (group_id, name) VALUES ('999', 'Främmande') RETURNING id`).Scan(&otherPkg); err != nil {
		t.Fatal(err)
	}

	call := func(persona, method, pkg string) int {
		switch method {
		case "upload":
			s, _ := f.uploadCover(t, persona, pkg, jpg, nil)
			return s
		case "shared":
			s, _ := doJSON(t, f.env.ClientAs(persona), "POST", "/api/v1/packages/"+pkg+"/image/from-shared", map[string]any{"source_image_id": cover["id"]})
			return s
		default:
			s, _ := doJSON(t, f.env.ClientAs(persona), "DELETE", "/api/v1/packages/"+pkg+"/image", nil)
			return s
		}
	}

	t.Run("below package_manage_role is 403 for every endpoint", func(t *testing.T) {
		for _, persona := range []string{"view-only", "leader-yggdrasil"} {
			for _, m := range []string{"upload", "shared", "delete"} {
				if got := call(persona, m, visible); got != http.StatusForbidden {
					t.Errorf("%s %s: expected 403, got %d", persona, m, got)
				}
			}
		}
		if f.cover(t, visible) == nil {
			t.Errorf("forbidden calls must not remove the cover")
		}
	})

	t.Run("hidden and foreign packages are 404", func(t *testing.T) {
		for _, m := range []string{"upload", "shared", "delete"} {
			if got := call("project-leader", m, hidden); got != http.StatusNotFound {
				t.Errorf("trusted %s on hidden package: expected 404, got %d", m, got)
			}
			if got := call("manager-equipment", m, otherPkg); got != http.StatusNotFound {
				t.Errorf("%s on another group's package: expected 404, got %d", m, got)
			}
			if got := call("manager-equipment", m, "not-a-uuid"); got != http.StatusBadRequest {
				t.Errorf("%s with a bad id: expected 400, got %d", m, got)
			}
		}
	})

	t.Run("image_upload_role does not apply, package_manage_role does", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/group-settings", map[string]any{"image_upload_role": "manager"})
		wantStatus(t, status, http.StatusOK, body)
		if got := call("project-leader", "upload", visible); got != http.StatusOK {
			t.Errorf("trusted upload with image_upload_role=manager: expected 200, got %d", got)
		}
		doJSON(t, f.manager, "PUT", "/api/v1/group-settings", map[string]any{"image_upload_role": "view", "package_manage_role": "manager"})
		if got := call("project-leader", "upload", visible); got != http.StatusForbidden {
			t.Errorf("trusted upload with package_manage_role=manager: expected 403, got %d", got)
		}
	})
}

func TestPackageImage_FromShared(t *testing.T) {
	f := newPkgFixture(t)
	jpg := createTestJPEG(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")
	pkgA := f.create(t, map[string]any{"name": "A"})["id"].(string)
	pkgB := f.create(t, map[string]any{"name": "B"})["id"].(string)

	// An article image, uploaded through the existing endpoint.
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", "a.jpg")
	fw.Write(jpg)
	w.WriteField("commercial_name", "Tält")
	w.WriteField("location_id", f.locs["Kammaren"])
	w.WriteField("title", "Tältbild")
	w.WriteField("attribution", "Foto: Bo")
	w.Close()
	req, _ := http.NewRequest("POST", f.env.Server.URL+"/api/v1/images/product", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Dev-Role-Override", "manager-equipment")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var up struct {
		Image map[string]any `json:"image"`
	}
	json.NewDecoder(resp.Body).Decode(&up)
	resp.Body.Close()
	articleImage := up.Image["id"].(string)
	file := up.Image["file_id"].(string)

	fromShared := func(client string, pkg, source string) (int, []byte) {
		return doJSON(t, f.env.ClientAs(client), "POST", "/api/v1/packages/"+pkg+"/image/from-shared", map[string]any{"source_image_id": source, "title": "Paketbild"})
	}

	status, body := fromShared("manager-equipment", pkgA, articleImage)
	wantStatus(t, status, http.StatusOK, body)
	img := decodeMap(t, body)["image"].(map[string]any)
	if img["id"] == articleImage || img["file_id"] != file || img["title"] != "Paketbild" || img["attribution"] != "Foto: Bo" {
		t.Errorf("expected the package's own row on the same file, got %v", img)
	}
	var isRef bool
	f.env.Pool.QueryRow(context.Background(), `SELECT is_reference FROM product_images WHERE id = $1`, img["id"]).Scan(&isRef)
	if !isRef || f.imageRows(t) != 2 {
		t.Errorf("expected a second, reference row (rows=%d, ref=%v)", f.imageRows(t), isRef)
	}
	status, body = fromShared("manager-equipment", pkgB, articleImage)
	wantStatus(t, status, http.StatusOK, body)

	t.Run("deleting the article image leaves the covers and the file", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "DELETE", "/api/v1/images/product/"+articleImage+"?commercial_name=Tält&location_id="+f.locs["Kammaren"], nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if f.cover(t, pkgA) == nil || f.cover(t, pkgB) == nil || !f.fileExists(file) {
			t.Errorf("covers and file must survive the article image being deleted")
		}
	})

	t.Run("the file goes with the last reference", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkgA+"/image", nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if f.cover(t, pkgA) != nil || f.cover(t, pkgB) == nil || !f.fileExists(file) {
			t.Errorf("B still references the file")
		}
		status, body = doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkgB+"/image", nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if f.fileExists(file) || f.imageRows(t) != 0 {
			t.Errorf("expected the file and all rows removed")
		}
	})

	t.Run("replacing a cover with its own file keeps the file", func(t *testing.T) {
		own := f.mustUploadCover(t, pkgA, jpg, nil)
		status, body := fromShared("manager-equipment", pkgA, own["id"].(string))
		wantStatus(t, status, http.StatusOK, body)
		got := decodeMap(t, body)["image"].(map[string]any)
		if got["id"] == own["id"] || got["file_id"] != own["file_id"] || !f.fileExists(own["file_id"].(string)) || f.imageRows(t) != 1 {
			t.Errorf("expected a new row on the same, surviving file: %v", got)
		}
	})

	t.Run("source rules", func(t *testing.T) {
		status, body := fromShared("manager-equipment", pkgA, "00000000-0000-0000-0000-000000000000")
		wantStatus(t, status, http.StatusNotFound, body)
		if decodeMap(t, body)["error"] != "source_image_not_found" {
			t.Errorf("unexpected: %s", body)
		}
		status, body = doJSON(t, f.manager, "POST", "/api/v1/packages/"+pkgA+"/image/from-shared", map[string]any{})
		wantStatus(t, status, http.StatusBadRequest, body)

		// Another group's image: not usable unless shared.
		other := f.env.ClientAs("other-kar-leader")
		ensureUser(t, other)
		ctx := context.Background()
		var foreign string
		if err := f.env.Pool.QueryRow(ctx, `INSERT INTO product_images (id, file_id, group_id, uploaded_by, format)
			SELECT gen_random_uuid(), gen_random_uuid(), '999', id, 'landscape' FROM users WHERE group_id = '999' LIMIT 1 RETURNING id`).Scan(&foreign); err != nil {
			t.Fatal(err)
		}
		status, body = fromShared("manager-equipment", pkgA, foreign)
		wantStatus(t, status, http.StatusForbidden, body)
		if decodeMap(t, body)["error"] != "image_not_shared" {
			t.Errorf("unexpected: %s", body)
		}
		if f.cover(t, pkgA) == nil {
			t.Errorf("a refused source must leave the cover alone")
		}
		f.env.Pool.Exec(ctx, `UPDATE product_images SET shared = true WHERE id = $1`, foreign)
		status, body = fromShared("manager-equipment", pkgA, foreign)
		wantStatus(t, status, http.StatusOK, body)
		// The shared image is listed for other groups, its reference row is not.
		_, body = doJSON(t, f.manager, "GET", "/api/v1/images/shared", nil)
		for _, im := range decodeList(t, body) {
			if im["id"] == f.cover(t, pkgA)["id"] {
				t.Errorf("a package's reference row must not appear in the shared list")
			}
		}
	})
}

func TestPackageImage_DeletePackageAndMyImages(t *testing.T) {
	f := newPkgFixture(t)
	jpg := createTestJPEG(t)

	t.Run("deleting a package removes its cover row and files", func(t *testing.T) {
		pkg := f.create(t, map[string]any{"name": "Gammalt"})["id"].(string)
		img := f.mustUploadCover(t, pkg, jpg, nil)
		doJSON(t, f.manager, "PUT", "/api/v1/packages/"+pkg, map[string]any{"name": "Gammalt", "archived": true})
		status, body := doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkg, nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if f.fileExists(img["file_id"].(string)) || f.imageRows(t) != 0 {
			t.Errorf("expected the cover row and files to be gone")
		}
	})

	t.Run("deleting a package keeps a file another row still uses", func(t *testing.T) {
		pkg := f.create(t, map[string]any{"name": "Delar fil"})["id"].(string)
		img := f.mustUploadCover(t, pkg, jpg, map[string]string{"shared": "true"})
		pkg2 := f.create(t, map[string]any{"name": "Andra"})["id"].(string)
		status, body := doJSON(t, f.manager, "POST", "/api/v1/packages/"+pkg2+"/image/from-shared", map[string]any{"source_image_id": img["id"]})
		wantStatus(t, status, http.StatusOK, body)
		doJSON(t, f.manager, "PUT", "/api/v1/packages/"+pkg, map[string]any{"name": "Delar fil", "archived": true})
		status, body = doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkg, nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if !f.fileExists(img["file_id"].(string)) || f.cover(t, pkg2) == nil {
			t.Errorf("the second package's cover and the file must survive")
		}
		doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkg2+"/image", nil)
	})

	t.Run("my images lists the cover and deleting it clears the package", func(t *testing.T) {
		pkg := f.create(t, map[string]any{"name": "Mitt paket"})["id"].(string)
		img := f.mustUploadCover(t, pkg, jpg, nil)
		imgID := img["id"].(string)

		_, body := doJSON(t, f.manager, "GET", "/api/v1/images/my", nil)
		found := false
		for _, im := range decodeList(t, body) {
			found = found || im["id"] == imgID
		}
		if !found {
			t.Fatalf("expected the cover among my images: %s", body)
		}

		status, body := doJSON(t, f.manager, "GET", "/api/v1/images/my/"+imgID+"/packages", nil)
		wantStatus(t, status, http.StatusOK, body)
		users := decodeList(t, body)
		if len(users) != 1 || users[0]["id"] != pkg || users[0]["name"] != "Mitt paket" {
			t.Errorf("expected the package in the usage list, got %s", body)
		}
		// The articles list keeps its shape: an array, here empty.
		status, body = doJSON(t, f.manager, "GET", "/api/v1/images/my/"+imgID+"/articles", nil)
		wantStatus(t, status, http.StatusOK, body)
		if len(decodeList(t, body)) != 0 {
			t.Errorf("expected no articles, got %s", body)
		}

		status, body = doJSON(t, f.manager, "DELETE", "/api/v1/images/my/"+imgID, nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if f.cover(t, pkg) != nil || f.fileExists(img["file_id"].(string)) {
			t.Errorf("expected the cover cleared and the file removed")
		}
		status, body = doJSON(t, f.manager, "GET", "/api/v1/images/my/"+imgID+"/packages", nil)
		wantStatus(t, status, http.StatusNotFound, body)
	})

	t.Run("usage list is refused for another group's user", func(t *testing.T) {
		pkg := f.create(t, map[string]any{"name": "Egen grupp"})["id"].(string)
		img := f.mustUploadCover(t, pkg, jpg, map[string]string{"shared": "true"})
		other := f.env.ClientAs("other-kar-leader")
		status, body := doJSON(t, other, "GET", "/api/v1/images/my/"+img["id"].(string)+"/packages", nil)
		wantStatus(t, status, http.StatusForbidden, body)
		if !strings.Contains(string(mustJSON(f.cover(t, pkg))), img["id"].(string)) {
			t.Errorf("cover unexpectedly changed")
		}
	})
}

// uploadArticleImage uploads an article image through POST /images/product as
// the persona and returns the image object.
func (f *pkgFixture) uploadArticleImage(t *testing.T, persona, commercial, location, title string) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", "a.jpg")
	fw.Write(createTestJPEG(t))
	w.WriteField("commercial_name", commercial)
	w.WriteField("location_id", f.locs[location])
	w.WriteField("title", title)
	w.Close()
	req, _ := http.NewRequest("POST", f.env.Server.URL+"/api/v1/images/product", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Dev-Role-Override", persona)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var up struct {
		Image map[string]any `json:"image"`
	}
	json.NewDecoder(resp.Body).Decode(&up)
	if resp.StatusCode != http.StatusOK || up.Image == nil {
		t.Fatalf("article image upload failed: %d", resp.StatusCode)
	}
	return up.Image
}

// articleImages returns GET /images/product for the article group as the persona.
func (f *pkgFixture) articleImages(t *testing.T, persona, commercial, location string) []map[string]any {
	t.Helper()
	status, body := doJSON(t, f.env.ClientAs(persona), "GET", "/api/v1/images/product?commercial_name="+commercial+"&location_id="+f.locs[location], nil)
	wantStatus(t, status, http.StatusOK, body)
	return decodeList(t, body)
}

func (f *pkgFixture) setCoverFromShared(t *testing.T, pkg, source string) map[string]any {
	t.Helper()
	status, body := doJSON(t, f.manager, "POST", "/api/v1/packages/"+pkg+"/image/from-shared", map[string]any{"source_image_id": source, "title": "Paketbild"})
	wantStatus(t, status, http.StatusOK, body)
	return decodeMap(t, body)["image"].(map[string]any)
}

func TestPackageImage_CoverDoesNotInterfereWithArticleImages(t *testing.T) {
	f := newPkgFixture(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")
	pkg := f.create(t, map[string]any{"name": "P"})["id"].(string)
	loc := f.locs["Kammaren"]

	t.Run("an article image used as a cover stays the article's own row", func(t *testing.T) {
		article := f.uploadArticleImage(t, "leader-yggdrasil", "Tält", "Kammaren", "Tältbild")
		cover := f.setCoverFromShared(t, pkg, article["id"].(string))
		if cover["id"] == article["id"] || cover["file_id"] != article["file_id"] {
			t.Fatalf("expected a second row on the same file, got %v", cover)
		}

		list := f.articleImages(t, "leader-yggdrasil", "Tält", "Kammaren")
		if len(list) != 1 || list[0]["id"] != article["id"] || list[0]["title"] != "Tältbild" {
			t.Fatalf("expected exactly the article's own row, got %v", list)
		}

		// The cover's id is not an article image, whoever asks.
		for _, persona := range []string{"manager-equipment", "leader-yggdrasil"} {
			status, body := doJSON(t, f.env.ClientAs(persona), "DELETE", "/api/v1/images/product/"+cover["id"].(string)+"?commercial_name=Tält&location_id="+loc, nil)
			wantStatus(t, status, http.StatusNotFound, body)
			if decodeMap(t, body)["error"] != "image_not_found" {
				t.Errorf("unexpected: %s", body)
			}
		}
		if f.cover(t, pkg) == nil {
			t.Fatalf("a refused delete must leave the cover alone")
		}

		// The original uploader (book level) deletes their own row; the cover survives.
		status, body := doJSON(t, f.env.ClientAs("leader-yggdrasil"), "DELETE", "/api/v1/images/product/"+article["id"].(string)+"?commercial_name=Tält&location_id="+loc, nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if got := f.cover(t, pkg); got == nil || got["id"] != cover["id"] || !f.fileExists(article["file_id"].(string)) {
			t.Errorf("the cover and the file must survive, got %v", got)
		}
		if list := f.articleImages(t, "manager-equipment", "Tält", "Kammaren"); len(list) != 0 {
			t.Errorf("the article should have no images left, got %v", list)
		}
		doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkg+"/image", nil)
	})

	t.Run("an uploaded cover picked for an article gives the article its own row", func(t *testing.T) {
		cover := f.mustUploadCover(t, pkg, createTestJPEG(t), map[string]string{"shared": "true", "title": "Original"})
		status, body := doJSON(t, f.manager, "POST", "/api/v1/images/product/from-shared", map[string]any{
			"source_image_id": cover["id"], "commercial_name": "Tält", "location_id": loc, "title": "Artikelbild",
		})
		wantStatus(t, status, http.StatusOK, body)
		own := decodeMap(t, body)["image"].(map[string]any)
		if own["id"] == cover["id"] {
			t.Fatalf("expected a new row for the article")
		}

		list := f.articleImages(t, "manager-equipment", "Tält", "Kammaren")
		if len(list) != 1 || list[0]["id"] != own["id"] || list[0]["title"] != "Artikelbild" {
			t.Fatalf("expected exactly the article's own row, got %v", list)
		}
		// Deleting it removes the article's row; the cover and file stay.
		status, body = doJSON(t, f.manager, "DELETE", "/api/v1/images/product/"+own["id"].(string)+"?commercial_name=Tält&location_id="+loc, nil)
		wantStatus(t, status, http.StatusNoContent, body)
		if got := f.cover(t, pkg); got == nil || got["id"] != cover["id"] || !f.fileExists(cover["file_id"].(string)) {
			t.Errorf("the cover and the file must survive, got %v", got)
		}
		doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkg+"/image", nil)
	})

	t.Run("an article image with no cover is listed as before", func(t *testing.T) {
		article := f.uploadArticleImage(t, "manager-equipment", "Tält", "Kammaren", "Ensam")
		list := f.articleImages(t, "manager-equipment", "Tält", "Kammaren")
		if len(list) != 1 || list[0]["id"] != article["id"] {
			t.Errorf("expected the article image, got %v", list)
		}
	})
}

func TestPackageImage_UsageListVisibility(t *testing.T) {
	f := newPkgFixture(t)
	jpg := createTestJPEG(t)
	trusted := f.env.ClientAs("project-leader")
	ensureUser(t, trusted)

	pkg := f.create(t, map[string]any{"name": "Hemligt paket", "visibility": "book"})["id"].(string)
	status, body := f.uploadCover(t, "project-leader", pkg, jpg, nil)
	wantStatus(t, status, http.StatusOK, body)
	img := decodeMap(t, body)["image"].(map[string]any)
	usage := "/api/v1/images/my/" + img["id"].(string) + "/packages"

	t.Run("a visible package is named", func(t *testing.T) {
		status, body := doJSON(t, trusted, "GET", usage, nil)
		wantStatus(t, status, http.StatusOK, body)
		list := decodeList(t, body)
		if len(list) != 1 || list[0]["id"] != pkg || list[0]["name"] != "Hemligt paket" {
			t.Errorf("expected the package, got %s", body)
		}
	})

	t.Run("only the uploader or a manager may ask", func(t *testing.T) {
		for _, persona := range []string{"leader-yggdrasil", "view-only", "other-kar-leader"} {
			status, body := doJSON(t, f.env.ClientAs(persona), "GET", usage, nil)
			wantStatus(t, status, http.StatusForbidden, body)
			if decodeMap(t, body)["error"] != "can_only_delete_own_images" {
				t.Errorf("%s: unexpected %s", persona, body)
			}
		}
		status, body := doJSON(t, f.manager, "GET", usage, nil)
		wantStatus(t, status, http.StatusOK, body)
		status, body = doJSON(t, trusted, "GET", "/api/v1/images/my/00000000-0000-0000-0000-000000000000/packages", nil)
		wantStatus(t, status, http.StatusNotFound, body)
		status, body = doJSON(t, trusted, "GET", "/api/v1/images/my/not-an-id/packages", nil)
		wantStatus(t, status, http.StatusBadRequest, body)
	})

	t.Run("a package above the caller's access is hidden", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+pkg, map[string]any{"name": "Hemligt paket", "visibility": "manager"})
		wantStatus(t, status, http.StatusOK, body)
		status, body = doJSON(t, trusted, "GET", usage, nil)
		wantStatus(t, status, http.StatusOK, body)
		list := decodeList(t, body)
		if len(list) != 1 || list[0]["id"] != nil || list[0]["name"] != nil {
			t.Errorf("expected {id: null, name: null}, got %s", body)
		}
		if strings.Contains(string(body), "Hemligt") {
			t.Errorf("the name must not leak: %s", body)
		}
		status, body = doJSON(t, f.manager, "GET", usage, nil)
		wantStatus(t, status, http.StatusOK, body)
		if list := decodeList(t, body); len(list) != 1 || list[0]["name"] != "Hemligt paket" {
			t.Errorf("a manager sees the package, got %s", body)
		}
	})

	t.Run("an archived package is hidden below package_manage_role", func(t *testing.T) {
		status, body := doJSON(t, f.manager, "PUT", "/api/v1/packages/"+pkg, map[string]any{"name": "Hemligt paket", "visibility": "book", "archived": true})
		wantStatus(t, status, http.StatusOK, body)
		status, body = doJSON(t, trusted, "GET", usage, nil)
		wantStatus(t, status, http.StatusOK, body)
		if list := decodeList(t, body); len(list) != 1 || list[0]["name"] != "Hemligt paket" {
			t.Errorf("trusted may manage packages, so sees the archived one, got %s", body)
		}
		status, body = doJSON(t, f.manager, "PUT", "/api/v1/group-settings", map[string]any{"package_manage_role": "manager"})
		wantStatus(t, status, http.StatusOK, body)
		status, body = doJSON(t, trusted, "GET", usage, nil)
		wantStatus(t, status, http.StatusOK, body)
		if list := decodeList(t, body); len(list) != 1 || list[0]["id"] != nil || list[0]["name"] != nil {
			t.Errorf("expected the archived package hidden, got %s", body)
		}
	})
}

func TestPackageImage_UsageCounts(t *testing.T) {
	f := newPkgFixture(t)
	jpg := createTestJPEG(t)
	f.article(t, "Tält", "Tält 1", "Kammaren")
	f.article(t, "Stortält", "Stortält 1", "Kammaren")
	pkgA := f.create(t, map[string]any{"name": "A"})["id"].(string)
	pkgB := f.create(t, map[string]any{"name": "B"})["id"].(string)

	counts := func(t *testing.T, imageID string) (float64, float64) {
		t.Helper()
		status, body := doJSON(t, f.manager, "GET", "/api/v1/images/my", nil)
		wantStatus(t, status, http.StatusOK, body)
		for _, im := range decodeList(t, body) {
			if im["id"] == imageID {
				return im["own_group_count"].(float64), im["other_group_count"].(float64)
			}
		}
		t.Fatalf("image %s not in my images: %s", imageID, body)
		return 0, 0
	}

	t.Run("covers made from an article image are not extra places", func(t *testing.T) {
		article := f.uploadArticleImage(t, "manager-equipment", "Tält", "Kammaren", "Tältbild")
		id := article["id"].(string)
		if own, other := counts(t, id); own != 1 || other != 0 {
			t.Fatalf("baseline: own=%v other=%v", own, other)
		}
		f.setCoverFromShared(t, pkgA, id)
		f.setCoverFromShared(t, pkgB, id)
		if own, other := counts(t, id); own != 1 || other != 0 {
			t.Errorf("covers must not count: own=%v other=%v", own, other)
		}
		// A second article using the image is a real place and still counts.
		status, body := doJSON(t, f.manager, "POST", "/api/v1/images/product/from-shared", map[string]any{
			"source_image_id": id, "commercial_name": "Stortält", "location_id": f.locs["Kammaren"],
		})
		wantStatus(t, status, http.StatusOK, body)
		if own, _ := counts(t, id); own != 2 {
			t.Errorf("expected the article reference to count, got own=%v", own)
		}
		doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkgA+"/image", nil)
		doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkgB+"/image", nil)
	})

	t.Run("an uploaded cover counts as itself", func(t *testing.T) {
		cover := f.mustUploadCover(t, pkgA, jpg, map[string]string{"shared": "true"})
		if own, other := counts(t, cover["id"].(string)); own != 1 || other != 0 {
			t.Errorf("own=%v other=%v", own, other)
		}
		// Another package reusing it does not add a place either.
		f.setCoverFromShared(t, pkgB, cover["id"].(string))
		if own, _ := counts(t, cover["id"].(string)); own != 1 {
			t.Errorf("own=%v", own)
		}
		doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkgB+"/image", nil)
		doJSON(t, f.manager, "DELETE", "/api/v1/packages/"+pkgA+"/image", nil)
	})

	t.Run("other groups count once per group, and covers only when alone", func(t *testing.T) {
		article := f.uploadArticleImage(t, "manager-equipment", "Tält", "Kammaren", "Delad")
		id, file := article["id"].(string), article["file_id"].(string)
		ensureUser(t, f.env.ClientAs("other-kar-leader"))
		ctx := context.Background()
		insert := func(cover bool) string {
			var rowID string
			if err := f.env.Pool.QueryRow(ctx, `INSERT INTO product_images (id, file_id, group_id, uploaded_by, format, is_reference)
				SELECT gen_random_uuid(), $1, '999', id, 'landscape', true FROM users WHERE group_id = '999' LIMIT 1 RETURNING id`, file).Scan(&rowID); err != nil {
				t.Fatal(err)
			}
			if cover {
				if _, err := f.env.Pool.Exec(ctx, `INSERT INTO packages (group_id, name, image_id) VALUES ('999', 'Främmande', $1)`, rowID); err != nil {
					t.Fatal(err)
				}
			}
			return rowID
		}
		// Only a cover: the other group still keeps the file, so it counts.
		insert(true)
		if _, other := counts(t, id); other != 1 {
			t.Errorf("a lone cover is a use: other=%v", other)
		}
		// The same group also uses it for an article: still one place.
		insert(false)
		if _, other := counts(t, id); other != 1 {
			t.Errorf("article row plus cover is one place: other=%v", other)
		}
	})
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

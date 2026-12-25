package images

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// Helpers shared by the product image endpoints and other features that attach
// a product image (for example package covers).

// Files stores and removes the files of one image on disk.
type Files struct {
	Dir string
}

// Save writes the source, thumbnail and (when present) square variant.
func (f Files) Save(result *ProcessResult) error {
	if err := os.MkdirAll(f.Dir, 0755); err != nil {
		return err
	}

	sourcePath := filepath.Join(f.Dir, result.ID+".webp")
	thumbPath := filepath.Join(f.Dir, result.ID+"_thumb.webp")
	squarePath := filepath.Join(f.Dir, result.ID+"_square.webp")

	cleanup := func() {
		os.Remove(sourcePath)
		os.Remove(thumbPath)
		os.Remove(squarePath)
	}

	if err := os.WriteFile(sourcePath, result.Source, 0644); err != nil {
		cleanup()
		return err
	}
	if err := os.WriteFile(thumbPath, result.Thumbnail, 0644); err != nil {
		cleanup()
		return err
	}
	// Square variants are omitted for square-format images (their thumbnail
	// is already 1:1).
	if len(result.Square) > 0 {
		if err := os.WriteFile(squarePath, result.Square, 0644); err != nil {
			cleanup()
			return err
		}
	}
	return nil
}

// Delete removes every variant of the file. Callers must first make sure no
// product_images row references the file_id any more.
func (f Files) Delete(fileID string) {
	os.Remove(filepath.Join(f.Dir, fileID+".webp"))
	os.Remove(filepath.Join(f.Dir, fileID+"_thumb.webp"))
	os.Remove(filepath.Join(f.Dir, fileID+"_square.webp"))
}

// ReadUploadedFile reads and validates the multipart "file" part of an image
// upload. On failure it writes the error response and returns false.
func ReadUploadedFile(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadSize+1024)
	if err := r.ParseMultipartForm(MaxUploadSize); err != nil {
		writeError(w, http.StatusBadRequest, "file_too_large")
		return nil, false
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file_required")
		return nil, false
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "read_failed")
		return nil, false
	}
	if !detectMIME(data) {
		writeError(w, http.StatusBadRequest, "invalid_file_type")
		return nil, false
	}
	return data, true
}

// ProductMeta is the metadata sent with a product image upload.
type ProductMeta struct {
	Title       string
	Description string
	Format      string
	Shared      bool
	Attribution string
}

// ParseProductMeta reads the metadata form fields of a product image upload.
// On failure it writes the error response and returns false.
func ParseProductMeta(w http.ResponseWriter, r *http.Request) (ProductMeta, bool) {
	meta := ProductMeta{
		Title:       r.FormValue("title"),
		Description: r.FormValue("description"),
		Format:      r.FormValue("format"),
		Shared:      r.FormValue("shared") == "true",
		Attribution: r.FormValue("attribution"),
	}
	if meta.Format == "" {
		meta.Format = "landscape"
	}
	if meta.Format != "landscape" && meta.Format != "portrait" && meta.Format != "square" {
		writeError(w, http.StatusBadRequest, "invalid_format")
		return ProductMeta{}, false
	}
	return meta, true
}

// SharedSource looks up an image another feature wants to reuse. It must be
// the caller's own group's image or one marked shared. On failure it writes the
// error response and returns false.
func SharedSource(w http.ResponseWriter, r *http.Request, q *db.Queries, groupID, sourceImageID string) (db.GetProductImageRow, bool) {
	var sourceID pgtype.UUID
	sourceID.Scan(sourceImageID)
	source, err := q.GetProductImage(r.Context(), sourceID)
	if err != nil {
		writeError(w, http.StatusNotFound, "source_image_not_found")
		return db.GetProductImageRow{}, false
	}
	if !source.Shared && source.GroupID != groupID {
		writeError(w, http.StatusForbidden, "image_not_shared")
		return db.GetProductImageRow{}, false
	}
	return source, true
}

// InsertSharedReference creates the caller's group's own product_images row on
// the source's file, so deleting either row leaves the other (and the file)
// intact.
func InsertSharedReference(ctx context.Context, q *db.Queries, source db.GetProductImageRow, groupID, memberID, title, description string) (db.ProductImage, error) {
	var newID pgtype.UUID
	newID.Scan(uuid.New().String())
	return q.InsertProductImage(ctx, db.InsertProductImageParams{
		ID:          newID,
		FileID:      source.FileID,
		GroupID:     groupID,
		UploadedBy:  memberID,
		Title:       title,
		Description: description,
		Format:      source.Format,
		Shared:      false,
		Attribution: source.Attribution,
		IsReference: true,
	})
}

// InsertUpload creates the product_images row for a freshly processed upload.
// The row id equals the file id so image URLs work.
func InsertUpload(ctx context.Context, q *db.Queries, result *ProcessResult, meta ProductMeta, groupID, memberID string) (db.ProductImage, error) {
	var fileID pgtype.UUID
	fileID.Scan(result.ID)
	return q.InsertProductImage(ctx, db.InsertProductImageParams{
		ID:          fileID,
		FileID:      fileID,
		GroupID:     groupID,
		UploadedBy:  memberID,
		Title:       meta.Title,
		Description: meta.Description,
		Format:      meta.Format,
		Shared:      meta.Shared,
		Attribution: meta.Attribution,
		IsReference: false,
	})
}

// WriteError writes the JSON error shape the image endpoints use.
func WriteError(w http.ResponseWriter, status int, key string) {
	writeError(w, status, key)
}

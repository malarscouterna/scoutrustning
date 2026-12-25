package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/images"
)

// Package covers are ordinary product_images rows owned by the package alone
// (never shared with an article), so removing the package or the cover removes
// the row, and files are deleted only once no row references the file_id.
// image_upload_role does not apply: package_manage_role governs covers.

var errPackageGone = errors.New("package not found")

// managedPackage checks the caller may manage packages and that the package
// exists and is visible to them. It writes the error response on failure.
func (h *PackageHandler) managedPackage(w http.ResponseWriter, r *http.Request) (auth.Claims, db.Package, bool) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	if !h.canManage(r, claims) {
		WriteError(w, http.StatusForbidden, "forbidden")
		return claims, db.Package{}, false
	}
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return claims, db.Package{}, false
	}
	pkg, err := h.Q.GetPackage(r.Context(), db.GetPackageParams{
		ID: id, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "package not found")
		return claims, db.Package{}, false
	}
	return claims, pkg, true
}

// removeCoverRow deletes a package's cover row. When no other row references
// the file it returns the file_id (Valid) so the caller can delete the files
// after the transaction has committed.
func (h *PackageHandler) removeCoverRow(ctx context.Context, q *db.Queries, groupID string, imageID pgtype.UUID) (pgtype.UUID, error) {
	if !imageID.Valid {
		return pgtype.UUID{}, nil
	}
	row, err := q.GetProductImage(ctx, imageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, nil
	}
	if err != nil {
		return pgtype.UUID{}, err
	}
	if err := q.DeleteProductImage(ctx, db.DeleteProductImageParams{ID: imageID, GroupID: groupID}); err != nil {
		return pgtype.UUID{}, err
	}
	refs, err := q.CountProductImagesByFileId(ctx, row.FileID)
	if err != nil {
		return pgtype.UUID{}, err
	}
	if refs == 0 {
		return row.FileID, nil
	}
	return pgtype.UUID{}, nil
}

func (h *PackageHandler) deleteOrphanedFiles(fileID pgtype.UUID) {
	if fileID.Valid {
		images.Files{Dir: h.ImageDir}.Delete(formatUUID(fileID))
	}
}

// setCover makes the row created by insert the package's cover in one
// transaction and removes the previous cover row. The previous cover's files
// are deleted after the commit, when nothing references them.
func (h *PackageHandler) setCover(ctx context.Context, claims auth.Claims, packageID pgtype.UUID, insert func(q *db.Queries) (db.ProductImage, error)) error {
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	q := h.Q.WithTx(tx)

	pkg, err := q.GetPackageForUpdate(ctx, db.GetPackageForUpdateParams{
		ID: packageID, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return errPackageGone
	}
	if err != nil {
		return err
	}
	row, err := insert(q)
	if err != nil {
		return err
	}
	if err := q.SetPackageImage(ctx, db.SetPackageImageParams{ID: pkg.ID, GroupID: claims.GroupID, ImageID: row.ID}); err != nil {
		return err
	}
	orphan, err := h.removeCoverRow(ctx, q, claims.GroupID, pkg.ImageID)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	h.deleteOrphanedFiles(orphan)
	return nil
}

func (h *PackageHandler) writePackage(w http.ResponseWriter, r *http.Request, claims auth.Claims, id pgtype.UUID) {
	pkg, err := h.Q.GetPackage(r.Context(), db.GetPackageParams{
		ID: id, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if err != nil {
		WriteError(w, http.StatusNotFound, "package not found")
		return
	}
	out, err := packageResponses(r, h.Q, claims.GroupID, []db.Package{pkg})
	if err != nil {
		slog.Error("failed to load package", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to load package")
		return
	}
	WriteJSON(w, http.StatusOK, out[0])
}

func (h *PackageHandler) coverError(w http.ResponseWriter, err error, key string) {
	if errors.Is(err, errPackageGone) {
		WriteError(w, http.StatusNotFound, "package not found")
		return
	}
	slog.Error("failed to set package cover", "error", err)
	WriteError(w, http.StatusInternalServerError, key)
}

// UploadImage sets or replaces the package's cover from a multipart upload,
// with the same fields, limits and error keys as POST /images/product.
func (h *PackageHandler) UploadImage(w http.ResponseWriter, r *http.Request) {
	claims, pkg, ok := h.managedPackage(w, r)
	if !ok {
		return
	}
	data, ok := images.ReadUploadedFile(w, r)
	if !ok {
		return
	}
	meta, ok := images.ParseProductMeta(w, r)
	if !ok {
		return
	}
	result, err := images.ProcessProductImage(bytes.NewReader(data), meta.Format)
	if err != nil {
		slog.Error("failed to process package image", "error", err)
		images.WriteError(w, http.StatusBadRequest, "image_processing_failed")
		return
	}
	files := images.Files{Dir: h.ImageDir}
	if err := files.Save(result); err != nil {
		slog.Error("failed to save image files", "error", err)
		images.WriteError(w, http.StatusInternalServerError, "save_failed")
		return
	}
	err = h.setCover(r.Context(), claims, pkg.ID, func(q *db.Queries) (db.ProductImage, error) {
		return images.InsertUpload(r.Context(), q, result, meta, claims.GroupID, claims.MemberID)
	})
	if err != nil {
		files.Delete(result.ID)
		h.coverError(w, err, "db_insert_failed")
		return
	}
	h.writePackage(w, r, claims, pkg.ID)
}

// ImageFromShared sets the cover from an existing image the caller may use (the
// group's own or a shared one). The package gets its own product_images row on
// the same file, so deleting the source image does not affect the package.
func (h *PackageHandler) ImageFromShared(w http.ResponseWriter, r *http.Request) {
	claims, pkg, ok := h.managedPackage(w, r)
	if !ok {
		return
	}
	var req struct {
		SourceImageID string `json:"source_image_id"`
		Title         string `json:"title"`
		Description   string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		images.WriteError(w, http.StatusBadRequest, "invalid_request_body")
		return
	}
	if req.SourceImageID == "" {
		images.WriteError(w, http.StatusBadRequest, "source_image_id_required")
		return
	}
	source, ok := images.SharedSource(w, r, h.Q, claims.GroupID, req.SourceImageID)
	if !ok {
		return
	}
	err := h.setCover(r.Context(), claims, pkg.ID, func(q *db.Queries) (db.ProductImage, error) {
		return images.InsertSharedReference(r.Context(), q, source, claims.GroupID, claims.MemberID, req.Title, req.Description)
	})
	if err != nil {
		h.coverError(w, err, "db_insert_failed")
		return
	}
	h.writePackage(w, r, claims, pkg.ID)
}

// DeleteImage removes the package's cover. Idempotent: 204 also when there is none.
func (h *PackageHandler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	claims, pkg, ok := h.managedPackage(w, r)
	if !ok {
		return
	}
	tx, err := h.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to delete image")
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	q := h.Q.WithTx(tx)

	locked, err := q.GetPackageForUpdate(r.Context(), db.GetPackageForUpdateParams{
		ID: pkg.ID, GroupID: claims.GroupID, Visibilities: visibleLevels(claims.MaxAccess),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "package not found")
		return
	}
	if err != nil {
		slog.Error("failed to load package", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to delete image")
		return
	}
	orphan, err := h.removeCoverRow(r.Context(), q, claims.GroupID, locked.ImageID)
	if err != nil {
		slog.Error("failed to delete package cover", "error", err)
		WriteError(w, http.StatusInternalServerError, "failed to delete image")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to delete image")
		return
	}
	h.deleteOrphanedFiles(orphan)
	w.WriteHeader(http.StatusNoContent)
}

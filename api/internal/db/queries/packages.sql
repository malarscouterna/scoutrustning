-- name: ListPackages :many
-- visibilities is the set of package visibility levels the caller may see.
SELECT * FROM packages
WHERE group_id = @group_id
    AND visibility = ANY(@visibilities::text[])
    AND (@include_archived::boolean OR NOT archived)
ORDER BY archived, lower(name), created_at;

-- name: GetPackage :one
SELECT * FROM packages
WHERE id = @id AND group_id = @group_id
    AND visibility = ANY(@visibilities::text[]);

-- name: GetPackageForUpdate :one
SELECT * FROM packages
WHERE id = @id AND group_id = @group_id
    AND visibility = ANY(@visibilities::text[])
FOR UPDATE;

-- name: CreatePackage :one
INSERT INTO packages (group_id, name, description, visibility, tags, created_by)
VALUES (@group_id, @name, @description, @visibility, @tags::text[], @created_by)
RETURNING *;

-- name: UpdatePackage :one
UPDATE packages SET
    name = @name,
    description = @description,
    visibility = @visibility,
    archived = @archived,
    tags = @tags::text[],
    updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: DeletePackage :exec
DELETE FROM packages
WHERE id = @id AND group_id = @group_id;

-- name: ListPackageItems :many
-- Lines of the given packages with their location name and the number of
-- non-archived articles that still belong to the line's product type and
-- location (0 means the line is stale). A line's commercial_name is the
-- product type name: the article's commercial_name, or its common_name when
-- it has none - the same grouping the availability endpoints use.
SELECT pi.id, pi.package_id, pi.commercial_name, pi.location_id,
    l.name AS location_name, pi.quantity,
    (
        SELECT count(*) FROM articles a
        WHERE a.group_id = pi.group_id
            AND a.location_id = pi.location_id
            AND COALESCE(NULLIF(a.commercial_name, ''), a.common_name) = pi.commercial_name
            AND a.status <> 'archived'
    )::int AS available_articles
FROM package_items pi
JOIN locations l ON l.id = pi.location_id AND l.group_id = pi.group_id
WHERE pi.group_id = @group_id AND pi.package_id = ANY(@package_ids::uuid[])
ORDER BY pi.commercial_name, l.name;

-- name: ExistingArticleGroups :many
-- Which of the requested (product type, location) pairs have at least one
-- non-archived article in the group.
SELECT DISTINCT want_name.name::text AS commercial_name, want.location_id::uuid AS location_id
FROM unnest(@names::text[]) WITH ORDINALITY AS want_name(name, ord)
JOIN unnest(@location_ids::uuid[]) WITH ORDINALITY AS want(location_id, ord) ON want.ord = want_name.ord
JOIN articles a ON a.group_id = @group_id
    AND a.location_id = want.location_id
    AND COALESCE(NULLIF(a.commercial_name, ''), a.common_name) = want_name.name
    AND a.status <> 'archived';

-- name: DeletePackageItemsNotIn :exec
-- Removes the package's lines that are not in the given set of (product type,
-- location) pairs. Empty arrays remove every line.
DELETE FROM package_items pi
WHERE pi.group_id = @group_id AND pi.package_id = @package_id
    AND NOT EXISTS (
        SELECT 1 FROM unnest(@names::text[]) WITH ORDINALITY AS keep_name(name, ord)
        JOIN unnest(@location_ids::uuid[]) WITH ORDINALITY AS keep(location_id, ord) ON keep.ord = keep_name.ord
        WHERE keep_name.name = pi.commercial_name AND keep.location_id = pi.location_id
    );

-- name: UpsertPackageItems :exec
INSERT INTO package_items (group_id, package_id, commercial_name, location_id, quantity)
SELECT @group_id, @package_id, line_name.name, line_loc.location_id, line_qty.quantity
FROM unnest(@names::text[]) WITH ORDINALITY AS line_name(name, ord)
JOIN unnest(@location_ids::uuid[]) WITH ORDINALITY AS line_loc(location_id, ord) ON line_loc.ord = line_name.ord
JOIN unnest(@quantities::int[]) WITH ORDINALITY AS line_qty(quantity, ord) ON line_qty.ord = line_name.ord
ON CONFLICT (package_id, commercial_name, location_id)
DO UPDATE SET quantity = EXCLUDED.quantity;

-- name: ListPackageCatalog :many
-- Every (product type, location) group with at least one non-archived article,
-- independent of dates and booking state. These are exactly the groups a
-- package line may be newly added for (see ExistingArticleGroups).
SELECT COALESCE(NULLIF(a.commercial_name, ''), a.common_name)::text AS commercial_name,
    a.location_id, l.name AS location_name,
    MIN(c.name)::text AS category_name,
    count(*)::int AS article_count
FROM articles a
JOIN locations l ON l.id = a.location_id AND l.group_id = a.group_id
JOIN categories c ON c.id = a.category_id
WHERE a.group_id = @group_id AND a.status <> 'archived'
GROUP BY COALESCE(NULLIF(a.commercial_name, ''), a.common_name), a.location_id, l.name
ORDER BY 1, l.name;

-- name: ArticleGroupInUse :one
-- Whether a non-archived article still belongs to the product type at the
-- location. Used when articles are renamed or moved, so package lines only
-- follow once nothing is left under the old key.
SELECT EXISTS (
    SELECT 1 FROM articles
    WHERE group_id = @group_id
        AND location_id = @location_id
        AND COALESCE(NULLIF(commercial_name, ''), common_name) = @scope_key
        AND status <> 'archived'
) AS in_use;

-- name: MergePackageItemsIntoExisting :exec
-- Adds the quantity of lines at the old key to the same package's line at the
-- new key, when that line exists, capped at max_quantity.
UPDATE package_items t SET quantity = LEAST(t.quantity + s.quantity, @max_quantity::int)
FROM package_items s
WHERE s.group_id = @group_id
    AND s.commercial_name = @old_name AND s.location_id = @old_location_id
    AND t.group_id = s.group_id AND t.package_id = s.package_id
    AND t.commercial_name = @new_name AND t.location_id = @new_location_id;

-- name: DeleteMergedPackageItems :exec
-- Removes lines at the old key whose package already has a line at the new key.
DELETE FROM package_items s
WHERE s.group_id = @group_id
    AND s.commercial_name = @old_name AND s.location_id = @old_location_id
    AND EXISTS (
        SELECT 1 FROM package_items t
        WHERE t.group_id = s.group_id AND t.package_id = s.package_id
            AND t.commercial_name = @new_name AND t.location_id = @new_location_id
    );

-- name: MovePackageItems :exec
UPDATE package_items SET commercial_name = @new_name, location_id = @new_location_id
WHERE group_id = @group_id
    AND commercial_name = @old_name AND location_id = @old_location_id;

-- name: ListPackageImages :many
-- Cover images of the given packages (packages without one are absent).
SELECT p.id AS package_id, pi.id AS image_id, pi.file_id, pi.format, pi.title, pi.attribution
FROM packages p
JOIN product_images pi ON pi.id = p.image_id
WHERE p.group_id = @group_id AND p.id = ANY(@package_ids::uuid[]);

-- name: SetPackageImage :exec
UPDATE packages SET image_id = @image_id, updated_at = now()
WHERE id = @id AND group_id = @group_id;

-- name: ListPackagesUsingImage :many
-- Packages whose cover is the given product_images row, with what is needed to
-- decide whether the caller may see each one. package_manage_role falls back to
-- the column default when the group has no settings row.
SELECT p.id, p.name, p.visibility, p.archived,
    COALESCE((SELECT gs.package_manage_role FROM group_settings gs WHERE gs.group_id = p.group_id), 'trusted')::text AS package_manage_role
FROM packages p
WHERE p.group_id = @group_id AND p.image_id = @image_id
ORDER BY lower(p.name);

-- name: ProductImageIsPackageCover :one
-- Whether the product_images row is the cover of any package.
SELECT EXISTS (SELECT 1 FROM packages WHERE image_id = @image_id) AS is_cover;

-- name: CreatePackageEvent :exec
INSERT INTO package_events (group_id, package_id, user_id, event_type, detail)
VALUES (@group_id, @package_id, @user_id, @event_type, @detail);

-- name: ListPackageEvents :many
-- A package's edit history, newest first.
SELECT pe.id, pe.user_id, pe.event_type, pe.detail, pe.created_at,
    u.name AS user_name, u.picture AS user_picture
FROM package_events pe
JOIN users u ON u.id = pe.user_id AND u.group_id = pe.group_id
WHERE pe.group_id = @group_id AND pe.package_id = @package_id
ORDER BY pe.created_at DESC, pe.id;

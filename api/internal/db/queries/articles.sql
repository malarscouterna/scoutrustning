-- name: ListArticles :many
SELECT a.*,
    l.name AS location_name,
    c.name AS category_name
FROM articles a
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
WHERE a.group_id = @group_id
    AND (COALESCE(array_length(@category_ids::uuid[], 1), 0) = 0 OR a.category_id = ANY(@category_ids))
    AND (COALESCE(array_length(@location_ids::uuid[], 1), 0) = 0 OR a.location_id = ANY(@location_ids))
    AND (COALESCE(array_length(@statuses::text[], 1), 0) = 0 OR a.status = ANY(@statuses))
    AND (sqlc.narg('search')::text IS NULL OR a.common_name ILIKE '%' || sqlc.narg('search') || '%' OR a.commercial_name ILIKE '%' || sqlc.narg('search') || '%')
ORDER BY c.sort_order, c.name, a.commercial_name, a.common_name;

-- name: GetArticle :one
SELECT a.*,
    l.name AS location_name,
    c.name AS category_name
FROM articles a
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
WHERE a.id = @id AND a.group_id = @group_id;

-- name: CreateArticle :one
INSERT INTO articles (
    group_id, commercial_name, common_name, category_id, location_id,
    status, individually_tracked, approval_level,
    description, instructions, purchase_date, purchase_price, place, manager_notes
) VALUES (
    @group_id, @commercial_name, @common_name, @category_id, @location_id,
    @status, @individually_tracked, @approval_level,
    @description, @instructions, @purchase_date, @purchase_price, @place, @manager_notes
)
RETURNING *;

-- name: UpdateArticle :one
UPDATE articles SET
    commercial_name = @commercial_name,
    common_name = @common_name,
    category_id = @category_id,
    location_id = @location_id,
    status = @status,
    individually_tracked = @individually_tracked,
    approval_level = @approval_level,
    description = @description,
    instructions = @instructions,
    purchase_date = @purchase_date,
    purchase_price = @purchase_price,
    place = @place,
    manager_notes = @manager_notes,
    updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: UpdateArticleStatus :one
UPDATE articles SET status = @status, expected_available_date = @expected_available_date, updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: DeleteArticle :exec
DELETE FROM articles
WHERE id = @id AND group_id = @group_id;

-- name: ListArticlesByUserBookings :many
-- Returns articles with given statuses that are linked to the user's bookings
-- (created by the user, assigned to one of their teams by ID, or shared with
-- them directly/through a team - the same visibility as the bookings list),
-- or where the user reported an issue (is an actor on an article event).
SELECT a.*,
    l.name AS location_name,
    c.name AS category_name
FROM articles a
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
WHERE a.group_id = @group_id
    AND (COALESCE(array_length(@statuses::text[], 1), 0) = 0 OR a.status = ANY(@statuses))
    AND (
        a.id IN (
            SELECT bi.article_id FROM booking_items bi
            JOIN bookings b ON bi.booking_id = b.id
            WHERE b.group_id = @group_id
                AND (
                    b.created_by = @user_id
                    OR b.used_by_team_id = ANY(@team_ids::uuid[])
                    OR EXISTS (
                        SELECT 1 FROM booking_shares bs
                        WHERE bs.booking_id = b.id AND bs.group_id = b.group_id
                            AND (
                                bs.user_id = @user_id::text
                                OR bs.team_id = ANY(@team_ids::uuid[])
                            )
                    )
                )
        )
        OR a.id IN (
            SELECT ae.article_id FROM article_events ae
            WHERE ae.group_id = @group_id AND ae.actor_id = @user_id
        )
    )
ORDER BY c.sort_order, c.name, a.commercial_name, a.common_name;

-- name: ListArticlesWithAvailability :many
-- Returns articles enriched with current booking context for a given date.
-- is_available_on treats every reserving booking status as blocking (draft,
-- submitted, rejected, confirmed, approved, picked_up), matching
-- AvailableArticles and AvailableArticlesExcludingBooking. current_booking_* stays limited to
-- confirmed/approved/picked_up holders for display purposes.
SELECT a.*,
    l.name AS location_name,
    c.name AS category_name,
    cur_booking.id AS current_booking_id,
    COALESCE(cur_booking.status, '') AS current_booking_status,
    cur_booking.end_date AS current_booking_end_date,
    cur_team.name AS current_booking_team_name,
    CASE WHEN (
        (
            a.status IN ('ok', 'reported_usable')
            OR (a.status IN ('incoming', 'under_repair')
                AND a.expected_available_date IS NOT NULL
                AND a.expected_available_date <= @as_of_date)
        )
        AND NOT EXISTS (
            SELECT 1
            FROM booking_items bi
            JOIN bookings b ON bi.booking_id = b.id
            WHERE bi.article_id = a.id
                AND b.group_id = a.group_id
                AND b.status IN ('draft', 'submitted', 'rejected', 'confirmed', 'approved', 'picked_up')
                AND b.start_date <= @as_of_date
                AND b.end_date >= @as_of_date
                AND (bi.return_status IS NULL OR bi.return_status IN ('pending', 'delayed'))
                AND bi.pickup_status IS DISTINCT FROM 'not_picked_up'
        )
    ) THEN TRUE ELSE FALSE END AS is_available_on
FROM articles a
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
LEFT JOIN LATERAL (
    SELECT b.id, b.status, b.end_date, b.used_by_team_id
    FROM booking_items bi
    JOIN bookings b ON bi.booking_id = b.id
    WHERE bi.article_id = a.id
        AND b.group_id = a.group_id
        AND b.status IN ('confirmed', 'approved', 'picked_up')
        AND b.start_date <= @as_of_date
        AND b.end_date >= @as_of_date
        AND (bi.return_status IS NULL OR bi.return_status IN ('pending', 'delayed'))
        AND bi.pickup_status IS DISTINCT FROM 'not_picked_up'
    ORDER BY b.start_date
    LIMIT 1
) cur_booking ON true
LEFT JOIN teams cur_team ON cur_booking.used_by_team_id = cur_team.id
WHERE a.group_id = @group_id
    AND (COALESCE(array_length(@category_ids::uuid[], 1), 0) = 0 OR a.category_id = ANY(@category_ids))
    AND (COALESCE(array_length(@location_ids::uuid[], 1), 0) = 0 OR a.location_id = ANY(@location_ids))
    AND (COALESCE(array_length(@statuses::text[], 1), 0) = 0 OR a.status = ANY(@statuses))
    AND (sqlc.narg('search')::text IS NULL OR a.common_name ILIKE '%' || sqlc.narg('search') || '%' OR a.commercial_name ILIKE '%' || sqlc.narg('search') || '%')
ORDER BY c.sort_order, c.name, a.commercial_name, a.common_name;

-- name: CountArticlesByLocation :many
SELECT l.id, l.name, COUNT(a.id) AS count
FROM locations l
LEFT JOIN articles a ON a.location_id = l.id AND a.group_id = l.group_id
WHERE l.group_id = @group_id
GROUP BY l.id, l.name
ORDER BY l.sort_order;

-- name: CountArticlesByCategory :many
SELECT c.id, c.name, COUNT(a.id) AS count
FROM categories c
LEFT JOIN articles a ON a.category_id = c.id AND a.group_id = c.group_id
WHERE c.group_id = @group_id
GROUP BY c.id, c.name
ORDER BY c.sort_order;

-- name: BulkUpdateArticleStatus :execrows
UPDATE articles SET status = @status, updated_at = now()
WHERE id = ANY(@ids::uuid[]) AND group_id = @group_id;

-- name: BulkUpdateArticleLocation :execrows
UPDATE articles SET location_id = @location_id, updated_at = now()
WHERE id = ANY(@ids::uuid[]) AND group_id = @group_id;

-- name: ListActiveBookingConflicts :many
-- Returns articles from the given list that are held by a reserving booking
-- (draft, submitted, rejected, confirmed, approved, picked_up), one row per
-- article and booking, with booking details for conflict resolution.
SELECT DISTINCT a.id AS article_id, a.common_name AS article_name,
    bi.id AS booking_item_id, b.id AS booking_id, b.status AS booking_status,
    b.start_date AS booking_start_date, b.end_date AS booking_end_date,
    COALESCE(t.name, b.used_by_external, '') AS booking_team
FROM articles a
JOIN booking_items bi ON bi.article_id = a.id
JOIN bookings b ON bi.booking_id = b.id
LEFT JOIN teams t ON b.used_by_team_id = t.id
WHERE a.id = ANY(@ids::uuid[]) AND a.group_id = @group_id
    AND b.status IN ('draft', 'submitted', 'rejected', 'confirmed', 'approved', 'picked_up')
    AND (bi.return_status IS NULL OR bi.return_status IN ('pending', 'delayed'))
    AND bi.pickup_status IS DISTINCT FROM 'not_picked_up';

-- name: FindReplacementArticle :one
-- Finds a replacement article of the same product type (commercial_name, or
-- common_name when empty, as in availability grouping) and location, status
-- in the given allowed list (e.g. ['ok', 'reported_usable'] normally, or just
-- ['ok'] for the delayed-return-swap opportunistic-upgrade case), not in the
-- given exclude list, and not held by any overlapping reserving booking
-- (draft, submitted, rejected, confirmed, approved, picked_up).
--
-- A picked-up unit that hasn't come back is held until it is returned, so its
-- booking counts as ending no earlier than today (or the expected return date).
-- Going by end_date alone would offer an overdue unit as a replacement, and the
-- swap job would then bounce a waiting booking between the missing units.
--
-- FOR UPDATE SKIP LOCKED so concurrent callers (the nightly job and a
-- manager's request-time swap) racing on the same candidate pool never pick
-- the same unit: whichever caller gets here first locks the row until its
-- surrounding transaction commits the swap, and every other concurrent
-- caller skips it and picks the next free candidate instead. Must be run
-- inside a transaction that also performs the swap - the lock is only
-- meaningful for the duration of that transaction.
SELECT a.id
FROM articles a
WHERE a.group_id = @group_id
    AND COALESCE(NULLIF(a.commercial_name, ''), a.common_name) = @scope_key::text
    AND a.location_id = @location_id
    AND a.status = ANY(@statuses::text[])
    AND a.id != ALL(@exclude_ids::uuid[])
    AND a.id NOT IN (
        SELECT bi.article_id FROM booking_items bi
        JOIN bookings b ON bi.booking_id = b.id
        WHERE b.group_id = @group_id
            AND b.status IN ('confirmed', 'approved', 'picked_up', 'submitted', 'rejected', 'draft')
            AND b.start_date <= @end_date
            AND (b.end_date >= @start_date
                OR (b.status = 'picked_up'
                    AND bi.pickup_status IN ('picked_up', 'swapped')
                    AND GREATEST(CURRENT_DATE, bi.expected_return_date) >= @start_date))
            AND (bi.return_status IS NULL OR bi.return_status IN ('pending', 'delayed'))
            AND bi.pickup_status IS DISTINCT FROM 'not_picked_up'
    )
ORDER BY a.created_at
FOR UPDATE OF a SKIP LOCKED
LIMIT 1;

-- name: SwapBookingItemArticleByArticle :execrows
-- Swap all booking_items referencing old_article_id in a specific booking to new_article_id.
UPDATE booking_items SET article_id = @new_article_id
WHERE article_id = @old_article_id AND booking_id = @booking_id AND group_id = @group_id;


-- name: GetArticleGroupInfo :one
-- Returns shared fields from the representative (oldest) article in a group.
SELECT a.*,
    l.name AS location_name,
    c.name AS category_name
FROM articles a
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
WHERE a.group_id = @group_id
    AND a.commercial_name = @commercial_name
    AND a.location_id = @location_id
ORDER BY a.created_at
LIMIT 1;

-- name: CountArticlesInGroup :one
-- Counts non-archived articles in a quantity tracked group.
SELECT COUNT(*) AS count
FROM articles a
WHERE a.group_id = @group_id
    AND a.commercial_name = @commercial_name
    AND a.location_id = @location_id
    AND a.status != 'archived';

-- name: ListArticleIDsInGroup :many
-- Returns non-archived article IDs in a quantity tracked group, ordered by creation date.
SELECT a.id
FROM articles a
WHERE a.group_id = @group_id
    AND a.commercial_name = @commercial_name
    AND a.location_id = @location_id
    AND a.status != 'archived'
ORDER BY a.created_at;

-- name: ListNewestInGroup :many
-- Returns the articles in a group in the order to archive excess units: those
-- no reserving booking holds, then those held only by draft or rejected
-- bookings (which can lose an item), then the rest. Newest first within each.
SELECT a.id
FROM articles a
WHERE a.group_id = @group_id
    AND a.commercial_name = @commercial_name
    AND a.location_id = @location_id
    AND a.status != 'archived'
ORDER BY COALESCE((
    SELECT MAX(CASE WHEN b.status IN ('draft', 'rejected') THEN 1 ELSE 2 END)
    FROM booking_items bi
    JOIN bookings b ON bi.booking_id = b.id
    WHERE bi.article_id = a.id AND b.group_id = @group_id
        AND b.status IN ('confirmed', 'approved', 'picked_up', 'submitted', 'rejected', 'draft')
        AND (bi.return_status IS NULL OR bi.return_status IN ('pending', 'delayed'))
        AND bi.pickup_status IS DISTINCT FROM 'not_picked_up'
), 0), a.created_at DESC;

-- name: UpdateArticleGroupFields :execrows
-- Updates shared fields for all articles in a quantity tracked group.
UPDATE articles SET
    commercial_name = @new_commercial_name,
    common_name = @new_common_name,
    category_id = @category_id,
    location_id = @new_location_id,
    approval_level = @approval_level,
    description = @description,
    instructions = @instructions,
    place = @place,
    manager_notes = @manager_notes,
    individually_tracked = @individually_tracked,
    updated_at = now()
WHERE group_id = @group_id
    AND commercial_name = @old_commercial_name
    AND location_id = @old_location_id;

-- name: PropagateSharedFields :execrows
-- After editing an individually tracked article, sync shared fields to siblings.
UPDATE articles SET
    description = @description,
    instructions = @instructions,
    manager_notes = @manager_notes,
    category_id = @category_id,
    updated_at = now()
WHERE group_id = @group_id
    AND commercial_name = @commercial_name
    AND id != @exclude_id;

-- name: BulkUpdateArticleApproval :execrows
UPDATE articles SET approval_level = @approval_level, updated_at = now()
WHERE id = ANY(@ids::uuid[]) AND group_id = @group_id;


-- name: BulkSetArticleTracking :execrows
-- Sets individually_tracked for all articles in a group (commercial_name + location_id).
-- Used as the first step of tracking conversion; name updates follow per-row.
UPDATE articles SET individually_tracked = @individually_tracked, updated_at = now()
WHERE group_id = @group_id
    AND commercial_name = @commercial_name
    AND location_id = @location_id;

-- name: UpdateArticleTracking :exec
-- Updates common_name for a single article. Used after BulkSetArticleTracking
-- to assign sequential names when converting to individually tracked.
UPDATE articles SET
    common_name = @common_name,
    updated_at = now()
WHERE id = @id AND group_id = @group_id;

-- name: ListArticlesForExport :many
-- Returns every non-archived article in the group with the fields the CSV
-- import contract understands, ordered so the exporter can collapse
-- contiguous quantity-tracked groups (same location + commercial_name +
-- common_name).
SELECT
    a.commercial_name,
    a.common_name,
    a.description,
    a.instructions,
    a.manager_notes,
    a.place,
    a.approval_level,
    a.individually_tracked,
    l.name AS location_name,
    c.name AS category_name
FROM articles a
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
WHERE a.group_id = @group_id
    AND a.status != 'archived'
ORDER BY l.name, a.commercial_name, a.common_name, a.created_at;

-- name: FindArticleImportMatch :one
-- Finds the representative (oldest) non-archived article for the CSV import
-- duplicate key: common_name + location name. Common_name is intentionally not
-- compared case-insensitively; the importer compares trimmed values exactly.
SELECT a.*,
    l.name AS location_name,
    c.name AS category_name
FROM articles a
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
WHERE a.group_id = @group_id
    AND a.common_name = @common_name
    AND l.name = @location_name
    AND a.status != 'archived'
ORDER BY a.created_at
LIMIT 1;

-- name: CountMatchedArticles :one
-- Counts non-archived articles matching the CSV import duplicate key.
SELECT COUNT(*) AS count
FROM articles a
JOIN locations l ON a.location_id = l.id
WHERE a.group_id = @group_id
    AND a.common_name = @common_name
    AND l.name = @location_name
    AND a.status != 'archived';

-- name: UpdateArticleImportFields :one
-- Applies the importable fields from a CSV row to a single article. Never
-- touches status, count (the number of rows in a group), or common_name.
UPDATE articles SET
    commercial_name = @commercial_name,
    description = @description,
    instructions = @instructions,
    manager_notes = @manager_notes,
    place = @place,
    category_id = @category_id,
    approval_level = @approval_level,
    updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: UpdateArticleGroupImportFields :execrows
-- Applies the importable fields from a CSV row to every non-archived article
-- in a quantity-tracked group (same common_name + location).
UPDATE articles SET
    commercial_name = @commercial_name,
    description = @description,
    instructions = @instructions,
    manager_notes = @manager_notes,
    place = @place,
    category_id = @category_id,
    approval_level = @approval_level,
    updated_at = now()
WHERE group_id = @group_id
    AND common_name = @common_name
    AND location_id = @location_id
    AND status != 'archived';

-- name: ListGroupProductTypeKeys :many
-- Distinct product type names (commercial_name, or common_name when empty) of
-- the non-archived articles in a quantity-tracked group (same common_name +
-- location). Read before a CSV import update so package lines can follow a rename.
SELECT DISTINCT COALESCE(NULLIF(commercial_name, ''), common_name)::text AS scope_key
FROM articles
WHERE group_id = @group_id
    AND common_name = @common_name
    AND location_id = @location_id
    AND status != 'archived';

-- name: UpdateArticleGroupImageIds :execrows
-- Sets image_ids for all articles matching commercial_name + location_id in a group.
UPDATE articles SET image_ids = @image_ids, updated_at = now()
WHERE group_id = @group_id
    AND commercial_name = @commercial_name
    AND location_id = @location_id;

-- name: GetArticleGroupImageIds :one
-- Returns the current image_ids for an article group.
SELECT image_ids FROM articles
WHERE group_id = @group_id
    AND commercial_name = @commercial_name
    AND location_id = @location_id
LIMIT 1;

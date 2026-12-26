-- name: GetAllBookingsStartingOn :many
-- Returns confirmed/picked_up bookings across all groups whose start_date equals the given date.
-- Used by the daily reminder scheduler.
SELECT id, group_id, created_by, used_by_team_id, start_date, end_date
FROM bookings
WHERE status IN ('confirmed', 'picked_up')
  AND start_date = @date;

-- name: GetAllOverdueBookings :many
-- Returns picked_up bookings across all groups whose end_date is before the given date.
-- Used by the daily overdue scheduler; deduplication is handled via notification_log.
SELECT id, group_id, created_by, used_by_team_id, start_date, end_date
FROM bookings
WHERE status = 'picked_up'
  AND end_date < @date;

-- name: CreateBooking :one
INSERT INTO bookings (
    group_id, created_by, used_by_team_id, used_by_external,
    used_by_external_contact, status, start_date, end_date, title
) VALUES (
    @group_id, @created_by, @used_by_team_id, @used_by_external,
    @used_by_external_contact, 'draft', @start_date, @end_date, @title
)
RETURNING *;

-- name: GetBooking :one
SELECT b.*, t.name AS team_name, u.name AS creator_name, u.picture AS creator_picture
FROM bookings b
LEFT JOIN teams t ON b.used_by_team_id = t.id
LEFT JOIN users u ON b.created_by = u.id AND u.group_id = b.group_id
WHERE b.id = @id AND b.group_id = @group_id;

-- name: ListBookingsByUser :many
-- Bookings the caller can see: their own, their teams', or ones shared with
-- them (directly or through a shared team). Teams match by ID, never by name.
SELECT b.*, t.name AS team_name, u.name AS creator_name,
    NOT EXISTS (
        SELECT 1 FROM booking_items bi
        WHERE bi.booking_id = b.id AND bi.group_id = b.group_id AND bi.pickup_status IS NULL
    ) AS all_picked_up
FROM bookings b
LEFT JOIN teams t ON b.used_by_team_id = t.id
LEFT JOIN users u ON b.created_by = u.id AND u.group_id = b.group_id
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
ORDER BY b.created_at DESC;

-- name: ListAllBookings :many
SELECT b.*, t.name AS team_name, u.name AS creator_name,
    NOT EXISTS (
        SELECT 1 FROM booking_items bi
        WHERE bi.booking_id = b.id AND bi.group_id = b.group_id AND bi.pickup_status IS NULL
    ) AS all_picked_up
FROM bookings b
LEFT JOIN teams t ON b.used_by_team_id = t.id
LEFT JOIN users u ON b.created_by = u.id AND u.group_id = b.group_id
WHERE b.group_id = @group_id
ORDER BY b.created_at DESC;

-- name: ListBookingsByStatus :many
SELECT b.*, t.name AS team_name, u.name AS creator_name,
    NOT EXISTS (
        SELECT 1 FROM booking_items bi
        WHERE bi.booking_id = b.id AND bi.group_id = b.group_id AND bi.pickup_status IS NULL
    ) AS all_picked_up
FROM bookings b
LEFT JOIN teams t ON b.used_by_team_id = t.id
LEFT JOIN users u ON b.created_by = u.id AND u.group_id = b.group_id
WHERE b.group_id = @group_id AND b.status = @status
ORDER BY b.start_date;

-- name: UpdateBookingStatus :one
UPDATE bookings SET status = @status, updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: UpdateBooking :one
UPDATE bookings SET
    start_date = @start_date,
    end_date = @end_date,
    used_by_team_id = @used_by_team_id,
    used_by_external = @used_by_external,
    used_by_external_contact = @used_by_external_contact,
    title = @title,
    updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: GetTeamByID :one
SELECT * FROM teams
WHERE id = @id AND group_id = @group_id;

-- name: AvailableArticlesExcludingBooking :many
-- Availability for a booking's date range, excluding conflicts from other
-- overlapping bookings. Reservations count every reserving status (draft,
-- submitted, rejected, confirmed, approved, picked_up). When exclude_own_items
-- is true, articles already assigned to the given booking are also excluded
-- from the result - used when offering NEW items to add or swap into the
-- booking. When false, the booking's own current items are left in the result -
-- used to revalidate that a booking's existing items remain assignable after
-- its dates change (they must not appear as conflicting with themselves).
SELECT a.id, a.commercial_name, a.common_name, a.location_id,
    l.name AS location_name, a.place, a.status,
    a.individually_tracked, a.approval_level,
    a.expected_available_date
FROM articles a
JOIN locations l ON a.location_id = l.id
WHERE a.group_id = @group_id
    AND (
        a.status IN ('ok', 'reported_usable')
        OR (a.status = 'incoming' AND a.expected_available_date IS NOT NULL AND a.expected_available_date <= @start_date)
        OR (a.status = 'under_repair' AND a.expected_available_date IS NOT NULL AND a.expected_available_date <= @start_date)
    )
    AND a.id NOT IN (
        SELECT bi.article_id FROM booking_items bi
        JOIN bookings b ON bi.booking_id = b.id
        WHERE b.group_id = @group_id
            AND b.id != @exclude_booking_id
            AND b.status IN ('draft', 'confirmed', 'picked_up', 'submitted', 'rejected', 'approved')
            AND b.start_date <= @end_date
            AND b.end_date >= @start_date
            AND (bi.return_status IS NULL OR bi.return_status IN ('pending', 'delayed'))
            AND bi.pickup_status IS DISTINCT FROM 'not_picked_up'
    )
    AND (
        NOT @exclude_own_items::boolean
        OR a.id NOT IN (
            SELECT bi.article_id FROM booking_items bi
            WHERE bi.booking_id = @exclude_booking_id
        )
    )
ORDER BY CASE a.status WHEN 'ok' THEN 0 WHEN 'incoming' THEN 1 WHEN 'under_repair' THEN 2 WHEN 'reported_usable' THEN 3 ELSE 4 END, a.commercial_name, a.common_name;

-- name: LockGroupForAssignment :exec
-- Serialises article assignment within a group until the transaction ends, so
-- concurrent requests and jobs cannot give the same article to two bookings.
SELECT pg_advisory_xact_lock(hashtextextended('assign-articles:' || @group_id::text, 0));

-- name: AddBookingItem :one
INSERT INTO booking_items (group_id, booking_id, article_id)
VALUES (@group_id, @booking_id, @article_id)
RETURNING *;

-- name: RemoveBookingItem :exec
DELETE FROM booking_items
WHERE id = @id AND group_id = @group_id AND booking_id = @booking_id;

-- name: ListBookingItems :many
SELECT bi.*,
    a.commercial_name,
    a.common_name,
    a.place,
    a.description AS article_description,
    a.instructions AS article_instructions,
    a.status AS article_status,
    a.expected_available_date AS article_expected_available_date,
    a.approval_level,
    a.individually_tracked,
    a.image_ids,
    a.location_id,
    l.name AS location_name,
    c.name AS category_name
FROM booking_items bi
JOIN articles a ON bi.article_id = a.id
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
WHERE bi.booking_id = @booking_id AND bi.group_id = @group_id
ORDER BY c.name, a.commercial_name, a.common_name;

-- name: AvailableArticles :many
-- Returns articles that are bookable and not reserved by overlapping bookings.
-- Reservations include every reserving status (draft, submitted, rejected,
-- confirmed, approved, picked_up).
SELECT a.id, a.commercial_name, a.common_name, a.category_id, a.location_id,
    l.name AS location_name, c.name AS category_name, a.place, a.status,
    a.individually_tracked, a.approval_level,
    a.expected_available_date,
    a.image_ids, a.description, a.instructions
FROM articles a
JOIN locations l ON a.location_id = l.id
JOIN categories c ON a.category_id = c.id
WHERE a.group_id = @group_id
    AND (
        a.status IN ('ok', 'reported_usable')
        OR (a.status = 'incoming' AND a.expected_available_date IS NOT NULL AND a.expected_available_date <= @start_date)
        OR (a.status = 'under_repair' AND a.expected_available_date IS NOT NULL AND a.expected_available_date <= @start_date)
    )
    AND a.id NOT IN (
        SELECT bi.article_id FROM booking_items bi
        JOIN bookings b ON bi.booking_id = b.id
        WHERE b.group_id = @group_id
            AND b.status IN ('draft', 'confirmed', 'picked_up', 'submitted', 'rejected', 'approved')
            AND b.start_date <= @end_date
            AND b.end_date >= @start_date
            AND (bi.return_status IS NULL OR bi.return_status IN ('pending', 'delayed'))
            AND bi.pickup_status IS DISTINCT FROM 'not_picked_up'
    )
ORDER BY CASE a.status WHEN 'ok' THEN 0 WHEN 'incoming' THEN 1 WHEN 'under_repair' THEN 2 WHEN 'reported_usable' THEN 3 ELSE 4 END, a.commercial_name, a.common_name;

-- name: BookingMaxApprovalLevel :one
-- Returns the highest approval level across all articles in the booking.
SELECT COALESCE(
    (SELECT CASE
        WHEN EXISTS (SELECT 1 FROM booking_items bi JOIN articles a ON bi.article_id = a.id WHERE bi.booking_id = @booking_id AND bi.group_id = @group_id AND a.approval_level = 'high') THEN 'high'
        WHEN EXISTS (SELECT 1 FROM booking_items bi JOIN articles a ON bi.article_id = a.id WHERE bi.booking_id = @booking_id AND bi.group_id = @group_id AND a.approval_level = 'low') THEN 'low'
        ELSE 'none'
    END),
    'none'
) AS max_approval_level;

-- name: ApproveBooking :one
UPDATE bookings SET status = 'confirmed', updated_at = now()
WHERE id = @id AND group_id = @group_id AND status = 'submitted'
RETURNING *;

-- name: RejectBooking :one
-- Stays 'rejected' (draft-like editable state) until the user starts editing
-- it (Update/AddItems/RemoveItem transition it to 'draft' at that point).
UPDATE bookings SET status = 'rejected', updated_at = now()
WHERE id = @id AND group_id = @group_id AND status = 'submitted'
RETURNING *;

-- name: CreateBookingEvent :one
-- clock_timestamp, not now(): events written in one transaction must keep their
-- order, and a transaction may have waited for the assignment lock.
INSERT INTO booking_events (group_id, booking_id, actor_id, event_type, message, metadata, created_at)
VALUES (@group_id, @booking_id, @actor_id, @event_type, @message, @metadata, clock_timestamp())
RETURNING *;

-- name: ListBookingEvents :many
SELECT be.*, u.name AS actor_name, u.picture AS actor_picture
FROM booking_events be
JOIN users u ON be.actor_id = u.id AND u.group_id = be.group_id
WHERE be.booking_id = @booking_id AND be.group_id = @group_id
    -- Reopening a rejected booking is recorded for its archive deadline only.
    AND NOT (be.event_type = 'reopened' AND be.metadata @> '{"from": "rejected"}')
ORDER BY be.created_at ASC;

-- name: GetLatestBookingEvent :one
-- The latest entry shown in the thread (see ListBookingEvents).
SELECT * FROM booking_events
WHERE booking_id = @booking_id AND group_id = @group_id
    AND NOT (event_type = 'reopened' AND metadata @> '{"from": "rejected"}')
ORDER BY created_at DESC
LIMIT 1;

-- name: HasSubmittedEvent :one
-- Whether this booking has ever been submitted - drives whether item-change
-- events use pre-submission wording ("Påbörjade bokning") or add/remove delta
-- wording once it's been through the approval flow at least once.
SELECT EXISTS (
    SELECT 1 FROM booking_events
    WHERE booking_id = @booking_id AND group_id = @group_id AND event_type = 'submitted'
);

-- name: GetLatestSubmittedBookingEvent :one
-- The previous submission's item snapshot, used to build the add/remove diff
-- notification when a booking is edited and submitted again.
SELECT * FROM booking_events
WHERE booking_id = @booking_id AND group_id = @group_id AND event_type = 'submitted'
ORDER BY created_at DESC
LIMIT 1;

-- name: IsManagerApproved :one
-- Whether a manager's approval is the latest thing that happened to the
-- booking's contents: not resubmitted, rejected or added to since.
SELECT COALESCE((
    SELECT event_type = 'approved' FROM booking_events
    WHERE booking_id = @booking_id AND group_id = @group_id
        AND event_type IN ('submitted', 'approved', 'rejected', 'items_changed', 'merged')
    ORDER BY created_at DESC
    LIMIT 1
), false)::boolean AS approved;

-- name: UpdateBookingEventMessage :one
-- Bumps created_at so the merged entry still sorts as the most recent activity.
UPDATE booking_events SET message = @message, metadata = @metadata, created_at = clock_timestamp()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: DeleteBookingEvent :execrows
-- Removes a merged event whose changes cancelled out (share added then removed
-- within the merge window), so the thread never shows an empty entry.
DELETE FROM booking_events
WHERE id = @id AND group_id = @group_id;

-- name: DeleteBooking :exec
DELETE FROM bookings
WHERE id = @id AND group_id = @group_id AND status = 'draft';

-- name: ListBookingTeams :many
SELECT id, group_id, name, type, access_level FROM teams
WHERE group_id = @group_id
ORDER BY type, name;

-- name: UpdateBookingItemPickupStatus :one
-- Clearing the pickup also clears any return registered for the item, which
-- would otherwise stop it from reserving the article.
UPDATE booking_items SET pickup_status = sqlc.narg('pickup_status'),
    return_status = CASE WHEN sqlc.narg('pickup_status')::text IS NULL THEN NULL ELSE return_status END,
    expected_return_date = CASE WHEN sqlc.narg('pickup_status')::text IS NULL THEN NULL ELSE expected_return_date END
WHERE id = @id AND group_id = @group_id AND booking_id = @booking_id
RETURNING *;

-- name: FinishBookingPickup :execrows
-- Marks every still-unpicked item as not_picked_up when the leader finishes a
-- partial pickup. Such items no longer reserve stock and are excluded from the
-- return checklist, while picked-up items keep their normal return flow.
UPDATE booking_items
SET pickup_status = 'not_picked_up', return_status = NULL, expected_return_date = NULL
WHERE booking_id = @booking_id AND group_id = @group_id AND pickup_status IS NULL;

-- name: RestoreReleasedBookingItem :exec
UPDATE booking_items SET pickup_status = NULL
WHERE id = @id AND group_id = @group_id AND booking_id = @booking_id
    AND pickup_status = 'not_picked_up';

-- name: GetLatestPickupStartedEvent :one
SELECT * FROM booking_events
WHERE booking_id = @booking_id AND group_id = @group_id AND event_type = 'pickup_started'
ORDER BY created_at DESC
LIMIT 1;

-- name: CollectAllBookingItems :many
-- Marks every item without a pickup status as picked up. Unless
-- include_unavailable is set, articles that cannot be picked up are left out.
UPDATE booking_items bi SET pickup_status = 'picked_up'
FROM articles a
WHERE a.id = bi.article_id AND a.group_id = bi.group_id
    AND bi.booking_id = @booking_id AND bi.group_id = @group_id AND bi.pickup_status IS NULL
    AND (@include_unavailable::boolean OR a.status NOT IN ('reported_unusable', 'reported_missing'))
RETURNING bi.article_id;

-- name: ReturnAllBookingItems :exec
-- Closes a booking whose pickup and return were never recorded. Items released
-- by a finished pickup were never collected and stay as they are.
UPDATE booking_items
SET pickup_status = COALESCE(pickup_status, 'picked_up'), return_status = 'returned_ok', expected_return_date = NULL
WHERE booking_id = @booking_id AND group_id = @group_id
    AND pickup_status IS DISTINCT FROM 'not_picked_up';

-- name: SwapBookingItemArticle :one
UPDATE booking_items SET article_id = @new_article_id, pickup_status = 'swapped'
WHERE id = @id AND group_id = @group_id AND booking_id = @booking_id
RETURNING *;

-- name: AllItemsPickedUp :one
-- Returns true if every item in the booking has a non-null pickup_status.
SELECT NOT EXISTS (
    SELECT 1 FROM booking_items
    WHERE booking_id = @booking_id AND group_id = @group_id
        AND pickup_status IS NULL
) AS all_picked_up;

-- name: UpdateBookingItemReturnStatus :one
UPDATE booking_items SET return_status = @return_status, expected_return_date = @expected_return_date
WHERE id = @id AND group_id = @group_id AND booking_id = @booking_id
RETURNING *;

-- name: FindWaitingBookingItemsForArticle :many
-- Reserving bookings not yet picked up (docs/implementation/delayed-return-swap.md decision 2) holding
-- the exact given article, whose own start_date has arrived by check_date - i.e.
-- bookings actively blocked by this article right now. Also doubles as the
-- "next expected user" preview query, called with check_date = the date typed
-- into the expected-return-date field before saving.
SELECT bi.id AS booking_item_id, bi.booking_id, b.start_date, b.end_date,
    b.created_by, u.name AS creator_name, u.picture AS creator_picture
FROM booking_items bi
JOIN bookings b ON bi.booking_id = b.id
LEFT JOIN users u ON b.created_by = u.id AND u.group_id = b.group_id
WHERE bi.article_id = @article_id
    AND b.group_id = @group_id
    AND b.status IN ('draft', 'submitted', 'rejected', 'approved', 'confirmed')
    AND b.start_date <= @check_date
    AND bi.pickup_status IS DISTINCT FROM 'not_picked_up'
ORDER BY b.start_date ASC;

-- name: FindDelayedOrOverdueItems :many
-- Cross-group enumeration for the nightly swap-resolution job (mirrors
-- GetAllOverdueBookings's cross-group shape): booking_items still picked_up
-- where either someone already explicitly marked them delayed during return,
-- or the booking's end_date has passed @grace_cutoff (today minus the grace
-- period) with no return status recorded at all - an explicit "delayed" mark
-- is already a known problem and skips the grace period, but a booking that's
-- merely a day late with nobody flagging it yet shouldn't trigger a swap
-- before it's had a chance to come back on its own.
SELECT bi.id AS booking_item_id, bi.group_id, bi.article_id, bi.booking_id
FROM booking_items bi
JOIN bookings b ON bi.booking_id = b.id
WHERE b.status = 'picked_up'
    AND bi.pickup_status IN ('picked_up', 'swapped')
    AND (
        bi.return_status = 'delayed'
        OR (bi.return_status IS NULL AND b.end_date < @grace_cutoff)
    );

-- name: GetBlockedItemsForBooking :many
-- Powers the booking-detail warning section (docs/implementation/delayed-return-swap.md): this
-- booking's own items whose start_date has arrived, where another booking still
-- holds the exact same article_id, picked_up and unresolved (delayed or simply
-- never returned) - i.e. this booking is actively blocked right now, mirroring
-- FindWaitingBookingItemsForArticle's "waiting" definition but starting from the
-- waiting booking instead of the article.
SELECT bi.id AS booking_item_id, a.commercial_name, a.common_name,
    holder_b.id AS holder_booking_id, holder_b.created_by AS holder_user_id,
    holder_u.name AS holder_name, holder_u.picture AS holder_picture,
    holder_bi.expected_return_date
FROM booking_items bi
JOIN bookings b ON bi.booking_id = b.id
JOIN articles a ON bi.article_id = a.id
JOIN booking_items holder_bi ON holder_bi.article_id = bi.article_id AND holder_bi.id != bi.id
JOIN bookings holder_b ON holder_bi.booking_id = holder_b.id
LEFT JOIN users holder_u ON holder_b.created_by = holder_u.id AND holder_u.group_id = holder_b.group_id
WHERE b.id = @booking_id
    AND b.group_id = @group_id
    AND b.start_date <= CURRENT_DATE
    AND holder_b.status = 'picked_up'
    AND holder_bi.pickup_status IN ('picked_up', 'swapped')
    AND (holder_bi.return_status IS NULL OR holder_bi.return_status = 'delayed')
ORDER BY bi.id;

-- name: AllItemsReturned :one
-- Returns true if every picked-up item has a final return status.
-- Delayed items are NOT final - they must be resolved before completing.
-- Items that were never picked up (including those marked not_picked_up when
-- the pickup was finished) are excluded.
SELECT NOT EXISTS (
    SELECT 1 FROM booking_items
    WHERE booking_id = @booking_id AND group_id = @group_id
        AND pickup_status IN ('picked_up', 'swapped')
        AND (return_status IS NULL OR return_status = 'delayed')
) AS all_returned;

-- name: CleanupStaleDrafts :exec
-- Delete draft bookings older than the given threshold.
DELETE FROM bookings
WHERE group_id = @group_id AND status = 'draft'
    AND created_at < @older_than;

-- name: GetBookingsNearingArchive :many
-- Bookings whose auto-archive deadline (docs/implementation/pre-release.md "Booking auto-archive setting")
-- falls between 23 and 24 hours from now (all groups). Called hourly (not the once-daily
-- scheduler) so the one-time advance warning lands close to a true 24h-before mark rather
-- than drifting by up to a full day between checks. A draft's countdown starts at
-- creation, with or without items, and starts over when the booking is reopened or
-- another booking is merged into it. countdown_start tells warnings for this
-- deadline from those sent for an earlier one.
SELECT b.*, c.countdown_start,
    (c.countdown_start + (CASE WHEN b.status = 'draft' THEN gs.draft_archive_days ELSE gs.rejected_archive_days END || ' days')::interval)::timestamptz AS archive_deadline
FROM bookings b
JOIN group_settings gs ON gs.group_id = b.group_id
CROSS JOIN LATERAL (
    SELECT (CASE WHEN b.status = 'draft' THEN GREATEST(b.created_at, (SELECT max(e.created_at) FROM booking_events e
            WHERE e.booking_id = b.id AND e.group_id = b.group_id
                AND (e.event_type = 'reopened' OR (e.event_type = 'merged' AND e.metadata->>'from' IS NOT NULL))))
         ELSE b.updated_at END)::timestamptz AS countdown_start
) c
WHERE ((b.status = 'draft' AND gs.draft_archive_days > 0) OR (b.status = 'rejected' AND gs.rejected_archive_days > 0))
    AND c.countdown_start + (CASE WHEN b.status = 'draft' THEN gs.draft_archive_days ELSE gs.rejected_archive_days END || ' days')::interval
        BETWEEN now() + interval '23 hours' AND now() + interval '24 hours';

-- name: GetBookingsPastArchiveDeadline :many
-- Bookings whose auto-archive deadline has passed (all groups) - cancelled and released
-- by the hourly archive job. booking_id narrows it to one booking, to check again
-- under the assignment lock. The deadline is the one of GetBookingsNearingArchive.
SELECT b.*
FROM bookings b
JOIN group_settings gs ON gs.group_id = b.group_id
WHERE (sqlc.narg('booking_id')::uuid IS NULL OR b.id = sqlc.narg('booking_id')::uuid)
    AND (
    (b.status = 'draft' AND gs.draft_archive_days > 0
        AND GREATEST(b.created_at, (SELECT max(e.created_at) FROM booking_events e
            WHERE e.booking_id = b.id AND e.group_id = b.group_id
                AND (e.event_type = 'reopened' OR (e.event_type = 'merged' AND e.metadata->>'from' IS NOT NULL))))
            + (gs.draft_archive_days || ' days')::interval <= now())
    OR
    (b.status = 'rejected' AND gs.rejected_archive_days > 0
        AND b.updated_at + (gs.rejected_archive_days || ' days')::interval <= now())
    );

-- name: GetDraftRestartTime :one
-- When the booking's draft archive countdown last started over: it was reopened,
-- or another booking was merged into it.
SELECT created_at FROM booking_events
WHERE booking_id = @booking_id AND group_id = @group_id
    AND (event_type = 'reopened' OR (event_type = 'merged' AND metadata->>'from' IS NOT NULL))
ORDER BY created_at DESC
LIMIT 1;

-- name: ListMergeCandidateIDs :many
-- Open bookings sharing the creator, team or external borrower with the one
-- being merged into. A missing team or borrower matches nothing. The handler
-- applies the remaining merge rules.
SELECT id FROM bookings
WHERE group_id = @group_id AND id != @booking_id
    AND (
        created_by = @created_by
        OR used_by_team_id = sqlc.narg('used_by_team_id')::uuid
        OR (@used_by_external::text <> '' AND used_by_external = @used_by_external::text)
    )
    AND status IN ('draft', 'submitted', 'rejected', 'approved', 'confirmed', 'picked_up')
ORDER BY start_date, created_at;

-- name: LockBookingsForMerge :exec
-- A merge also locks the two bookings and their items until it commits, so
-- that no writer outside the assignment lock can change them.
SELECT id FROM bookings
WHERE group_id = @group_id AND id = ANY(@booking_ids::uuid[])
FOR UPDATE;

-- name: LockBookingItemsForMerge :exec
SELECT id FROM booking_items
WHERE group_id = @group_id AND booking_id = ANY(@booking_ids::uuid[])
FOR UPDATE;

-- name: ReservedArticleIDs :many
-- Articles held by another booking during the date range, whatever their
-- condition. Used for items that are already picked up.
SELECT bi.article_id FROM booking_items bi
JOIN bookings b ON bi.booking_id = b.id
WHERE b.group_id = @group_id
    AND b.id != @exclude_booking_id
    AND b.status IN ('draft', 'confirmed', 'picked_up', 'submitted', 'rejected', 'approved')
    AND b.start_date <= @end_date
    AND b.end_date >= @start_date
    AND (bi.return_status IS NULL OR bi.return_status IN ('pending', 'delayed'))
    AND bi.pickup_status IS DISTINCT FROM 'not_picked_up';

-- name: MoveBookingItems :execrows
-- Moves every item that still holds its article. Items released as
-- not_picked_up stay with the source booking.
UPDATE booking_items SET booking_id = @target_id
WHERE booking_id = @source_id AND group_id = @group_id
    AND pickup_status IS DISTINCT FROM 'not_picked_up';

-- name: CreateBookingShare :one
INSERT INTO booking_shares (
    group_id, booking_id, user_id, team_id, permission, created_by
) VALUES (
    @group_id, @booking_id, @user_id, @team_id, @permission, @created_by
)
RETURNING *;

-- name: DeleteBookingShare :execrows
DELETE FROM booking_shares
WHERE id = @id AND booking_id = @booking_id AND group_id = @group_id;

-- name: ListBookingShares :many
-- A share is either a user or a team. Name/picture/email resolve from the user
-- profile, team fields from the team - both joins are group-scoped so a share
-- can never surface another tenant's user or team.
SELECT bs.id, bs.group_id, bs.booking_id, bs.user_id, bs.team_id, bs.permission,
    bs.created_by, bs.created_at,
    u.name AS user_name, u.picture AS user_picture,
    u.email AS user_email, u.notification_email AS user_notification_email,
    t.name AS team_name, t.type AS team_type,
    t.notification_email AS team_notification_email
FROM booking_shares bs
LEFT JOIN users u ON bs.user_id = u.id AND u.group_id = bs.group_id
LEFT JOIN teams t ON bs.team_id = t.id AND t.group_id = bs.group_id
WHERE bs.booking_id = @booking_id AND bs.group_id = @group_id
ORDER BY CASE bs.permission WHEN 'edit' THEN 0 ELSE 1 END, COALESCE(u.name, t.name);

-- name: GetBookingSharePermission :one
-- The caller's effective permission on a booking: edit wins over view when the
-- caller matches both a direct user share and a team share. Returns no rows
-- when the booking is not shared with the caller at all.
SELECT CASE WHEN bool_or(bs.permission = 'edit') THEN 'edit' ELSE 'view' END::text AS permission
FROM booking_shares bs
WHERE bs.booking_id = @booking_id
    AND bs.group_id = @group_id
    AND (
        bs.user_id = @user_id::text
        OR bs.team_id IN (
            SELECT t.id FROM teams t
            WHERE t.group_id = @group_id AND t.name = ANY(@team_names::text[])
        )
    )
HAVING count(*) > 0;

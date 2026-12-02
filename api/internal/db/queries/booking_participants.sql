-- name: CreateBookingParticipant :one
INSERT INTO booking_participants (
    group_id, booking_id, user_id, team_id, role, created_by
) VALUES (
    @group_id, @booking_id, @user_id, @team_id, @role, @created_by
)
RETURNING *;

-- name: DeleteBookingParticipant :execrows
DELETE FROM booking_participants
WHERE id = @id AND booking_id = @booking_id AND group_id = @group_id;

-- name: ListBookingParticipants :many
-- A participant is either a user or a team. Name/picture/email resolve from the
-- user profile, team fields from the team - both joins are group-scoped so a
-- participant can never surface another tenant's user or team.
SELECT bp.id, bp.group_id, bp.booking_id, bp.user_id, bp.team_id, bp.role,
    bp.created_by, bp.created_at,
    u.name AS user_name, u.picture AS user_picture,
    u.email AS user_email, u.notification_email AS user_notification_email,
    t.name AS team_name, t.type AS team_type,
    t.notification_email AS team_notification_email
FROM booking_participants bp
LEFT JOIN users u ON bp.user_id = u.id AND u.group_id = bp.group_id
LEFT JOIN teams t ON bp.team_id = t.id AND t.group_id = bp.group_id
WHERE bp.booking_id = @booking_id AND bp.group_id = @group_id
ORDER BY CASE bp.role WHEN 'editor' THEN 0 ELSE 1 END, COALESCE(u.name, t.name);

-- name: GetBookingParticipantRole :one
-- The caller's effective role on a booking: editor wins over viewer when the
-- caller matches both a direct user row and a team row. Returns no rows when
-- the caller is not a participant at all.
SELECT CASE WHEN bool_or(bp.role = 'editor') THEN 'editor' ELSE 'viewer' END::text AS role
FROM booking_participants bp
WHERE bp.booking_id = @booking_id
    AND bp.group_id = @group_id
    AND (
        bp.user_id = @user_id::text
        OR bp.team_id IN (
            SELECT t.id FROM teams t
            WHERE t.group_id = @group_id AND t.name = ANY(@team_names::text[])
        )
    )
HAVING count(*) > 0;

-- name: CreateTeam :one
INSERT INTO teams (group_id, name, type, access_level, members_can_book)
VALUES (@group_id, @name, @type, @access_level, @members_can_book)
RETURNING *;

-- name: ListTeams :many
-- Every member can read this, so it leaves out the team's settings.
SELECT t.id, t.group_id, t.name, t.type, t.access_level, t.members_can_book, t.created_at,
    COALESCE(
        (SELECT jsonb_agg(jsonb_build_object('claim_scope', tcm.claim_scope, 'claim_id', tcm.claim_id))
         FROM team_claim_mappings tcm WHERE tcm.team_id = t.id),
        '[]'::jsonb
    ) AS claim_mappings
FROM teams t
WHERE t.group_id = @group_id
ORDER BY t.name;

-- name: GetTeam :one
SELECT * FROM teams
WHERE id = @id AND group_id = @group_id;

-- name: GetTeamByName :one
SELECT * FROM teams
WHERE group_id = @group_id AND name = @name
LIMIT 1;

-- name: UpdateTeam :one
UPDATE teams SET
    name = @name,
    type = @type,
    access_level = @access_level,
    members_can_book = @members_can_book
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: UpdateTeamNotificationSettings :one
UPDATE teams SET
    notification_email = @notification_email,
    notification_prefs = @notification_prefs,
    gruppkanal_channels = @gruppkanal_channels
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: SetTeamNotificationEmail :exec
-- Targeted update used by `init-group --contact-email` to seed the manager
-- team's shared mailbox without touching its notification prefs or channels.
UPDATE teams SET notification_email = @notification_email
WHERE id = @id AND group_id = @group_id;

-- name: ListManagerTeamsWithMembers :many
-- Member-facing "contact your equipment managers" list: every manager-level
-- team, even one without a shared address or members, joined to its members -
-- one row per (team, member) pair. Teams with no members still produce a row
-- with all member columns null. A member belongs to every team whose
-- role_team_ids contains it, so the same member can appear under several teams. `user_email`
-- prefers the personal notification address and falls back to the login email.
SELECT t.id AS team_id, t.name AS team_name, t.type AS team_type,
    t.notification_email AS team_notification_email,
    u.id AS user_id, u.name AS user_name, u.picture AS user_picture,
    COALESCE(NULLIF(u.notification_email, ''), u.email, '') AS user_email
FROM teams t
LEFT JOIN users u ON u.group_id = t.group_id AND t.id = ANY(u.role_team_ids)
WHERE t.group_id = @group_id
    AND t.access_level = 'manager'
ORDER BY t.name, u.name;

-- name: SetTeamGruppkanalChannels :exec
UPDATE teams SET gruppkanal_channels = @gruppkanal_channels
WHERE id = @id AND group_id = @group_id;

-- name: GetTeamNotificationSettings :one
SELECT notification_email, notification_prefs, gchat_space_id, gruppkanal_channels
FROM teams
WHERE id = @id AND group_id = @group_id;

-- name: SetTeamMembersCanBook :one
UPDATE teams SET members_can_book = @members_can_book
WHERE id = @id AND group_id = @group_id AND type = 'troop'
RETURNING *;

-- name: UpdateTeamName :one
UPDATE teams SET name = @name
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: IsTeamMember :one
-- Whether the user holds a role in the team; a scout without one does not count.
SELECT EXISTS(
    SELECT 1 FROM users
    WHERE id = @user_id AND group_id = @group_id AND @team_id::uuid = ANY(role_team_ids)
) AS is_member;

-- name: DeleteTeam :exec
DELETE FROM teams
WHERE id = @id AND group_id = @group_id;

-- name: CountActiveBookingsForTeam :one
SELECT count(*) FROM bookings
WHERE used_by_team_id = @team_id AND group_id = @group_id
AND status NOT IN ('returned', 'cancelled');

-- name: CountManagerTeams :one
SELECT count(*) FROM teams
WHERE group_id = @group_id AND access_level = 'manager';

-- name: ListManagerTeams :many
SELECT id FROM teams
WHERE group_id = @group_id AND access_level = 'manager'
ORDER BY name;

-- name: ListTeamsByNames :many
SELECT * FROM teams
WHERE group_id = @group_id AND name = ANY(@names::text[]);

-- name: SetTeamGchatSpace :exec
UPDATE teams SET gchat_space_id = @gchat_space_id
WHERE id = @id AND group_id = @group_id;

-- name: ClearTeamGchatSpace :exec
UPDATE teams SET gchat_space_id = NULL
WHERE id = @id AND group_id = @group_id;

-- name: ListTeamsWithGchatInfo :many
SELECT id, name, gchat_space_id FROM teams
WHERE group_id = @group_id
ORDER BY name;

-- name: ResetAllTeamGruppkanalChannels :one
WITH updated AS (
  UPDATE teams SET gruppkanal_channels = NULL
  WHERE group_id = @group_id
  RETURNING id
)
SELECT count(*) AS reset_count FROM updated;

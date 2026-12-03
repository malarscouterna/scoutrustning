-- +goose Up

-- Users carry their team memberships as a uuid[] that is queried with
-- `team_id = ANY(team_ids)` - by the member-facing contact list and by
-- notification recipient resolution. A GIN index makes those array membership
-- checks scale with the number of members in a team rather than the group.
CREATE INDEX IF NOT EXISTS idx_users_team_ids ON users USING GIN (team_ids);

-- +goose Down
DROP INDEX IF EXISTS idx_users_team_ids;

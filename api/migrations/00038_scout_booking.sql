-- +goose Up

-- Lets a troop's members without a role (scouts) book for it.
ALTER TABLE teams ADD COLUMN members_can_book boolean NOT NULL DEFAULT false;

-- The subset of team_ids where the user holds a role.
ALTER TABLE users ADD COLUMN role_team_ids uuid[] NOT NULL DEFAULT '{}';
UPDATE users SET role_team_ids = team_ids;
CREATE INDEX IF NOT EXISTS idx_users_role_team_ids ON users USING GIN (role_team_ids);

-- +goose Down
DROP INDEX IF EXISTS idx_users_role_team_ids;
ALTER TABLE users DROP COLUMN IF EXISTS role_team_ids;
ALTER TABLE teams DROP COLUMN IF EXISTS members_can_book;

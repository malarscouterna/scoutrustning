-- +goose Up

-- When a team's shared address or chat space last changed, so that a delivery
-- failure for the previous one is not shown for the new one.
ALTER TABLE teams ADD COLUMN notification_email_changed_at timestamptz;
ALTER TABLE teams ADD COLUMN gchat_space_changed_at timestamptz;

-- Latest send per team channel, logged under a sentinel user_id.
CREATE INDEX idx_notification_log_latest ON notification_log (group_id, user_id, channel, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_notification_log_latest;
ALTER TABLE teams DROP COLUMN IF EXISTS gchat_space_changed_at;
ALTER TABLE teams DROP COLUMN IF EXISTS notification_email_changed_at;

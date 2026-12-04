-- +goose Up

-- Optional display name for the group's notification sender. Empty means
-- "use the deployment default" (SMTP_DEFAULT_FROM_NAME, i.e. Scoutrustning
-- Notis). Kept separate from notification_email_from so a display name cannot
-- break address validation.
ALTER TABLE group_settings
    ADD COLUMN notification_from_name text NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE group_settings
    DROP COLUMN IF EXISTS notification_from_name;

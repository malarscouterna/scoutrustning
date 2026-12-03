-- +goose Up

-- Optional per-group custom domain used as the base for links in
-- notifications. The URL is stored immediately when a platform admin sets it
-- but stays pending until the periodic verifier confirms that it serves this
-- instance. Until then, notification links keep using APP_BASE_URL.
ALTER TABLE group_settings
    ADD COLUMN base_url text NOT NULL DEFAULT '',
    ADD COLUMN base_url_verified_at timestamptz,
    ADD COLUMN base_url_checked_at timestamptz,
    ADD COLUMN base_url_last_error text NOT NULL DEFAULT '',
    ADD COLUMN base_url_failures integer NOT NULL DEFAULT 0,
    ADD COLUMN base_url_updated_by text NOT NULL DEFAULT '',
    ADD COLUMN base_url_updated_at timestamptz;

-- +goose Down

ALTER TABLE group_settings
    DROP COLUMN IF EXISTS base_url_updated_at,
    DROP COLUMN IF EXISTS base_url_updated_by,
    DROP COLUMN IF EXISTS base_url_failures,
    DROP COLUMN IF EXISTS base_url_last_error,
    DROP COLUMN IF EXISTS base_url_checked_at,
    DROP COLUMN IF EXISTS base_url_verified_at,
    DROP COLUMN IF EXISTS base_url;

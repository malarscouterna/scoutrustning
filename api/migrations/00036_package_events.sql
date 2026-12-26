-- +goose Up

-- Append-only edit trail of a package (kit). It goes away with its package.
CREATE TABLE package_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id text NOT NULL REFERENCES groups(id),
    package_id uuid NOT NULL REFERENCES packages(id) ON DELETE CASCADE,
    user_id text NOT NULL,
    event_type text NOT NULL,
    detail jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT package_events_type_check CHECK (event_type IN (
        'created', 'renamed', 'item_added', 'item_removed', 'item_quantity_changed',
        'visibility_changed', 'archived', 'unarchived'
    )),
    CONSTRAINT package_events_user_fkey FOREIGN KEY (user_id, group_id) REFERENCES users(id, group_id)
);
CREATE INDEX idx_package_events_package ON package_events(package_id, created_at);
CREATE INDEX idx_package_events_group ON package_events(group_id);

-- +goose Down

DROP TABLE package_events;

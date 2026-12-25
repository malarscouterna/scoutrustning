-- +goose Up

-- Equipment packages: preconfigured sets of equipment a leader can add to a
-- booking. The original packages/package_items tables (00001) were never used
-- by any code, so they are reshaped without a data migration.

-- Packages are group-wide only; personal packages are not supported.
ALTER TABLE packages DROP COLUMN scope;
ALTER TABLE packages DROP COLUMN owner_id;

ALTER TABLE packages
    ADD COLUMN visibility text NOT NULL DEFAULT 'book',
    ADD COLUMN archived boolean NOT NULL DEFAULT false,
    ADD COLUMN created_by text,
    ADD CONSTRAINT packages_visibility_check CHECK (visibility IN ('view', 'book', 'trusted', 'manager')),
    ADD CONSTRAINT packages_created_by_fkey
        FOREIGN KEY (created_by, group_id) REFERENCES users(id, group_id);

-- Lines key on the availability grouping used for browsing and booking:
-- commercial_name holds the product type name, which is the article's
-- commercial_name or, for articles without one, its common_name. location_id
-- is always set because articles.location_id is NOT NULL. Deleting a location
-- is only possible when no article uses it, so lines for it could never
-- resolve again and are removed with it.
DROP TABLE package_items;
CREATE TABLE package_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id text NOT NULL REFERENCES groups(id),
    package_id uuid NOT NULL REFERENCES packages(id) ON DELETE CASCADE,
    commercial_name text NOT NULL,
    location_id uuid NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    quantity int NOT NULL DEFAULT 1,
    CONSTRAINT package_items_quantity_check CHECK (quantity > 0),
    CONSTRAINT package_items_name_check CHECK (commercial_name <> ''),
    CONSTRAINT package_items_unique_line UNIQUE (package_id, commercial_name, location_id)
);
CREATE INDEX idx_package_items_group ON package_items(group_id);
CREATE INDEX idx_package_items_location ON package_items(location_id);

ALTER TABLE group_settings
    ADD COLUMN package_manage_role text NOT NULL DEFAULT 'trusted',
    ADD CONSTRAINT group_settings_package_manage_role_check
        CHECK (package_manage_role IN ('book', 'trusted', 'manager'));

-- +goose Down

ALTER TABLE group_settings
    DROP CONSTRAINT group_settings_package_manage_role_check,
    DROP COLUMN package_manage_role;

DROP TABLE package_items;
CREATE TABLE package_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id text NOT NULL REFERENCES groups(id),
    package_id uuid NOT NULL REFERENCES packages(id) ON DELETE CASCADE,
    category_id uuid REFERENCES categories(id),
    article_id uuid REFERENCES articles(id),
    quantity int NOT NULL DEFAULT 1
);

ALTER TABLE packages
    DROP CONSTRAINT packages_created_by_fkey,
    DROP CONSTRAINT packages_visibility_check,
    DROP COLUMN created_by,
    DROP COLUMN archived,
    DROP COLUMN visibility;

ALTER TABLE packages
    ADD COLUMN scope text NOT NULL DEFAULT 'org',
    ADD COLUMN owner_id text,
    ADD CONSTRAINT packages_scope_check CHECK (scope IN ('org', 'personal')),
    ADD CONSTRAINT packages_owner_id_fkey
        FOREIGN KEY (owner_id, group_id) REFERENCES users(id, group_id);

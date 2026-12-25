-- +goose Up

-- A package's optional cover image is its own product_images row (never shared
-- with an article), so deleting the row, for example through "my images",
-- simply clears the cover. Tags are free-text labels kept on the package.
ALTER TABLE packages
    ADD COLUMN image_id uuid REFERENCES product_images(id) ON DELETE SET NULL,
    ADD COLUMN tags text[] NOT NULL DEFAULT '{}';

CREATE INDEX idx_packages_image ON packages(image_id) WHERE image_id IS NOT NULL;

-- +goose Down

DROP INDEX idx_packages_image;
ALTER TABLE packages
    DROP COLUMN tags,
    DROP COLUMN image_id;

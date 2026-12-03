-- +goose Up

-- The broken-links list filters article_links by (group_id, last_status).
CREATE INDEX IF NOT EXISTS idx_article_links_group_status
    ON article_links (group_id, last_status);

-- The representative-article lookup matches articles by product-type scope key
-- within a group, ordered by created_at. This expression index serves both the
-- lateral join and the scope-based link queries.
CREATE INDEX IF NOT EXISTS idx_articles_group_scope_created
    ON articles (group_id, (COALESCE(NULLIF(commercial_name, ''), common_name)), created_at);

-- +goose Down
DROP INDEX IF EXISTS idx_articles_group_scope_created;
DROP INDEX IF EXISTS idx_article_links_group_status;

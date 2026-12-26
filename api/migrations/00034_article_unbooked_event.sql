-- +goose Up

-- Removing an item from a booking is logged on the article as 'unbooked', the
-- counterpart of 'booked'.
ALTER TABLE article_events DROP CONSTRAINT article_events_type_check;
ALTER TABLE article_events ADD CONSTRAINT article_events_type_check CHECK (event_type IN (
    'status_change', 'issue_reported', 'issue_resolved',
    'booked', 'picked_up', 'returned', 'note', 'count_changed', 'unbooked'
));

-- +goose Down
DELETE FROM article_events WHERE event_type = 'unbooked';
ALTER TABLE article_events DROP CONSTRAINT article_events_type_check;
ALTER TABLE article_events ADD CONSTRAINT article_events_type_check CHECK (event_type IN (
    'status_change', 'issue_reported', 'issue_resolved',
    'booked', 'picked_up', 'returned', 'note', 'count_changed'
));

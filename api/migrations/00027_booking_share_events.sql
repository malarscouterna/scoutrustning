-- +goose Up

-- Adding or removing a booking share is recorded in the booking's comment
-- thread as a 'shares_changed' event. A burst of share actions by the same
-- actor is merged into one entry, mirroring items_changed.
-- Keep every type from migration 00023 and add 'shares_changed'.
ALTER TABLE booking_events DROP CONSTRAINT booking_events_type_check;
ALTER TABLE booking_events ADD CONSTRAINT booking_events_type_check CHECK (event_type IN (
    'submitted', 'approved', 'rejected', 'cancelled', 'note',
    'items_changed', 'dates_changed', 'details_changed', 'auto_archived', 'swap',
    'reopened', 'pickup_finished', 'shares_changed'
));

-- +goose Down
DELETE FROM booking_events WHERE event_type = 'shares_changed';
ALTER TABLE booking_events DROP CONSTRAINT booking_events_type_check;
ALTER TABLE booking_events ADD CONSTRAINT booking_events_type_check CHECK (event_type IN (
    'submitted', 'approved', 'rejected', 'cancelled', 'note',
    'items_changed', 'dates_changed', 'details_changed', 'auto_archived', 'swap',
    'reopened', 'pickup_finished'
));

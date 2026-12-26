-- +goose Up

-- Merging one booking into another is logged as 'merged' on both bookings.
ALTER TABLE booking_events DROP CONSTRAINT booking_events_type_check;
ALTER TABLE booking_events ADD CONSTRAINT booking_events_type_check CHECK (event_type IN (
    'submitted', 'approved', 'rejected', 'cancelled', 'note',
    'items_changed', 'dates_changed', 'details_changed', 'auto_archived', 'swap',
    'reopened', 'pickup_finished', 'shares_changed',
    'pickup_started', 'return_marked', 'return_finished', 'copied', 'merged'
));

-- +goose Down
DELETE FROM booking_events WHERE event_type = 'merged';
ALTER TABLE booking_events DROP CONSTRAINT booking_events_type_check;
ALTER TABLE booking_events ADD CONSTRAINT booking_events_type_check CHECK (event_type IN (
    'submitted', 'approved', 'rejected', 'cancelled', 'note',
    'items_changed', 'dates_changed', 'details_changed', 'auto_archived', 'swap',
    'reopened', 'pickup_finished', 'shares_changed',
    'pickup_started', 'return_marked', 'return_finished', 'copied'
));

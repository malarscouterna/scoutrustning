-- +goose Up

-- Every booking-changing action is recorded in the booking thread. This adds
-- the types that had none: starting a pickup, marking items as delayed, damaged
-- or missing, completing the return and copying a booking.
ALTER TABLE booking_events DROP CONSTRAINT booking_events_type_check;
ALTER TABLE booking_events ADD CONSTRAINT booking_events_type_check CHECK (event_type IN (
    'submitted', 'approved', 'rejected', 'cancelled', 'note',
    'items_changed', 'dates_changed', 'details_changed', 'auto_archived', 'swap',
    'reopened', 'pickup_finished', 'shares_changed',
    'pickup_started', 'return_marked', 'return_finished', 'copied'
));

-- Swaps made for a delayed or broken item were stored under the waiting
-- booking's creator. Mark them as system actions.
UPDATE booking_events SET metadata = '{"system": true}'
WHERE event_type = 'swap'
    AND message LIKE 'Bytte automatiskt ut % eftersom det ursprungliga föremålet inte längre var tillgängligt.';

-- +goose Down
DELETE FROM booking_events WHERE event_type IN ('pickup_started', 'return_marked', 'return_finished', 'copied');
ALTER TABLE booking_events DROP CONSTRAINT booking_events_type_check;
ALTER TABLE booking_events ADD CONSTRAINT booking_events_type_check CHECK (event_type IN (
    'submitted', 'approved', 'rejected', 'cancelled', 'note',
    'items_changed', 'dates_changed', 'details_changed', 'auto_archived', 'swap',
    'reopened', 'pickup_finished', 'shares_changed'
));

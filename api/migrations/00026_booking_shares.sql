-- +goose Up

-- Booking sharing: extra users or teams a booking is shared with, beyond the
-- creator and the booking's primary team. A share is either an individual user
-- or a whole team (member access is resolved by team name from the caller's
-- claims). 'edit' may change the booking's contents but never manage shares or
-- cancel it; 'view' may read it and comment. Ownership never changes.
CREATE TABLE booking_shares (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id text NOT NULL REFERENCES groups(id),
    booking_id uuid NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
    user_id text,
    team_id uuid REFERENCES teams(id) ON DELETE CASCADE,
    permission text NOT NULL,
    created_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT booking_shares_permission_check CHECK (permission IN ('edit', 'view')),
    CONSTRAINT booking_shares_target_check CHECK ((user_id IS NULL) <> (team_id IS NULL)),
    CONSTRAINT booking_shares_unique_user UNIQUE (booking_id, user_id),
    CONSTRAINT booking_shares_unique_team UNIQUE (booking_id, team_id),
    FOREIGN KEY (user_id, group_id) REFERENCES users(id, group_id),
    FOREIGN KEY (created_by, group_id) REFERENCES users(id, group_id)
);

CREATE INDEX idx_booking_shares_booking ON booking_shares(booking_id);
CREATE INDEX idx_booking_shares_user ON booking_shares(user_id);
CREATE INDEX idx_booking_shares_team ON booking_shares(team_id);

-- +goose Down

DROP TABLE booking_shares;

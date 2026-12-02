-- +goose Up

-- Collaborative bookings: extra users or teams beyond the creator and the
-- booking's primary team. A participant is either an individual user or a
-- whole team (member access is resolved by team name from the caller's claims).
-- 'editor' may change the booking's contents but never manage participants or
-- cancel it; 'viewer' may read it and comment.
CREATE TABLE booking_participants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id text NOT NULL REFERENCES groups(id),
    booking_id uuid NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
    user_id text,
    team_id uuid REFERENCES teams(id) ON DELETE CASCADE,
    role text NOT NULL,
    created_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT booking_participants_role_check CHECK (role IN ('editor', 'viewer')),
    CONSTRAINT booking_participants_target_check CHECK ((user_id IS NULL) <> (team_id IS NULL)),
    CONSTRAINT booking_participants_unique_user UNIQUE (booking_id, user_id),
    CONSTRAINT booking_participants_unique_team UNIQUE (booking_id, team_id),
    FOREIGN KEY (user_id, group_id) REFERENCES users(id, group_id),
    FOREIGN KEY (created_by, group_id) REFERENCES users(id, group_id)
);

CREATE INDEX idx_booking_participants_booking ON booking_participants(booking_id);
CREATE INDEX idx_booking_participants_user ON booking_participants(user_id);
CREATE INDEX idx_booking_participants_team ON booking_participants(team_id);

-- +goose Down

DROP TABLE booking_participants;

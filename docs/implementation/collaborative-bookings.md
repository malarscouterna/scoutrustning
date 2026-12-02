# Collaborative bookings

Status: design agreed 2026-12-02; implementation started. This is the design and
decision record for `docs/implementation/pre-release.md` item 12.
Tracks status against that checklist.

## Goal

Let other teams (troops or roles) and specific people be added to a booking as
participants, so several teams can collaborate on one activity without sharing a
login or handing over ownership of the booking. The primary booker keeps
ownership; participants get scoped access to the same booking.

## Data model

Migration `00026_booking_participants.sql` adds a single table:

```sql
booking_participants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id text NOT NULL REFERENCES groups(id),
    booking_id uuid NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
    user_id text NULL,
    team_id uuid NULL REFERENCES teams(id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('editor', 'viewer')),
    created_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    -- exactly one of user_id / team_id is set
    CHECK ((user_id IS NULL) <> (team_id IS NULL)),
    UNIQUE (booking_id, user_id),
    UNIQUE (booking_id, team_id),
    -- both target and creator must be users in the same group
    FOREIGN KEY (user_id, group_id) REFERENCES users(id, group_id),
    FOREIGN KEY (created_by, group_id) REFERENCES users(id, group_id)
)
```

- Indexes on `booking_id`, `user_id`, and `team_id` (participant lookups and
  list-query matching).
- `group_id` is carried on every row and every query filters on it - the usual
  multi-tenancy rule. The composite FKs to `users(id, group_id)` also make a
  cross-group participant structurally impossible.
- A participant is **either** a user **or** a team, never both. The XOR check
  enforces that.
- **Team participants are resolved by team name against the caller's JWT**, not
  by team id stored anywhere on the user. `GetBookingParticipantRole` matches
  `bp.team_id` against `teams.name = ANY(@team_names)`, where the names come
  from the JWT claims. This means that when someone leaves a team, their
  participant access disappears automatically on the next request - there is no
  membership cache or backfill to keep in sync. It also means a team rename
  changes who resolves to the participant row, which is the desired behavior
  (the row refers to the team, not to a snapshot of its members).

## Permissions

Three groups of callers:

### Primary booker, primary team, and managers (full rights)

- The primary booker is `bookings.created_by`.
- Members of the booking's `used_by_team` are treated the same as the booker for
  access purposes (this is the existing pre-collaboration behavior).
- Managers always have full rights.
- **Only this group may cancel the booking or manage participants.** Neither
  editors nor viewers can cancel, add participants, or remove participants.

### Editor participant (person with `editor`, or member of an `editor` team)

- Edit dates and items.
- Comment on the thread.
- Submit / resubmit.
- Perform pickup and return.

Cannot cancel the booking and cannot manage participants.

### Viewer participant

- View booking details and the comment thread.
- Post comments (can comment, but cannot change anything else).

### What does not change

Approval level, access gates, and personal-booking rules always derive from the
**primary booker / primary team** - never from the participant. Being added as an
editor does not elevate the participant's own access level, and it does not let a
`view`-level user approve or pick up something their own team could not. The
booking can do exactly what the primary booker could do.

## Approval-resolution correction

`resolveBookingAccess` currently resolves the booking's effective access with
`claims.AccessForTeam(booking.used_by_team_id)` and falls back to `AccessBook`.
That is wrong once participants exist: an editor from another team would be
resolved as `book`-level even when the primary team is `trusted`, because
`AccessForTeam` looks at the *caller's* team, not the booking's primary team.

Fix it by looking up the primary team's stored `teams.access_level` from the
database instead. This has two effects:

1. Collaborative bookings resolve the approval/access level from the team that
   owns the booking, regardless of who is editing it.
2. It also fixes manager-created bookings on behalf of a non-trusted team, which
   currently inherit the manager's own access instead of the target team's.

The fallback when the booking has no primary team (a personal booking) stays
`AccessBook`, and personal-booking approval rules already force manager
confirmation independently.

## API surface

- `GET /bookings/{id}` gains:
  - `participants[]` - user or team, role, name/picture/email as applicable.
  - `caller_role` - `"owner" | "manager" | "editor" | "viewer" | ""`.
  - `can_manage_participants` - boolean, true for owner/manager/primary team.
- `POST /bookings/{id}/participants` with `{user_id | team_id, role}`.
- `DELETE /bookings/{id}/participants/{participantId}`.
  - Both endpoints are restricted to owner/manager/primary-team members.
- `GET /users/search?q=` - participant picker. Returns `id`, `name`, `picture`
  only (deliberately no email), requires book access or above, group-scoped,
  limit 20, excludes the caller.
- Booking list queries gain participant matching plus `is_participant` and
  `participant_count`, so participant bookings show up in the caller's list and
  can be badged. `is_participant` reflects only the explicit participant table,
  not ownership/primary-team access.

## UX

- **Booking detail page:** a "Lägg till deltagare" section listing current
  participants and an add field (user search or team picker). Visible to
  owner/manager/primary team only; editors/viewers see the list read-only.
- **BookingCard:** participant count / avatar badge so a booking with
  collaborators is recognizable at a glance.
- **Bookings list:** participant bookings appear, visually distinguished from the
  caller's own bookings (same principle as the existing personal-booking
  distinction).

## Non-goals and decisions

- **No notification on add/remove.** Adding or removing a participant is silent;
  the booking thread is the record.
- **No re-approval when participants change.** Participants do not change the
  primary booker or the approval basis, so an approved booking stays approved.
- **No `booking_events` rows for participant changes.** Participant management is
  not part of the booking narrative the thread represents.
- **Participants are allowed on personal bookings.** The primary booker still
  owns the booking; personal-booking approval rules still apply.
- **Participants do not inherit or elevate permissions.** No participant gets a
  higher effective access level than the primary booker. A viewer can always
  read and comment, but never edit; an editor can edit, but never cancel or
  manage participants.

## Docs to update when implemented

- `docs/API.md` - the new participant endpoints and the `GET /bookings/{id}`
  fields.
- `docs/implementation/SPEC.md` - data model, permissions, and availability
  implications.
- `docs/guide.md` - user-facing description of adding collaborators.
- `CLAUDE.md` (and `.amazonq/rules/project-context.md`) - project structure and
  identity notes if the participant model changes how teams/claims are described.

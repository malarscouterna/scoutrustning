# Booking sharing

Status: implemented 2026-12-02. This is the design and
decision record for `docs/implementation/pre-release.md` item 12.
Tracks status against that checklist.

## Goal

Let other teams (troops or roles) and specific people be given access to a
booking, so several teams can collaborate on one activity without sharing a
login or handing over ownership of the booking. Sharing is collaboration around
one team's booking: the booking still belongs to its owner and primary team, and
ownership never changes. The people and teams a booking is shared with get
scoped access to that same booking.

## Data model

Migration `00026_booking_shares.sql` adds a single table:

```sql
booking_shares (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id text NOT NULL REFERENCES groups(id),
    booking_id uuid NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
    user_id text NULL,
    team_id uuid NULL REFERENCES teams(id) ON DELETE CASCADE,
    permission text NOT NULL CHECK (permission IN ('edit', 'view')),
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

- Indexes on `booking_id`, `user_id`, and `team_id` (share lookups and
  list-query matching).
- `group_id` is carried on every row and every query filters on it - the usual
  multi-tenancy rule. The composite FKs to `users(id, group_id)` also make a
  cross-group share structurally impossible.
- A share is **either** a user **or** a team, never both. The XOR check
  enforces that.
- **Team shares are resolved by team ID against the caller's JWT**, not by team
  name. `GetBookingSharePermission` matches `bs.team_id` against
  `@team_ids`, the UUIDs carried by the caller's team memberships. This means
  that when someone leaves a team, their shared access disappears automatically
  on the next request - there is no membership cache or backfill to keep in
  sync. Renaming a team changes nothing: the share row refers to the team, and
  resolution never relied on its display name (names are only unique per
  group/name/type). The primary team uses the same ID-based match.

## Permissions

Three groups of callers:

### Owner, primary team, and managers (full rights)

- The owner is `bookings.created_by`, and ownership never changes.
- Members of the booking's `used_by_team` are treated the same as the owner for
  access purposes (this is the existing pre-sharing behavior).
- Managers always have full rights.
- **Only this group may cancel the booking or manage shares.** Neither `edit`
  nor `view` shares can cancel, add shares, or remove shares.

### Edit share (person with `edit`, or member of an `edit` team)

- Edit dates and items.
- Comment on the thread.
- Submit / resubmit.
- Perform pickup and return.

Cannot cancel the booking and cannot manage shares.

### View share (person with `view`, or member of a `view` team)

- View booking details and the comment thread.
- Post comments (can comment, but cannot change anything else).

### What does not change

Approval level, access gates, and personal-booking rules always derive from the
**owner / primary team** - never from a share. Being shared with `edit` access
does not elevate the recipient's own access level, and it does not let a
`view`-level user approve or pick up something their own team could not. The
booking can do exactly what the owner could do.

## Approval resolution

`resolveBookingAccess` resolves the booking's effective access from the primary
team's stored `teams.access_level`, looked up by team ID, and falls back to
`AccessBook` for personal bookings. It never uses the *caller's* own team: an
`edit` share holder from a `book`-level team editing a `trusted` team's booking
gets `trusted` treatment, because the approval basis is the team that will use
the equipment.

1. Shared bookings resolve the approval/access level from the team that owns the
   booking, regardless of who is editing it.
2. Manager-created bookings on behalf of a non-trusted team get that team's
   access level instead of inheriting the manager's own.

The fallback when the booking has no primary team (a personal booking) stays
`AccessBook`, and personal-booking approval rules already force manager
confirmation independently.

## API surface

- `GET /bookings/{id}` gains:
  - `shares[]` - user or team, permission, name/picture/email as applicable.
  - `caller_access` - `"owner" | "manager" | "edit" | "view" | ""`.
  - `can_manage_shares` - boolean, true for owner/manager/primary team.
- `POST /bookings/{id}/shares` with `{user_id | team_id, permission}`.
- `DELETE /bookings/{id}/shares/{shareId}`.
  - Both endpoints are restricted to owner/manager/primary-team members.
- `GET /users/search?q=` - share picker. Returns `id`, `name`, `picture`
  only (deliberately no email), requires book access or above, group-scoped,
  limit 20, excludes the caller.
- Booking list queries gain share matching, so a booking shared with the caller
  shows up in their list. There are no `is_share` or share-count fields: shared
  bookings are **not** distinguished in lists.

## UX

- **Booking detail page:** a **Delad med** (English "Shared with") section
  listing current shares and a **Dela** ("Share") action that opens a user
  search or team picker. Everyone who can view the booking sees the list;
  owner/manager/primary team can add and remove shares.
- **No recipient note:** the booking page does not show a note addressed to the
  people a booking was shared with.
- **Bookings list:** shared bookings appear like any other booking - no chip,
  badge, or count distinguishes them.
- **Any status:** sharing works in every booking status, including after the
  booking has been returned.

## Thread trace

Adding or removing a share logs a `shares_changed` booking event, visible in the
booking comment thread to anyone who can view the booking. A burst of share
actions by the same actor within 10 minutes merges into one entry, mirroring
`items_changed`; a different actor or an intervening event starts a fresh row.
Each merge bumps the row's `created_at` so it sorts as the latest activity.
`metadata` stores the ordered change list (`action`, `target_type`, `name`, and
`permission` for additions) and `message` is a rendered summary such as
"Delade bokningen med Anna (kan ändra)" or "Tog bort delningen med Erik".
Opposite actions for the same target inside the window collapse to their net
effect - add then remove drops the target, remove then add keeps one addition
with the latest permission - and an event left with no changes is deleted.
Recording is best-effort: a failure is logged and never fails the share
operation itself. No notification is sent.

## Non-goals and decisions

- **No notification.** Adding or removing a share sends no email or chat
  notification; the booking thread records it instead (see Thread trace).
- **No re-approval when shares change.** Shares do not change the owner or the
  approval basis, so an approved booking stays approved.
- **Available in every status.** Sharing is not gated on booking status -
  including after return.
- **No list distinction.** Shared bookings are not badged or counted in lists.
  A booking belongs to one team; sharing only changes who can open it.
- **No recipient note.** There is no note on the booking page addressed to the
  recipient of a share.
- **Shares are allowed on personal bookings.** The owner still owns the
  booking; personal-booking approval rules still apply.
- **Shares do not inherit or elevate permissions.** No share holder gets a
  higher effective access level than the owner. A `view` share holder can
  always read and comment, but never edit; an `edit` share holder can edit, but
  never cancel or manage shares.

## Docs to update when implemented

- `docs/API.md` - the share endpoints and the `GET /bookings/{id}` fields.
- `docs/implementation/SPEC.md` - data model, permissions, and availability
  implications.
- `docs/guide.md` - user-facing description of sharing a booking.
- `CLAUDE.md` (and `.ai/project-context.md`) - project structure and
  identity notes if the share model changes how teams/claims are described.

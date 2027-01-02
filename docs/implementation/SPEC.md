# scoutrustning - Equipment Booking Service

An equipment booking service for Mälarscouterna (and eventually other scout groups and districts). Leaders book scouting equipment (tents, stoves, knives, etc.), pick it up with a checklist, and return it. Equipment managers maintain inventory and handle issue reports.

## Context

This is a standalone service, unrelated to the ScoutSync project in ms-integrations. Different maintainers, different users.

## Roles

All roles come from OIDC token claims (ScoutID via Keycloak). Users are identified by their Keycloak member ID (e.g. `3000924`). A tenant is a Scoutnet organisation: a group (e.g. `766` for Mälarscouterna) or another entity type such as a district (`district:111`, from Scoutnet district `111`). See [organisation-types.md](organisation-types.md).

- **Leader** - can book from bookable articles. Some articles require equipment manager approval. Can report issues on any article.
- **Project leader** - can book anything without approval. Can report issues.
- **Equipment manager** - full inventory CRUD, manages issue reports, approves bookings that require it, moves articles between locations/statuses.

All authenticated users can view equipment and report issues.

## Core Concepts

### Articles

An article is either:
- **Individually tracked** - a specific item with its own identity (e.g. "Sibley 10", "Primus 12"). Bookings reference the specific item.
- **Quantity tracked** - a type of item where we track count, not individuals (e.g. "liggunderlag", "hajkbricka"). Bookings reserve a quantity.

Both types are modeled as individual article records in the database. For quantity-tracked items, each record represents one unit, but the UI groups them and users book by count.

**Identifying tracking type**: Individually tracked items have distinct names (e.g. "Sibley 1", "Sibley 2"). Quantity-tracked items share the same name and don't need individual identification at pickup - the checklist just says "grab 5 Tältlampa LED" instead of listing specific items.

**Setting up quantity-tracked items**: The CSV import creates one record per row. For items that should be quantity-tracked (e.g. LED tent lights where you have 47 but the spreadsheet only has 1 row), the equipment manager marks the item as quantity-tracked in the UI and sets the actual count, which creates the additional records. This keeps import simple and puts inventory knowledge with the manager.

**Article assignment**: When booking, users don't choose specific items - they book "3 tents" or "10 liggunderlag". The system assigns specific articles when the booking is confirmed (based on availability and location). At pickup, the checklist shows which specific items to collect (e.g. "Sibley 10 - shelf 3 in Hajkförrådet"). During pickup, the user can override assignments: swap one assigned article for another available one if needed.

Article fields:
- Commercial name (product type for grouping and booking, e.g. "Sibley", "Stormkök"). Users browse and book by this name - "I need 3 Sibley tents". This is what distinguishes a Sibley from a Primus.
- Common name (individual item identifier, e.g. "Sibley 1", "Sibley 2"). Used for physical identification at pickup - a label/sticker on the item. The numbering is just a convention; the database tracks by UUID.
- Category / subcategory (broad grouping for filtering, e.g. Sova, Mat, Säkerhet, Verktyg)
- Location (where it physically is)
- Status (determines availability)
- Image (per product type, see Image Handling below)
- Description
- Usage instructions
- Purchase date and price
- Place (free text - where within the location, e.g. "shelf 3")
- Manager notes (private, only visible to equipment managers)
- Whether it's individually tracked or quantity-tracked
- Approval level (none/low/high) - controls whether booking requires manager approval

**Article links**: reusable resources (user guides, repair manuals, videos) are stored per product type, not per physical copy - the same scope as description and instructions (commercial name, falling back to common name). Links carry a free-text label, an http(s) URL and `public` or `trusted` visibility; trusted links are filtered server-side by access level. A hardened background checker runs daily (10 minutes in dev, plus "Check now") and the manager-only Kårinställningar → Utrustning page surfaces failures, including acknowledged ones with an undo. Each broken-link row carries the representative article id (the oldest matching article, `null` once all copies are gone) so the UI deep-links to the article editor. See [article-links.md](article-links.md).

### Locations

Per-group, admin-configured. Mälarscouterna's initial set:
Kammaren, Östergården, Ladan, Kallförrådet, Hajkförrådet, Magasinet, Verkstan

### Statuses

Article status represents the item's **condition** - an orthogonal concern from booking state (reserved, loaned out, etc.), which is computed from booking data.

| Status | Bookable? | Notes |
|---|---|---|
| OK | Yes | Working, no issues |
| Reported - usable | Yes | Flagged issue, still usable. Derived from open `usable`-severity issues. |
| Incoming | Yes (future) | Ordered/planned, bookable for dates after `expected_available_date` |
| Reported - unusable | No | Flagged issue, not usable. Derived from open `unusable`-severity issues. |
| Reported - missing | No | Flagged missing. Derived from open `missing`-severity issues. |
| Under repair | No (until date) | Out for repair, bookable for dates after `expected_available_date` |
| Archived | No | Retired from inventory |

**UPDATE**: The `lost` article status has been removed. Articles confirmed gone should be set to `archived`. Missing items are reported via an issue with `missing` severity instead. Article status is now derived from open issue entities - see Issue Reports below.

### Packages

Note: the UI calls packages "kit"; API, database and code keep the name `package`.

Predefined sets of articles for common scenarios (e.g. "2-dagars hajk för 8 utmanare", "brända mandlar-kittet"). A package is a template - when a user selects one, it populates their booking cart which they can then adjust.

**UPDATE**: packages are group-wide only (no personal scope). Anyone at or above `group_settings.package_manage_role` maintains them, and each package has a `visibility` level that controls who sees and can apply it. See [packages.md](packages.md).

### Bookings

A booking is a reservation of articles for a date range (day granularity), created by a person.

**Booking ownership**: A booking has a creator (the logged-in user) and a "used by" field which can be:
- A unit (e.g. "Yggdrasil") - all leaders of that unit can see the booking, do pickup, do (partial) returns, and manage it. Units are a managed entity (database table), populated from OIDC claims or created by equipment managers. Unit membership comes from OIDC group claims. Leaders can only book for units they belong to.
- A project (e.g. "Valborg 2026") - same as units but for temporary cross-unit activities. Project leaders can only book for projects they belong to. Projects bypass article approval requirements. Both units and projects are stored in the `units` table with a `type` column (`unit` or `project`).
- **UPDATE**: The `project` type and `project_leader` role have been removed. Units and projects are now both stored in the `teams` table with a `type` column (`troop` or `role`). Each team has a configurable `access_level` (view, book, trusted, manager). The booking's "used by" team determines the effective access level for approval decisions. See [access-levels.md](docs/implementation/access-levels.md).
- An external person (free-text name + contact info) - only the creator and equipment managers can manage it.
- Empty - personal booking, only the creator manages it.
- Equipment managers can book for any unit, project, or external person.

- **UPDATE (2026-12-02): Booking sharing.** A booking can now also be shared with explicit teams or users (`booking_shares`), each with permission `edit` or `view`. Ownership never changes - the booking still belongs to its creator and primary team. Access is resolved at three levels:
  - **View**: creator, equipment manager, primary-team member, or anyone the booking is shared with (user row or member of a shared-with team).
  - **Edit** (update dates/title, add/remove items, reopen, submit, pickup, finish pickup, item pickup/swap and return mutations): the view set plus shares with permission `edit`. Changing ownership (`used_by_team_id`, `used_by_external`, `used_by_external_contact`) additionally needs the manage set; an `edit` share may resend those fields unchanged.
  - **Manage** (cancel, add/remove shares, change ownership): creator, equipment manager, or primary-team member only - shares never qualify.
  - `view` shares may still read the booking and add notes. The booking detail response exposes `shares`, `caller_access` (`owner`/`manager`/`edit`/`view`/`""`) and `can_manage_shares`. Booking lists include shared bookings but expose no share flag or count - shared bookings are not distinguished in lists. Adding or removing a share logs a merged `shares_changed` event in the booking thread (no notification is sent). Copying a booking needs book access, view access to the source, and the same ownership rights as creating that owner (manager, member of the source team, or the personal-booking permission for a personal source).
- **UPDATE (2026-12-02): Approval follows the primary team.** Approval decisions no longer use the acting user's team membership. They read the booking's `used_by_team_id` team `access_level` from the database (falling back to `book` for personal bookings), so an editor from a trusted team cannot upgrade a book-level booking and a manager booking on behalf of a trusted team gets that team's approval treatment. See [access-levels.md](docs/implementation/access-levels.md).

- **UPDATE (2027-01-02): Scouts can book.** A troop entry without any role in the ScoutID token is a plain member. Per troop, people with a role in it and managers choose whether such members can book (`teams.members_can_book`, off by default). A member without a role gets at most `book` access in the team, cannot change its settings, and gets no team notifications beyond their own bookings. Booking for a team now requires `book` access in that team and the group's booking permission, also in the API. See "Members without a role" in [access-levels.md](access-levels.md).
This means partial returns by different leaders are natural: leader A picks up on Friday, leader B returns half on Sunday, leader C returns the rest on Monday. All see the same booking because they share the unit.

**Date limits.** The server refuses a start date before today in `Europe/Stockholm`, except for equipment managers, and any date more than 3 years (`maxBookingYears`) from today in either direction, for everyone. On update only changed dates are checked, so ongoing bookings stay editable. Submitting does not re-check the dates. The web form mirrors the rules in `$lib/bookingDates.ts`.

#### Booking lifecycle

```
Draft → Submitted → [Approved] → Confirmed → Picked up → Returned
                  → Rejected                             → Cancelled
         Cancelled ←──────────────────────────┘
```

- **Draft** - user is building their cart
- **Submitted** - booking requested. If no articles have `approval_level` != `none`, auto-transitions to Confirmed. If any article has `low` approval and user is a project leader, auto-confirms. If any article has `high` approval, only managers auto-confirm. Otherwise waits for manager approval. Leaders can set `force_approval` on submit to request manager review even when all items are freely bookable.
- **UPDATE**: Approval is now based on the booking's team access level, not user roles. `low` auto-confirms for `trusted` and `manager` teams. `high` always needs approval (including managers - they can approve their own bookings but must go through the flow). Personal bookings (no team) use `book` level. See [access-levels.md](docs/implementation/access-levels.md).
- **UPDATE (2027-01-02)**: When the person submitting or changing a booking belongs to its primary team without a role (and is not an equipment manager), the team counts as `book` at most. A scout is never auto-approved as trusted, while a leader submitting the same booking gets the team's level.
- **Approved/Rejected** - equipment manager acts on bookings that need approval. Approval auto-transitions to Confirmed. Rejection reverts to Draft with a message so the leader can edit and resubmit.
- **Confirmed** - booking is locked in, articles reserved
- **Picked up** - user has collected the equipment. Per-article checklist shows which specific items to collect and where to find them. Tick off each item. Can swap assigned items for other available ones and add extras during pickup.
- **Returned** - user has returned equipment. Per-article checklist on return. Each article can be marked with a return status:
  - Returned OK
  - Delayed (item not returned yet, expected return date set, booking stays open)
  - Broken (triggers issue report)
  - Lost (triggers issue report, article status updated)

#### Merging bookings

A user can merge another booking into the one they are viewing. Its items move over, it is cancelled, and both threads get a `merged` note linking to the other. The kept booking's dates, title and shares apply; comments stay where they were written. No cancellation notification is sent.

- **Who and what**: cancel rights on both (creator, primary-team member or equipment manager). They must share the creator, the team or the external borrower name; a missing team or borrower matches nothing. The kept booking's owner fields apply. Returned and cancelled bookings are excluded, as is any booking where a return has started. A picked-up booking can only be merged into a `confirmed`, `approved` or `picked_up` one.
- **All or nothing**: nothing changes if a moved item is not free for the kept booking's dates, or if both bookings hold the same unit (possible when their dates differ). No substitute unit is picked. Items released as `not_picked_up` stay behind, and such a row on the kept booking gives way to the incoming one. An item already collected only has to be free of other bookings, whatever its condition.
- **Status**: picked-up items stay picked up, and the result is `picked_up` if the kept booking is or any moved item is collected. A `rejected` booking reopens to `draft`; `draft` and `submitted` are unchanged.
- **Approval**: judged by the kept booking's team. A moved item keeps an earlier approval if the source was approved, the kept period overlaps the approved one and at most 2 days of it fall outside (`mergeApprovalSlackDays`); separate or much longer periods do not carry over. Across teams only a manager's approval counts, not an automatic confirmation, so merging is no way around approval. Otherwise, if the item needs approval, a `confirmed` or `approved` booking goes back to `submitted`, and a merge that would end in `picked_up` is refused, since a picked-up booking is never reopened.
- **UPDATE (2026-12-26)**: Merging was first accomplished per spec requiring the same creator, team and borrower, and source dates covering the kept dates; the two points above replace that.

The merge holds the assignment lock and row locks on both bookings and their items in one transaction.

**UPDATE (2026-12-26)**: A merge restarts the kept booking's draft archive deadline (counted from the latest merge into it instead of from creation), so an old or rejected booking is not archived right after receiving another's items. A merge into a `submitted` booking notifies the managers like a resubmission, listing the changes.

#### Availability

An article is available for a date range if:
- Its condition is bookable: status is OK, Reported - usable, or (Incoming/Under repair with `expected_available_date` <= booking start date)
- It is not assigned to an overlapping booking in a reserving status - `draft`, `submitted`, `rejected`, `confirmed`, `approved`, `picked_up` - where it hasn't been fully returned (return_status is NULL or 'delayed')

A `rejected` booking still holds its items until the leader resubmits it or the rejected-booking auto-archive releases it, so those items are not offered to other bookings in the meantime.

**UPDATE (2026-12-26)**: Assigning is check-then-write, so every path that assigns an article (adding items, applying a package, copying, merging, pickup swap, date-change swap, delayed-return and nightly swap, archive swap) runs in one transaction holding a per-group advisory lock and re-reads the booking inside it. Copying a booking checks availability too: an item whose article is taken gets an equivalent free unit, or is left out and counted.

**UPDATE (2026-12-26)**: Every change of a booking's status (submit, approve, reject, reopen, cancel, item removal, finishing a pickup, return, registering a return, auto-archive) takes the same lock and reads the booking under it, so none acts on a stale status. A released or returned item only takes its article back (ticking or unticking it, undoing its return) while no other booking holds it: `409 item_held_by_other_booking`. A `picked_up` booking cannot be submitted, and removing its only collected item restores the status it had before the pickup.

**UPDATE (2026-12-26)**: Bulk archive handles every reserving booking holding the article: swap to an equivalent unit where possible; otherwise a draft or rejected booking loses the item (noted in its thread) and any other status blocks the archive, which then changes nothing. The same rule, under the same lock, covers every archiving path: bulk archive, `PUT /articles/{id}/status`, the article edit and quantity count reduction (which takes unbooked units first). CSV import never archives.

**UPDATE (2026-12-26)**: A booking reopened to draft (edit, Reopen, adding or removing items, applying a package, merge) gets a new draft archive deadline, counted from the latest reopening or merge. It is read from the `reopened` and `merged` thread events; reopening a rejected booking records a `reopened` event that the thread does not show. The advance warning is sent once per deadline, so a new countdown warns again. A draft that was never reopened or merged into counts from its creation as before.

**UPDATE (2026-12-02)**: Availability queries previously omitted `rejected` from the reserving status set, allowing the same articles to be double-booked while a rejected booking awaited resubmission. All availability paths now treat `rejected` as reserving, matching the auto-archive design. `current_booking_*` display metadata and the archive conflict check (`ListActiveBookingConflicts`, confirmed/approved/picked_up) are unchanged.

Availability is always **computed** from article condition + booking data - never stored as a column. This means the same article can be "available now, reserved next week, available again in August".

Delayed items keep the booking open and the article unavailable. The booker remains responsible until the item is returned.

### Issue Reports

**UPDATE**: Issues are now first-class entities. See [issues-revamp.md](issues-revamp.md) for the full design.

Any authenticated user can report an issue on any article. Issues are stored as `issue_reports` rows with their own lifecycle (`open`, `in_progress`, `resolved`, `archived`), severity (`usable`, `unusable`, `missing`), linked articles, assignees, and event history (comments, status changes).

Article status (`reported_usable`, `reported_unusable`, `reported_missing`) is derived from open issues: the worst-severity open issue on an article determines its status. When all issues resolve, the article returns to `ok`.

Issue reporting is available everywhere via a `ReportIssueSheet` slide-up component: browse page, article detail, and booking return checklist. Each issue has its own URL at `/issues/[id]`. The issues list at `/issues` shows "Mina ärenden" and (for managers) "Övriga ärenden".

Booking return flow: selecting a broken/missing return status opens `ReportIssueSheet` pre-filled with severity and `booking_id`. The issue creation and return status update are separate API calls; the return call no longer sets article status directly.

### Users

Users authenticate via ScoutID (OIDC/Keycloak). The OIDC token contains name, email, group memberships, and roles.

We do need a lightweight user table to store:
- Keycloak member ID - primary key (text, e.g. `"3000924"`)
- Cached name/email (from token, updated on login)
- Notification preferences (email vs Google Chat)
- Personal packages

Users are upserted on login from token claims. No registration flow.

### Notifications

Used for:
- Approval requests → equipment managers
- Booking confirmations → borrower
- Overdue reminders → borrower + equipment managers
- Issue report notifications → equipment managers

Channels:
- Email
- Google Chat (messages to shared spaces)

Google Chat notifications are configured per scout unit - each unit has a Chat space where booking notifications are sent. Admin notifications (approvals, issue reports) go to a dedicated admin Chat space with all equipment managers. Spaces are configured as webhook URLs per group.

Per-user preference for which channel. Start with whichever is easiest to implement (likely email), add the other in v1.1.

**UPDATE (2027-01)**: each team or role has a shared channel made of a group email address and/or a Google Chat space (linked by space, through a service account, not a webhook). People with a role in the team and equipment managers configure it with the same settings panel, on the team page and in Kårinställningar. See [notifications.md](notifications.md).

### Multi-tenancy

Every table has a `group_id` column. Every query filters on it. The active tenant is derived from the OIDC token's `memberships` claim; a tenant is a Scoutnet group or another organisation type (currently groups and districts are provisioned). Non-group tenants use a prefixed key such as `district:111`.

For v1, there is one group (Mälarscouterna). The data model supports multiple groups and other organisation types from day one so we don't have to retrofit it.

What's deferred:
- Allowing member groups to book a district's equipment (needs a local district → groups link; ScoutID has no hierarchy claim)
- Group onboarding UI (signup currently sends an email and provisioning is manual)
- Per-group OIDC configuration
- Cross-group anything

## Tech Stack

| Component | Choice | Rationale |
|---|---|---|
| Backend | Go (Chi + pgx + sqlc) | API-first, single binary, minimal dependencies, long-term stable |
| Frontend | SvelteKit | Lightweight, SSR + client hydration, responsive, good mobile feel |
| UI components | @scouterna/ui-webc (Stencil web components) | Scouting design system, works natively in SvelteKit as custom elements |
| Design tokens | @scouterna/tailwind-theme + @scouterna/design-tokens | Consistent styling |
| Database | PostgreSQL | Relational model, date range queries for availability |
| DB queries | sqlc | Type-safe Go from SQL, no ORM magic |
| DB migrations | goose v3 | SQL file based, single-file up/down format |
| Auth | Auth.js (@auth/sveltekit) with Keycloak provider, JWT verification in Go | SvelteKit handles OIDC flow, Go API validates tokens |
| Image storage | Local Docker volume | Simple, sufficient for scale |
| Deployment | Docker Compose (Go API + SvelteKit + Postgres) | Behind existing reverse proxy on VPS |

### Architecture

```
┌───────────┐     ┌────────────────────┐     ┌──────────────────┐
│ ScoutID   │     │    SvelteKit       │     │    Go API        │
│ Keycloak  │◄───►│                    │────►│    (Chi)         │
│  (OIDC)   │     │  - @scouterna/     │     │                  │
└───────────┘     │    ui-webc         │     │  - /api/v1/*     │
                  │  - responsive      │     │  - JWT verify    │
                  │  - mobile-first    │     │  - group_id      │
                  └────────────────────┘     │    scoping       │
                                             │            │     │
                                             │  ┌─────────┴──┐  │
                                             │  │ PostgreSQL  │  │
                                             │  └────────────┘  │
                                             │  ┌────────────┐  │
                                             │  │ images/    │  │
                                             │  │ (volume)   │  │
                                             │  └────────────┘  │
                                             └──────────────────┘
```

The reverse proxy only forwards to the SvelteKit container (port 3000). SvelteKit proxies `/api/*` requests internally to the Go API via the Docker network. The Go API port (8080) is bound to localhost only - never exposed to the network.

### OIDC flow

1. User visits SvelteKit app
2. SvelteKit server-side checks for session; if none, redirects to ScoutID Keycloak
3. Keycloak authenticates, redirects back with code
4. SvelteKit exchanges code for tokens, stores in httpOnly cookie
5. On API calls, SvelteKit passes the access token to Go API
6. Go API validates JWT using Keycloak's JWKS endpoint, extracts claims (member_id, name, email, memberships) and resolves the active group
7. Go API upserts user record (member_id + cached profile) and scopes all queries to the user's group. If the group doesn't exist in the database, returns 403 with `group_not_found` - the frontend shows a friendly message instead of crashing.

### Image Handling

Product images are stored per product type per location (`commercial_name + location_id`). All physical articles of the same type at the same location share one image. Equipment managers upload images.

Issue report images are separate - attached to article events, documenting specific damage. Any user can upload these when reporting an issue.

**Upload and conversion:**
- Accept JPEG, PNG, HEIC up to 25MB raw
- Convert server-side to WebP using libvips (handles all input formats, EXIF rotation, metadata stripping)
- Strip all EXIF data (privacy: GPS, device info). No EXIF fields are preserved - the DB already captures who uploaded, when, and in what context
- Up to three variants per image:
  - Source: 2560px longest edge (2048px for square), WebP quality 85 (~0.4–1MB) - for detail views
  - Thumbnail: 400px height (width varies by format), WebP quality 75 (~25–50KB) - for lists
  - Square: 512×512 blurred-cover WebP, quality 75 - for square cards; omitted for square-format images, which reuse the thumbnail
- Stored on disk as `{uuid}.webp` / `{uuid}_thumb.webp` / `{uuid}_square.webp` in a Docker volume
- Referenced by UUID in the database

**Product images** enforce a 4:3 landscape crop via a client-side crop UI (e.g. cropperjs) before upload. This ensures consistent card/list layouts.

**Issue report images** have no crop requirement - users upload as-is, server converts and resizes.

**Storage estimate:** At 5,000 articles per group × 100 groups, product images are shared per type so actual count is much lower. ~500GB worst case, realistically far less.

## User Flows

### Leader: Book equipment

1. Browse articles by category, search by name, or select a package. Filter and sort by category and location.
2. See availability for desired dates
3. Add to cart, adjust quantities
4. Set "used by" - a unit (e.g. "Yggdrasil"), external person, or leave empty for personal
5. Submit booking
6. If approval needed → wait for equipment manager
7. Receive confirmation (email or Google Chat)

**UPDATE**: The booking flow now uses a cart-based approach. From the dashboard, click "Boka utrustning" to create a draft booking (set dates, team, notes). The draft is stored server-side; localStorage tracks which draft is the "active" cart. Browse then shows availability for the cart's date range, with inline +/- controls per group. A floating cart (FAB, bottom-right) provides a compact view of cart contents and a direct "Skicka" action. Full cart management is at `/book?id={id}`. Multiple drafts can exist; tapping one on the dashboard activates it. Submitting or cancelling clears the active cart. See [ux-revamp.md](ux-revamp.md).

### Leader: Pick up equipment

Any leader with access to the booking (creator, or unit member if unit booking) can do pickup.

1. Open confirmed booking; "Starta utlämning" transitions it to `picked_up` (changed, see the 2026-12-26 update below)
2. Booking overview shows item pickup progress and two action buttons: "Fortsätt utlämning" and "Påbörja återlämning"
3. In pickup mode: checklist of reserved articles grouped by status category (ok, reported_usable, reported_unusable)
4. Quantity-tracked groups show partial state ("X / N st hämtade") as soon as any item is picked up
5. Individually tracked items: tick off, swap for another available one, or report an issue via "Felanmäl"
6. Quantity groups with reported_usable items show issue detail; "Hämtad ändå" or "Ta bort från bokning"
7. "Lägg till utrustning" floating button opens `AddItemSheet` to add items mid-pickup
8. "Tillbaka" returns to booking overview; partial progress is preserved

**UPDATE**: Booking stays `picked_up` once entered - undoing all pickups no longer reverts to confirmed. Editing a `picked_up` booking is blocked; add items instead via `AddItemSheet`.

**UPDATE (2026-11-22)**: A leader who cannot collect every item can press "Avsluta utlämning" (Finish pickup). `POST /bookings/{id}/finish-pickup` marks the remaining items `not_picked_up`: their reservation is released so other bookings can use them, and they are hidden from the return checklist. Collected items keep the normal return flow. The booking's database status stays `picked_up`; the UI label is derived from item progress, so a fully finished pickup shows "Uthämtad" and a partial one shows "Utlämning pågår". No new booking status was introduced.

**UPDATE (2026-12-26)**: Step 1 was accomplished per spec and then changed, and the previous UPDATE about staying `picked_up` no longer applies. "Öppna utlämningslistan" only opens the list. A booking is `picked_up` exactly while something is collected:

- The first ticked (or swapped-in) item moves a `confirmed` or `approved` booking to `picked_up` and logs `pickup_started` with the previous status in `metadata.from`.
- Unticking the last collected item restores that status and removes the log entry. Items released by "Avsluta utlämning" are reserved again if their article is still free, and removed otherwise.
- Item changes from the pickup list before the first tick (`during_pickup=true`) do not reopen the booking unless an added article needs approval, in which case it goes back to `draft` like any other edit.
- A `picked_up` booking takes only equipment that needs no approval, whether added or applied from a package. A swap at pickup may also use a unit of the same product with no stricter approval level. Archiving an article (managers only) still moves a booking to an equivalent unit.
- "Påbörja återlämning" is shown only when something is collected.
- `POST /bookings/{id}/pickup` remains for API compatibility and changes nothing.

#### Closing a booking afterwards

Bookings whose pickup was never recorded would otherwise stay open. Nothing closes automatically.

- **When**: a `confirmed` or `approved` booking past its end date (Europe/Stockholm), or a `picked_up` booking with nothing collected. Anyone who can do pickup and return for it, managers included.
- **Access**: "picked up and returned" follows pickup and return, edit shares included. "Never picked up" cancels the booking, so it follows cancel: the owner, the primary team and managers.
- **Outcomes** (`POST /bookings/{id}/close`): nothing was ever picked up (`cancelled`), or it was picked up and returned without being recorded (`returned`, all items `returned_ok`). The thread records who closed it and that it was registered afterwards. No pickup or return article history is written, since its dates would be invented.
- **Broken or missing**: the dialog points to the return list instead, which marks everything collected (`POST /bookings/{id}/collect-all`) and continues with the ordinary return checklist.
- **Follow-up**: the dashboard lists ended `confirmed` and `approved` bookings with their owners under "Inte avslutade" for managers. A reminder notification is in the backlog.

The pickup list also has "Markera allt som hämtat", using the same `collect-all` endpoint.

### Leader: Return equipment

Any leader with access to the booking can do (partial) returns. Different leaders can return different items at different times.

1. Open active (picked up) booking - overview shows pickup progress
2. Enter return mode via "Påbörja återlämning"
3. Per-article return checklist
4. For each article, set return status: OK / Delayed / Broken / Missing
5. Broken/Missing confirms the status then opens `ReportIssueSheet` to create an issue report
6. Delayed sets an expected return date, booking stays open
7. Confirm return (partial returns keep booking open); "Tillbaka" exits to booking overview

**UPDATE**: `lost` return status removed; replaced by `missing` severity on issue reports. Broken/Missing no longer auto-sets article status - caller creates an issue via `POST /api/v0/issues`.

### Equipment manager: Inventory

1. Dashboard: article counts per location, per status
2. CRUD articles (single + bulk)
3. Move articles between locations
4. Change article status
5. Manage categories and locations
6. Create/edit org-wide packages

### Equipment manager: Issues

1. Queue of open issue reports
2. View details, update status, add resolution notes
3. Mark resolved (updates article status)

### Equipment manager: Approvals

1. Queue of bookings awaiting approval
2. View booking details
3. Approve or reject with optional message

## Data Model (key tables)

All tables have `group_id` (text, FK → groups). Omitted below for brevity.

### groups
| Column | Type | Notes |
|---|---|---|
| id | text | PK, tenant key: the Scoutnet group number for groups ("766"), or `<type>:<scoutnet_id>` for other organisations ("district:111") |
| name | text | e.g. "Mälarscouterna" |
| org_type | text | `group`, `district`, `region`, `organisation`, `corps`, `network`, `project` |
| scoutnet_id | text | Entity ID in that type's Scoutnet namespace; equals `id` for groups |
| created_at | timestamptz | |

### users
| Column | Type | Notes |
|---|---|---|
| id | text | PK, Keycloak member ID (e.g. "3000924") |
| name | text | From token, updated on login |
| email | text | From token |
| language | text | Nullable, user language preference (sv/en) |
| max_access_level | text | Denormalized highest access level across all teams, updated on login |
| team_ids | uuid[] | All teams the user belongs to, updated on login |
| role_team_ids | uuid[] | The subset of `team_ids` where the user holds a role; used for team settings and notifications |
| notification_prefs | jsonb | Per-user notification preference overrides (falls back to group defaults, then system defaults) |
| created_at / updated_at | timestamptz | |

### locations
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| name | text | |
| sort_order | int | |

### categories
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| name | text | e.g. "Tält" |
| parent_id | uuid | Nullable, FK → categories (subcategories) |
| sort_order | int | |

### articles
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| commercial_name | text | Product type (e.g. "Sibley") - what users browse and book by |
| common_name | text | Individual item name (e.g. "Sibley 1") - for physical identification |
| category_id | uuid | FK → categories |
| location_id | uuid | FK → locations |
| status | text | Condition enum: ok, reported_usable, incoming, reported_unusable, reported_missing, under_repair, archived |
| individually_tracked | boolean | |
| approval_level | text | none, low, high - controls booking approval flow |
| image_ids | text[] | Ordered list of image UUIDs from the `product_images` table; shared per commercial_name + location_id |
| description | text | |
| instructions | text | |
| purchase_date | date | Nullable |
| purchase_price | numeric | Nullable |
| place | text | Free text, where within location |
| manager_notes | text | Private notes, only visible to equipment managers |
| expected_available_date | date | Nullable, for incoming/under_repair - when the article is expected to be usable |
| created_at / updated_at | timestamptz | |

### packages / package_items

First version implemented (migration `00032`); design in [packages.md](packages.md). `packages.scope`/`owner_id` were dropped - all packages are group-wide.

**packages**

| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| group_id | text | FK → groups |
| name | text | |
| description | text | Default `''` |
| visibility | text | `view`, `book`, `trusted` or `manager` (default `book`); minimum access level that can see the package |
| archived | boolean | Default false; only archived packages can be deleted |
| tags | text[] | Free-text labels, default `{}`; max 10, 40 characters each, normalised (trimmed, whitespace collapsed, deduplicated case-insensitively within the package; spelling kept as typed) |
| image_id | uuid | Nullable cover: the package's own `product_images` row, `ON DELETE SET NULL` (see [images.md](images.md)) |
| created_by | text | Nullable; composite FK `(created_by, group_id)` → users |
| created_at / updated_at | timestamptz | |

**package_items**

| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| group_id | text | FK → groups |
| package_id | uuid | FK → packages, `ON DELETE CASCADE` |
| commercial_name | text | Product type name as availability groups it: the article's `commercial_name`, or its `common_name` when empty |
| location_id | uuid | FK → locations, `ON DELETE CASCADE` (a location can only be deleted when no article uses it, so its lines could never resolve) |
| quantity | int | `CHECK > 0`; the API caps it at 999 |

`UNIQUE (package_id, commercial_name, location_id)`. A line is stale when no non-archived article matches it; stale lines are kept and flagged. Lines follow product type renames and location moves (same transaction as the article update and the link move; also for `PUT /articles/bulk` location moves and CSV import updates, which decide once per distinct old key after all their updates): a line moves when no non-archived article remains under its old (name, location), merging into an existing target line by summing quantities capped at 999. When the copies of one old key end up in several places, the line stays where it is. `group_settings.package_manage_role` (`book`/`trusted`/`manager`, default `trusted`) is the minimum access level to create, edit and delete packages. Applying a package to a booking (`POST /bookings/{id}/apply-package`) goes through the same add-items code path as `POST /bookings/{id}/items`, under a per-group advisory lock; on a `picked_up` booking it skips articles needing approval (`requires_approval`).

A package can also be created from a booking the caller may view (`from_booking_id` on `POST /packages`), grouping its items by product type and location.

A booking can be compared with a package (`GET /bookings/{id}/compare-package`) and topped up with what it is short of (`apply-package` with `missing_only`).

**package_events** (migration `00036`) - append-only edit history of a package: `group_id`, `package_id` (FK, `ON DELETE CASCADE`, so the history goes with the package), `user_id`, `event_type` (`created`, `renamed`, `item_added`, `item_removed`, `item_quantity_changed`, `visibility_changed`, `archived`, `unarchived`), `detail` (jsonb), `created_at`. Written in the same transaction as the change. Read by those who manage packages (`GET /packages/{id}/events`) and shown collapsibly in the package edit form.

### units
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| name | text | e.g. "Yggdrasil", unique per group + type |
| type | text | `troop` or `role` |
| access_level | text | `view`, `book`, `trusted`, `manager` - default `book` |
| members_can_book | boolean | Troops only: members without a role may book - default `false` |
| gchat_webhook_url | text | Nullable, for team notifications |
| created_at | timestamptz | |

**UPDATE (2027-01)**: `gchat_webhook_url` was replaced by `gchat_space_id`. The table also has `notification_email`, `notification_prefs`, `gruppkanal_channels`, and `notification_email_changed_at` / `gchat_space_changed_at` (nullable, migration `00039`): when the address or space last changed, so that a delivery failure for the previous one is not shown.

**Note**: Table is named `teams` in the database. The `type` column distinguishes troops (from `troop:*` OIDC claims) from roles (from `group:*` claims). Access level is configurable per team by equipment managers. See [access-levels.md](access-levels.md).

### bookings
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| created_by | text | FK → users |
| used_by_team_id | uuid | Nullable, FK → teams |
| used_by_external | text | Nullable, free text for external borrowers |
| used_by_external_contact | text | Nullable |
| status | text | draft, submitted, approved, rejected, confirmed, picked_up, returned, cancelled |
| start_date | date | |
| end_date | date | |
| title | text | Required non-empty on submit (API-enforced) |
| created_at / updated_at | timestamptz | |

### booking_items
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| booking_id | uuid | FK → bookings |
| article_id | uuid | FK → articles |
| pickup_status | text | Nullable: picked_up, swapped, not_picked_up |
| return_status | text | Nullable: returned_ok, delayed, reported_usable, reported_unusable, missing, pending |

### booking_shares
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| group_id | text | FK → groups |
| booking_id | uuid | FK → bookings, ON DELETE CASCADE |
| user_id | text | Nullable, composite FK → users(id, group_id) |
| team_id | uuid | Nullable, FK → teams, ON DELETE CASCADE |
| permission | text | `edit` or `view` |
| created_by | text | Composite FK → users(id, group_id) |
| created_at | timestamptz | |

Exactly one of `user_id`/`team_id` is set. Unique per (booking, user) and (booking, team). Team shares are resolved by `team_id` against the caller's token claims - never by name. See [booking-sharing.md](booking-sharing.md).

### article_events
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| article_id | uuid | FK → articles |
| actor_id | text | FK → users |
| event_type | text | status_change, issue_reported, issue_resolved, booked, unbooked, picked_up, returned, note, count_changed |
| description | text | Human-readable summary |
| metadata | jsonb | Structured data (old/new status, booking_id, issue_id, etc.) |
| created_at | timestamptz | |

### booking_events
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| booking_id | uuid | FK → bookings |
| actor_id | text | FK → users |
| event_type | text | submitted, approved, rejected, cancelled, note, items_changed, dates_changed, details_changed, auto_archived, swap, reopened, pickup_started, pickup_finished, return_marked, return_finished, copied, merged, shares_changed |
| message | text | Human-readable message (approval comment, leader explanation, etc.) |
| metadata | jsonb | Structured data (items added/removed, old/new dates, share changes, etc.) |
| created_at | timestamptz | |

`items_changed` (item add/remove) and `shares_changed` (share add/remove) merge a burst of same-actor actions within 10 minutes into one row, bumping `created_at` so it sorts as the latest activity. A different actor or intervening event starts a new row. `shares_changed` stores `{"changes": [...]}` in `metadata` (action, target type/name, permission for additions) and a rendered summary in `message`; it is shown to everyone with view access in the booking comment thread, with no notification sent. Opposite actions for the same target within the window collapse to their net effect (add then remove drops the target; remove then add keeps the latest permission), and an event left with no changes is deleted. Dates/details changes also appear in the thread.

Every booking-changing action is logged: create (as the pre-submission `items_changed` entry), cancel, date and title/team/external borrower changes, start and finish pickup, manual and automatic swaps, delayed/damaged/missing marks (`return_marked`, merged like `items_changed`), finish return, reopening a returned booking, copying and merging (both on both bookings). Deliberately not logged: ticking items picked up or returned OK, and reopening a rejected booking. Automatic swaps for delayed or broken items carry `metadata.system = true` and are shown as system actions, since `actor_id` is required.

A log with more than 8 entries is collapsed in the UI: the latest 5, every message a person typed (notes, and messages given on submit, approve or reject; `typed_message` from the events endpoint) and the latest rejection stay visible, and the rest sit behind a "Show all (N)" button (N is the total) that can collapse them again.

### product_images
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| group_id | text | FK → groups |
| file_id | uuid | UUID of the image files on disk (`{file_id}.webp`, `{file_id}_thumb.webp`, `{file_id}_square.webp`). Multiple rows can reference the same file_id (shared images). |
| title | text | |
| description | text | |
| format | text | `landscape`, `portrait`, `square` - determines pixel dimensions |
| shared | boolean | Whether the image is visible in the shared browser for other groups to reuse |
| attribution_mode | text | `first_name`, `full_name`, `custom` |
| attribution_name | text | Nullable, used when attribution_mode is `custom` |
| uploaded_by | text | FK → users |
| created_at | timestamptz | |

Images are stored on disk as `{file_id}.webp` (source), `{file_id}_thumb.webp` (thumbnail) and, for non-square formats, `{file_id}_square.webp` (512×512 square card variant) in a Docker volume. The `image_ids` column on articles (array of product_image UUIDs) is shared across all articles with the same `commercial_name + location_id`. Upload permission is controlled by `group_settings.image_upload_role`.

### group_settings
| Column | Type | Notes |
|---|---|---|
| group_id | text | PK, FK → groups |
| notification_email_from | text | Email from-address for this group |
| notification_from_name | text | Optional sender display name; empty falls back to `SMTP_DEFAULT_FROM_NAME` (default `Scoutrustning Notis`) |
| smtp_host | text | SMTP server hostname |
| smtp_port | integer | SMTP port (default 587) |
| smtp_tls | text | `starttls` or `tls` (implicit) |
| smtp_user | text | SMTP username |
| smtp_key_encrypted | bytea | Nullable, AES-256-GCM encrypted SMTP password |
| notification_defaults | jsonb | Per-group notification preference defaults (overrides system defaults for all users without personal prefs) |
| logo_file_id | uuid | Nullable. Files at `{IMAGE_DIR}/logos/{id}.webp` (web) and `.png` (email) |
| gchat_webhook_url | text | Google Chat webhook URL |
| default_approval_level | text | Default for new articles: none/low/high |
| default_language | text | Default language for the group (sv/en) |
| image_upload_role | text | Minimum access level to upload images (any/leader/trusted/manager) |
| draft_archive_days | integer | Days before an unsubmitted draft is auto-archived (default 3, 0 disables) |
| rejected_archive_days | integer | Days before a rejected booking is auto-archived (default 7, 0 disables) |
| personal_booking_role | text | Minimum access level that may create personal bookings (default book) |
| package_manage_role | text | Minimum access level (book/trusted/manager, default trusted) that may create, edit and delete equipment packages |
| base_url | text | Optional custom notification base URL; empty means use `APP_BASE_URL` |
| base_url_verified_at / base_url_checked_at | timestamptz | Verification state |
| base_url_last_error / base_url_failures | text / integer | Last error and consecutive failures |
| created_at / updated_at | timestamptz | |

**Note**: A system-wide SMTP fallback can be configured via `SMTP_DEFAULT_*` environment variables, including `SMTP_DEFAULT_FROM_NAME` (default `Scoutrustning Notis`). A group `smtp_host` overrides the system fallback even when no password is stored (IP-authenticated relays); username/password are optional. See [notifications.md](notifications.md).

**Custom domains**: `base_url` is managed by platform admins and used for notification links only after periodic verification. See [custom-domains.md](custom-domains.md).

**Contact surfaces**: `GET /group-settings/contacts` (any member) returns every manager-level team with its members nested - including teams with no shared address or no members - for the footer contact modal. Each team carries its shared `notification_email` (`""` when absent) and each member their personal notification email (falling back to login email). A member in several manager teams appears under each. Demo mode filters members to seeded personas but leaves the teams unfiltered. `ADMIN_EMAIL` is a deployment env var, not a group column: managers see it as `admin_email` in `GET /group-settings`, applicants see it via `GET /join/contact` (mapped members get `403` there), and it is never shown to regular members. `init-group --contact-email` seeds the manager team's shared address. Team membership checks for this list and for notification recipients use the GIN index on `users(team_ids)` (migration `00029`).

### notification_log
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| group_id | text | FK → groups |
| user_id | text | FK → users |
| event_type | text | e.g. `booking_confirmed`, `issue_created` |
| entity_id | uuid | booking_id or issue_id |
| channel | text | `email` |
| status | text | `sent`, `failed`, `skipped` |
| error | text | Nullable, error message if failed |
| created_at | timestamptz | |

Deduplication table for scheduled notification jobs - prevents sending the same notification twice (e.g. overdue reminders).

**UPDATE (2027-01)**: every send is logged, with `user_id` `broadcast:<teamID>` or `gchat:<teamID>` for a team's shared email or chat space (channel `email` / `gchat`). The latest `sent` or `failed` row per team and channel drives the failure mark in the managers' team list (`GET /teams/overview`), served by an index on `(group_id, user_id, channel, created_at DESC)`.

### issue_reports
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| group_id | text | FK → groups |
| title | text | Auto-generated from article name + severity |
| description | text | |
| severity | text | usable, unusable, missing |
| status | text | open, in_progress, resolved, archived |
| reporter_id | text | FK → users |
| booking_id | uuid | Nullable, FK → bookings (set when reported via booking flow) |
| created_at / updated_at | timestamptz | |

### issue_articles
| Column | Type | Notes |
|---|---|---|
| issue_id | uuid | FK → issue_reports |
| article_id | uuid | FK → articles |
| group_id | text | FK → groups |

### issue_assignees
| Column | Type | Notes |
|---|---|---|
| issue_id | uuid | FK → issue_reports |
| user_id | text | FK → users |
| group_id | text | FK → groups |
| assigned_at | timestamptz | |

### issue_events
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| issue_id | uuid | FK → issue_reports |
| group_id | text | FK → groups |
| actor_id | text | FK → users |
| event_type | text | comment, status_change, assignment, article_added, article_removed |
| description | text | |
| metadata | jsonb | { image_ids?, new_status?, user_id? } |
| created_at | timestamptz | |

### audit_log
| Column | Type | Notes |
|---|---|---|
| id | uuid | PK |
| user_id | text | FK → users |
| action | text | e.g. 'booking.created', 'article.status_changed' |
| entity_type | text | e.g. 'booking', 'article' |
| entity_id | uuid | |
| details | jsonb | What changed |
| created_at | timestamptz | |

## Testing Strategy

Testing focuses on verifying that functionality works end-to-end, not on unit-testing individual functions.

### API integration tests (Go)

The primary test suite. Each test starts a real Postgres instance (via testcontainers-go), runs migrations, and exercises the API through HTTP requests.

Tests are organized as scenario tests - each tells a story and verifies outcomes through the API only (no peeking into the database to assert).

Each test uses a helper that starts a real Postgres (testcontainers-go), runs migrations, seeds test data, and provides an HTTP client with a fake JWT for a given role/unit. No mocks except for external services (notifications).

```go
func TestBookingFlow(t *testing.T) {
    env := setupTestEnv(t) // starts postgres, runs migrations, seeds data
    leader := env.ClientAs("leader", "yggdrasil")
    
    // ... test the full flow via HTTP calls to the API
}
```

#### Critical test scenarios

**Availability (highest risk - bugs here cause double-bookings):**
- `TestAvailability_NoDoubleBooking` - leader A books 3 tents for June 5-8, leader B books same type for June 7-10, only remaining tents are offered, leader B gets different articles assigned
- `TestAvailability_DelayedBlocksBooking` - article returned as delayed, another leader can't book that article until it's actually returned
- `TestAvailability_ReturnedArticleBecomesAvailable` - after full return, articles are bookable again

**Booking lifecycle:**
- `TestBookingFlow_FullLifecycle` - create → submit → confirm → pickup (tick all) → return (all OK), article statuses correct at each step
- `TestBookingFlow_PartialReturn` - pick up 5 items, leader A returns 3 (OK, delayed, broken), booking still open with 2 pending, leader B (same unit) returns rest, booking auto-completes
- `TestBookingFlow_SwapDuringPickup` - confirmed with article X assigned, swap for Y during pickup, X available again, Y loaned

**Approval:**
- `TestApproval_LeaderNeedsApproval` - leader books restricted item → submitted (not auto-confirmed) → manager approves → confirmed
- `TestApproval_ProjectLeaderSkipsApproval` - project leader books restricted item → auto-confirmed
- **UPDATE**: Renamed to `TestApprovalFlow` with subtests for each access level × approval level combination. Tests now book for specific teams to verify per-team approval logic. `high` always needs approval including managers.

**Access control (security):**
- `TestAccess_UnitBookingVisibility` - Yggdrasil leader creates unit booking, other Yggdrasil leader can manage it, Ornéerna leader cannot see it, equipment manager can see it
- **UPDATE**: Renamed to `TestAccess_TeamBookingVisibility`. Added `TestAccess_ViewOnlyRestrictions` for view-level users (can browse/report, cannot book/create/manage).
- `TestAccess_RoleEnforcement` - leader gets 403 on article CRUD and approval endpoints
- `TestMultiTenancy_GroupIsolation` - articles/bookings/issues in group A invisible to group B users

### SSR smoke tests (smoke-test.sh)

A lightweight script that curls every page through SvelteKit (port 3000) and asserts no 500 errors. Catches SSR crashes from uninitialized state, broken load functions, and template errors during server-side rendering - bugs that are silent on client-side navigation but break on page reload.

Runs against the live `docker compose` stack after seeding. Tests both leader and manager personas, fetches real IDs from the API for dynamic routes (`/bookings/{id}`, `/articles/{id}`), and verifies access control redirects (manager-only pages return 302 for leaders).

```bash
# Requires docker compose up + ./dev-seed.sh first
bash smoke-test.sh
```

In CI, runs after `docker compose up` + seed, alongside the Go integration tests.

### Frontend E2E tests (Playwright)

A smaller suite that verifies critical user journeys through the actual UI:
- Login → browse → book → see confirmation
- Pickup checklist → tick items → swap one → confirm
- Return checklist → mark items → partial return
- Equipment manager: create article, handle issue report

Runs against the full stack (Go API + SvelteKit + Postgres) in Docker Compose. Uses a test Keycloak realm with preconfigured users.

### Dev and demo modes

Three environment modes control behavior, all via `.env` (generated by `gen-env.sh`):

- **Dev** (`DEV_MODE=true`, `DEMO_MODE=false`): Hot reload (air + Vite HMR), persona switcher, auto-fallback to default persona (no login required), Postgres exposed on host.
- **Demo** (`DEV_MODE=true`, `DEMO_MODE=true`): Production builds, OIDC login required (ScoutID), persona switcher available after login, demo banner shown, Postgres not exposed.
- **Production** (`DEV_MODE=false`, `DEMO_MODE=false`): Production builds, OIDC login required, no persona switcher, no demo banner.

The persona switcher is a floating panel that lets developers (or demo users after login) switch between preconfigured personas without re-authenticating:

- **Leader (Yggdrasil)** - standard leader, member of unit "Yggdrasil"
- **Leader (Ornéerna)** - leader in a different unit, to test unit-scoped booking access
- **Project leader** - can book anything without approval
- **Equipment manager** - full admin access
- **Leader + Equipment manager** - combined roles

The switcher works by setting a `dev-persona` cookie. SvelteKit server hooks read the cookie and set the `X-Dev-Role-Override` header before proxying to the Go API. The Go API replaces JWT claims with the preconfigured persona. This header is stripped from incoming browser requests by the proxy - users cannot forge it. In production, the header is ignored entirely.

In dev mode, if no persona cookie is set and no OIDC session exists, the app auto-falls back to the default persona (no login required). In demo mode, OIDC login is required first - no auto-fallback.

The personas and their claims are defined in `dev-personas.json`, used by SvelteKit, the Go API, and test helpers.

### What we don't do

- No unit tests for handlers, database queries, or utility functions unless they contain complex logic worth testing in isolation (e.g. availability calculation, article assignment algorithm).
- No mocking the database. Tests use real Postgres.
- No snapshot tests for UI components (we use @scouterna/ui-webc which is tested upstream).

### CI

All API integration tests run on every push. SSR smoke tests run after `docker compose up` + seed in CI. Playwright E2E tests run on PRs to main.

## Versioning and Releases

### Semantic versioning

The project uses [Semantic Versioning](https://semver.org/). The API and frontend are versioned together as a single product - one version number, one release.

- **Major** - breaking API changes (removed/renamed endpoints, changed response shapes)
- **Minor** - new features (new endpoints, new UI flows)
- **Patch** - bug fixes, styling, performance

### API versioning

The API is served under `/api/v1/*`. The version in the URL is the API contract version, not the release version.

- `/api/v1/*` is the current API for the v1.0 release
- Future breaking changes introduce `/api/v2/*` with a deprecation period for v1
- Non-breaking additions (new fields, new endpoints) are added to the current version

### Release flow

Releases are managed by [Release Please](https://github.com/googleapis/release-please) with Conventional Commits.

1. All commits to `main` follow [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, etc.)
2. Release Please maintains a release PR that accumulates changes and bumps the version accordingly
3. When the release PR is merged:
   - A Git tag is created (e.g. `v1.3.0`)
   - A GitHub release is created with auto-generated changelog
   - CI builds Docker images tagged with the version and `latest`
   - Images are pushed to the container registry
4. Deployment to the VPS is triggered manually or by a webhook (pull new images, `docker compose up -d`)

### Branch strategy

- `main` - always deployable, protected
- Feature branches → PR → squash merge to `main`
- No develop branch, no release branches

### Docker image tags

- `ghcr.io/malarscouterna/scoutrustning-api:v1.3.0` / `:v1` / `:latest`
- `ghcr.io/malarscouterna/scoutrustning-web:v1.3.0` / `:v1` / `:latest`
- Deployments generated by `gen-env.sh` pin the major tag (`:v1`), so they get 1.x fixes and features but never a future breaking `v2` through `:latest`.

### Running in containers

- The API logs through `internal/logging`, which masks email addresses everywhere (`a***@example.com`). Log a member or team ID to identify someone.
- `DEMO_MODE` must be set on **both** web and the API. The API uses it to suppress notifications and lock credentials, contact details, logos and account removal; the settings page shows the same fields as locked (`DemoLock.svelte`).
- `GET /healthz` on web and `GET /api/health` on the API are the health checks. Neither depends on another service.
- `GET /metrics` on the API serves Prometheus metrics. It is not reachable through web.
- Both servers shut down cleanly on `SIGTERM`.
- The API applies migrations on startup. `/bin/server migrate` only applies them and exits, non-zero on failure.
- The web image contains the user guide, GDPR page and Google Chat guide.
- The move to the Scouterna Kubernetes cluster is described in [cluster-migration.md](cluster-migration.md).

### Seed data

The first migration includes a minimal default dataset: one group (Mälarscouterna), the initial locations (Kammaren, Östergården, Ladan, Kallförrådet, Hajkförrådet, Magasinet, Verkstan), and a single default category (Övrigt). Additional categories are auto-created during CSV import from the tags column. Everything is editable through the admin UI once real users are in the system.

### CI/CD

The repository is on GitHub. CI is done by GitHub Actions:
- On push: run Go integration tests, lint
- On PR to main: run full test suite including Playwright E2E
- On release (Release Please merge): GitHub Actions builds Docker images, tags with version + `latest`, pushes to GitHub Container Registry
- Deployment: manual trigger - pull new images on VPS, `docker compose up -d`

## Implementation Plan

### Phase 1 - Core booking loop

Each step produces a working, testable increment with both API and frontend. Steps 1–2 are the foundation, steps 3–6 are the booking loop, steps 7–8 round out Phase 1.

#### Step 1: API foundation ✅
- JWT auth middleware (validate token, extract claims, upsert user)
- Dev mode override (`X-Dev-Role-Override` header using dev-personas.json)
- sqlc config + first queries
- Error response helpers
- Test harness (testcontainers-go, fake JWT helper, HTTP client per role)

#### Step 2: Article CRUD + CSV import (equipment manager) ✅
- API: Create, read, update, delete articles. List with filtering (category, location, status, search).
- API: Location and category CRUD
- API: CSV import endpoint
- Integration tests: manager can CRUD, leader gets 403, CSV import creates correct articles
- **UPDATE**: CSV import now supports `count` column for quantity-tracked items and `requires_approval` column (none/low/high) for approval levels. See accomplished.md for details.

CSV column mapping:
| CSV column | DB field | Notes |
|---|---|---|
| titelgrupp | commercial_name | Product type (e.g. "Sibley", "Stormkök") |
| title | common_name | Individual item name (e.g. "Sibley 1") |
| description | description | |
| location | location_id | Resolved by name, "Karsvik" items use plats column |
| plats | location_id | Sub-location for Karsvik items (Ladan, Östergården, Kallförrådet) |
| rum + lage | place | Combined as free text |
| tags | category_id | Auto-created if not exists, normalized to title case |

#### Step 3: Article browsing (all users) ✅
- API: Public article list/search (read-only, scoped to group)
- Frontend: Browse page with category/location filters, search, grouped by product + location
- **UPDATE (2026-11-27)**: The browse page now has URL-backed filters for multi-select category/location/status, approval level and availability, plus an inventory date picker. Views can be grouped by category/location or flat, sorted by name/category/location/approval, and shown as a list or image grid. Managers keep the archived toggle and bulk actions. Print and CSV export use the current filter state. While a booking is active, availability follows the booking's dates and the approval filter defaults to items pre-approved for that team. Article list endpoints accept `category_ids`/`location_ids`, and `with_availability=true` returns `is_available_on`, which treats draft and submitted reservations as blocking.

#### Step 4: Booking - create & submit ✅
- API: Create draft booking, add/remove items, set used-by (unit/external/personal), submit
- Availability calculation (check status + overlapping bookings)
- Article assignment on confirm (pick specific articles from available pool)
- Frontend: Availability view, cart UI, date picker, booking list, booking detail, cancel, copy
- Integration tests: availability, no double-booking

#### Step 5: Booking - pickup checklist ✅
- API: Transition to picked_up, per-item pickup status, swap articles
- Frontend: Checklist view showing assigned articles + locations, tick off, swap
- Integration tests: pickup flow, swap during pickup

#### Step 6: Booking - return checklist ✅
- API: Per-item return status (OK/delayed/broken/lost), partial returns, explicit complete
- Delayed: item stays on loan, booking stays open, article remains unavailable for overlapping bookings
- Broken/lost: auto-create issue report, update article status
- Frontend: Return checklist with status options per item
- Integration tests: partial return, delayed blocks availability, broken creates issue

#### Step 7: Issue reporting (API ✅, frontend ✅)
- API: Create issue report (any user), list/resolve (manager), article event history ✅
- `article_events` table for per-article audit trail ✅
- Integration tests ✅
- Frontend: Report issue from article view, manager issue queue, article event history ✅
- Frontend: Role-aware issues page (leaders see read-only, managers get status controls) ✅
- **UPDATE**: Issues are now first-class entities in `issue_reports`, `issue_articles`, `issue_assignees`, `issue_events` tables (migration 00002). Article status is derived from open issues. `ReportIssueSheet` is the unified reporting entry point across all pages. `/issues/[id]` detail page with comments and status management. See [issues-revamp.md](issues-revamp.md).

#### Step 8: Access control & multi-tenancy tests ✅
- Dev persona switcher (cookie-based, floating panel, clean path to real OIDC)
- Identity architecture: `User` type, `data.user` from layout, hooks proxy injects auth
- Unit-scoped booking visibility (Yggdrasil leader sees it, Ornéerna doesn't)
- Unit membership enforcement on booking creation (leaders can only book for own units)
- Projects as a unit type (`units.type = 'project'`), project leaders book for own projects
- **UPDATE**: Replaced with per-team access levels. `teams` table with `type` (`troop`/`role`) and `access_level` (view/book/trusted/manager). See [access-levels.md](docs/implementation/access-levels.md).
- Equipment managers see all bookings
- Role enforcement across all endpoints (leader gets 403 on manager endpoints)
- Article status role restrictions (leaders can report, managers can set any status)
- Group isolation test (two groups can't see each other's data)
- Pickup/return/swap event logging with acting user
- 10s polling on booking detail during active statuses for concurrent editing
- Integration tests: 6 test suites, 23 subtests

### Phase 2 - Approval + manager tools

#### Step 1: Approval flow ✅
- Three-level approval model: `none` (free), `low` (project leaders auto-approve), `high` (always needs manager approval)
- **UPDATE**: Approval is now per-team access level. `low` auto-confirms for `trusted`+ teams. `high` always needs approval (including managers). See [access-levels.md](docs/implementation/access-levels.md).
- Force-approval option: leaders can request manager review even on freely bookable items
- Booking events table for approval conversation history (submit/reject with message/resubmit/approve)
- API: `POST /bookings/{id}/approve` and `POST /bookings/{id}/reject` (manager only, with message)
- API: `GET /bookings?status=submitted` for manager approval queue
- Rejection reverts booking to draft so leader can edit and resubmit
- CSV import reads `requires_approval` column (none/low/high/true/false), defaults to `none`
- Frontend: Manager approval queue tab on bookings list with count badge
- Frontend: Approve/reject buttons with message field on booking detail
- Frontend: Leader sees approval/rejection message on booking detail
- Integration tests: 9 subtests covering all approval level × role combinations
- **UPDATE**: Originally planned as simple boolean `requires_approval`. Evolved to three-level model with booking events for conversation history. See [article-status-refactor.md](docs/implementation/article-status-refactor.md) for the status changes that accompanied this.

#### Step 2: Equipment manager - inventory management ✅ (mostly done)
See [inventory-management.md](docs/implementation/inventory-management.md) for full design doc.
- Browse page "Hanteringsläge" toggle (session state) for inline manager controls: bulk actions, edit links, checkboxes per group/article ✅
  - **UPDATE (2026-12):** "Hanteringsläge" is now a third view option beside list/grid (`?view=manage`, list-based, managers only) instead of session state, and "Visa arkiverade" lives in the collapsible filter panel.
- Bulk actions toolbar: status change, location move, archive with conflict detection + auto-replacement in active bookings, comment input for events ✅
- Article create/edit forms at `/articles/*` (manager-guarded), article detail page at `/articles/[id]` (all users) ✅
- `manager_notes` field on articles - private notes only visible to equipment managers, amber-highlighted in UI ✅
- Quantity tracked group edit: count field, create/archive records, single `count_changed` article event, per-physical-item list with status/purchase info ✅
- Shared field propagation: saving an individually tracked article propagates description, instructions, manager_notes, category_id to siblings (approval_level and location are per-item) ✅
- Article detail page: quantity tracked status summary, aggregated purchase info, collapsed group events, comment input ✅
- Settings as "Gruppinställningar" tab on profile page (`/profile`): locations, categories, CSV import, group settings ✅
  - **UPDATE**: route renamed `/profile` → `/settings` (same page, same three tabs) - "profile" undersold what's actually a settings page for managers.
  - **UPDATE (2027-01)**: the tabs are now real routes. `/settings` redirects to `/settings/profile`; `/settings/team` (own teams, selected with `?team=<id>`), `/settings/kit` (package managers) and, for managers, `/settings/group` (general), `/settings/group/teams`, `/settings/group/equipment` (locations, categories, CSV import/export, broken links) and `/settings/group/notifications`. Each page loads only its own data and checks access on the server.
  - **UPDATE (2027-01)**: `/settings/group/teams` is a searchable list grouped by access level, showing each team's shared channels and their state. A team opens in a dialog over the list (`?team=<id>`) with its settings and members. See `GET /teams/overview` and `GET /teams/{id}/members` in [API.md](../API.md).
- `group_settings` table with explicit columns: notification_email_from, smtp_key_encrypted (AES-256-GCM, key in `.env`), gchat_webhook_url, default_approval_level ✅
- Location/category deletion blocked if articles reference them (409 with count) ✅
- CSV import reads `instructions` and `manager_notes` columns ✅
- Shared `$lib/labels.ts` → replaced with Paraglide message calls (see i18n Phase 3) ✅
- Integration tests: inventory management (6 subtests), browse manager mode (9 subtests) ✅

**UPDATE (2026-12-02)** - the three remaining Phase 2 items shipped:
- CSV round-trip: `GET /articles/export.csv` (server-side, canonical import columns including `individually_tracked`, quantity-tracked groups as one row with `count`, archived excluded) and a two-phase import (`POST /articles/import/preview`, then transactional `POST /articles/import/confirm`) with duplicate matching on `common_name + location` and per-row skip/update/create. The legacy one-shot import endpoint was removed. See [csv-roundtrip.md](csv-roundtrip.md).
- The browse-page CSV export remains an inventory/status report and is deliberately not import-compatible.
- Print-friendly pickup list on booking detail (`@media print`, grouped by location), plus a "Skriv ut" action.

#### Step 3: Image upload ✅
See [images.md](docs/implementation/images.md) for full design doc.
- Server-side image processing via govips: JPEG/PNG/WebP/HEIC input, EXIF strip, auto-rotate, client-side crop with selectable format (landscape 4:3, portrait 3:4, square 1:1), resize to source (1920px/q80) + thumbnail (300px height/q70) WebP variants ✅
- On-demand JPEG conversion for download (`?format=jpeg`) ✅
- Byte-level MIME detection including HEIC ftyp box and WebP RIFF header sniffing ✅
- Product image upload (configurable per group via `image_upload_role`), issue image upload (any user), serve with immutable caching, delete with ref-count cleanup ✅
- `image_ids` array on articles (replaces `image_path`), shared across all articles with same `commercial_name + location_id` ✅
- `product_images` table for per-image metadata (title, description, format, shared flag, attribution) ✅
- Shared image browser: managers can reuse images across article groups; cross-group shared browsing ✅
- Image metadata editing (title, description, attribution, shared flag) by uploader or manager ✅
- Docker: libvips in API image, `images` Docker volume for persistent storage ✅
- Frontend: `ImageCropDialog` (cropperjs with format switcher), `ImageUploadDialog`, `ImageViewer` (PhotoSwipe lightbox gallery) ✅
- "Mina bilder" section on profile page: user's uploads with article links, usage counts, delete ✅
- Seed script uploads images from `docs/seed-images/` directory ✅
- Integration tests: upload, serve WebP/JPEG, delete with ref counting, access control, shared image browsing ✅

### Phase 3 - Production auth + notifications

Connect real OIDC, add notifications, and make the system usable by actual users.

#### Step 1: OIDC authentication ✅
- Real JWT validation against ScoutID (Keycloak) JWKS endpoint in Go API using golang-jwt + keyfunc
- OIDC login flow in SvelteKit via @auth/sveltekit with Keycloak provider
- Scoutnet token claim mapping via `role-mapping.json` config:
  - `preferred_username` (`scoutnet|MEMBER_ID`) → member ID
  - `group:GROUP_ID:ROLE` → group ID + admin/project roles
  - `troop:TROOP_ID:ROLE` → leader role + unit membership
- **UPDATE**: `role-mapping.json` replaced by `team_claim_mappings` table + `init-group` CLI. OIDC claims are now resolved to teams with configurable access levels at login time. Teams are auto-created on first login or pre-created by managers. See [access-levels.md](docs/implementation/access-levels.md).
- **UPDATE**: Token claim format changed from flat `roles` string array to structured `memberships` JSON object. Group membership is now in `memberships.groups`, troop membership in `memberships.troops` (with optional `groupId`). Auth middleware parses the `memberships` claim directly. Troops are only auto-created when their `groupId` matches the active group; troops with unknown `groupId` still resolve if already mapped in `team_claim_mappings`.
- **UPDATE**: All `memberships` entity types are parsed (`groups`, `districts`, `regions`, `organisations`, `corps`, `networks`, `projects`). A tenant may be any type; non-group tenants use `<type>:<scoutnet_id>` as `groups.id` because Scoutnet ID namespaces are separate. See [organisation-types.md](organisation-types.md).
- Login page at `/login` with ScoutID branding, auto-redirects unauthenticated users
- User profile page at `/profile` showing teams and access levels (**UPDATE**: route renamed to `/settings`)
- Sign-out from profile page (clears Auth.js session)
- Dev persona switcher kept in dev mode, includes "ScoutID login" option
- Expired token detection - stale sessions trigger re-auth instead of 500s
- Dev seed script checks for dev mode before running

#### Step 2: Notifications ✅
See [notifications.md](docs/implementation/notifications.md) for the full design.

- Migration: `users.max_access_level`, `users.notification_prefs` (JSONB), `users.team_ids`, `group_settings` SMTP fields + `notification_defaults` (JSONB), `notification_log`, `group_settings.logo_file_id` ✅
- Group members API: `GET /api/v1/users?access_levels=...` (manager only), demo mode protection ✅
- Issue assignee API: `POST/DELETE /api/v1/issues/{id}/assignees`, assignment events in issue history ✅
- Assignee picker UI on issue detail page (manager: searchable dropdown + remove chips; non-manager: read-only) ✅
- Notification preference data layer + API: `GET/PUT/DELETE /me/notification-prefs`, `GET/PUT /group-settings/notification-defaults`, `ResolvePrefs` with user → group → system fallback ✅
- Notification preferences UI on profile page: semantic table with Bokningar/Ärenden groups, inheritance hints, "Återställ" button ✅
- `SMTPNotifier`: per-group SMTP config (host alone is enough; auth optional) → `SMTP_DEFAULT_*` env fallback; sender display name from `notification_from_name`/`SMTP_DEFAULT_FROM_NAME`; `NoopNotifier` for demo mode; `CapturingNotifier` for tests ✅
- Event-triggered sends (fire-and-forget goroutines): all 9 booking + issue events ✅
- Demo mode: `NoopNotifier` for event sends, `SMTPNotifier` for test-email endpoint; "Skicka testnotis" button in profile ✅
  - **UPDATE (2026-12):** `POST /me/test-email` and the profile button were removed. The manager-only `POST /group-settings/smtp-test` (button in `/settings`) is the only test path; it is blocked in demo mode (`smtp_not_allowed_in_demo`).
- MJML email templates: branded header (blue-700), event banner (color-coded), booking card with items + notes, issue card with event history, plain-text alternative, Source Sans 3 font ✅
- Scheduled jobs: daily reminders (`start_date = tomorrow`) and overdue alerts (`end_date < today`), deduplicated via `notification_log`, fired at `NOTIFICATION_REMINDER_TIME` (default `08:00`) ✅
- Group notification defaults UI + SMTP settings UI in group settings (manager only) ✅
  - **UPDATE (2026-12):** the SMTP section has no Save button. `POST /group-settings/smtp-test` sends a test with the submitted config and persists it only on success; a stored password is reused only if host and username are unchanged. `PUT /group-settings` is a partial update for non-SMTP sections and no longer accepts SMTP fields; `smtp-test` is the only SMTP write path. See [notifications.md](notifications.md).
- Group logo upload: `POST/DELETE /api/v1/group-settings/logo`; public serve at `/api/v1/public/groups/{id}/logo` (WebP) and `/logo.png` (email); shown in email header ✅
- Per-group custom notification domain: `group_settings.base_url` + verification state, `set-group-base-url` CLI, periodic reachability check against `INSTANCE_ID`, automatic `APP_BASE_URL` fallback, read-only status in group settings, and admin failure alerts (including primary `APP_BASE_URL`) through the system SMTP path at most once per day per URL. See [custom-domains.md](custom-domains.md) ✅

Remaining (frontend only):
- Web header logo display: fetch `logo_url` from group settings and render in top nav when present

#### Step 3: Deployment + CI/CD ✅
- Docker Compose setup with dev/demo/prod environment modes via `gen-env.sh` ✅
- GitHub Actions CI: Go integration tests + lint on push, Playwright E2E on PR to main ✅
- Release Please for automated versioning + changelog from Conventional Commits ✅
- Docker image builds on release, tagged with version + `latest`, pushed to GitHub Container Registry ✅
- `init-group` CLI for bootstrapping groups and manager teams (idempotent) ✅
- User profile page with notification preferences, language switching, team membership ✅
- Deployment is manual: pull new images on VPS, `docker compose up -d` ✅
- `INSTANCE_ID` env var (generated by `gen-env.sh`) identifies this deployment for custom-domain verification ✅

### Phase 4 - Packages + polish
- Package CRUD, access-level gated (see [packages.md](packages.md) - supersedes org/personal scope below)
- Package → cart flow
- Print-friendly checklist view
- Booking history per user
- Inventory dashboard (counts per location/status)

### Phase 5 - Reporting + scale
- Loan history reporting (per article, per person, per location)
- Group onboarding (second scout group)
- Multi-tenancy hardening

### Phase 6 - External API
Read-only API for external consumers (other scout websites, apps, digital signage). Separate from the internal `/api/v1/*` which is session-authenticated and proxied through SvelteKit.

- Authentication via API key per group, issued by equipment managers in settings, stored hashed, scoped to one group
- Served under `/api/public/v1/*` (separate version track from internal API)
- Endpoints: article list/detail, product images/thumbnails, booking statuses, issue list
- Read-only - no write operations
- Rate limited per key
- Cache-friendly responses (ETags, Cache-Control)

### Phase 6 - External API

A read-only public API for external consumers (other scout websites, apps, digital signage, etc.). Separate from the internal `/api/v1/*` which is session-authenticated and proxied through SvelteKit.

**Authentication**: API key per group, issued by equipment managers via the settings page. Keys are stored hashed in the database. Requests authenticate via `Authorization: Bearer <key>` header. Each key is scoped to a single group - no cross-group access.

**Endpoints** (read-only):
- Article list with category/location/search filters
- Article detail (description, instructions, status, images)
- Product images and thumbnails (served directly or via signed URLs)
- Booking statuses (current bookings per article - reserved/loaned/available)
- Issue list (open issues, article condition)

**Design considerations**:
- Served under `/api/public/v1/*` (separate version track from internal API)
- Rate limited per key
- No write operations - external systems read inventory state, they don't modify it
- Group-scoped like everything else - the API key determines which group's data is returned
- Cache-friendly responses (ETags, reasonable Cache-Control headers) since inventory changes infrequently

## Internationalization (i18n)

Swedish (`sv`) and English (`en`) are supported. Swedish is the default.

- **Current state**: Full i18n system in place. All UI strings go through Paraglide on the frontend and `i18n.T()` on the backend. See `docs/implementation/i18n.md` for architecture details.
- Language is resolved per request: user preference → group default → `sv`. Set via `PUT /api/v1/me/language` (user) or `PUT /api/v1/group-settings` (group default).
- User-generated content (article names, category names, descriptions, issue titles) is stored as-is and not translated.
- Code, comments, API field names, and documentation are always in English.

## Analytics

Usage analytics are handled by a separate, decoupled service - not part of scoutrustning itself. The plan is to run a self-hosted analytics tool (e.g. Umami or Plausible CE) as its own Docker Compose stack with its own database, shared across multiple sites (scoutrustning + other web properties like the Joomla-based main website).

Integration with scoutrustning is minimal: a `<script>` tag in `web/src/app.html` pointing to the analytics instance. Custom events (e.g. "booking created", "pickup completed") can be added in SvelteKit code. If the analytics service is down, nothing breaks - the tracking script fails silently.

This is not part of the scoutrustning deployment or release cycle.

## Future Ideas

### Category-based image grid browse and booking flow

A more visual browse and booking experience: user first picks a category (e.g. "Sova", "Mat", "Friluftsliv"), then sees an image grid of all products in that category. Selecting a product opens availability and booking. More intuitive than the current list-based browse, especially for users unfamiliar with the inventory. Requires good image coverage across articles to be effective.

**UPDATE (2026-11-27)**: The image grid and category filtering are now available on the existing `/browse` page as an alternative view; a separate category-first landing flow is still an idea.

## Open / TBD

- Overdue reminder schedule: daily at `NOTIFICATION_REMINDER_TIME` (env var, default `08:00`). Whether to make this configurable per group is TBD.
- Whether booking date granularity needs to go below day level in the future.
- Token refresh - currently the access token from initial login is used until expiry, then the user is redirected to re-authenticate. Auth.js token rotation could be added to refresh tokens silently.
- `SETTINGS_ENCRYPTION_KEY` in `.env` for encrypting per-group SMTP keys - migrate to Docker secret in a future phase.

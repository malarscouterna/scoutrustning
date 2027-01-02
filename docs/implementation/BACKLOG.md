# Backlog

Deferred work items - things to grab when there's time, smaller tasks set aside during major work. When an item is completed, move it to [accomplished.md](accomplished.md).

## Reminder for bookings that were never closed

A notification about `confirmed` and `approved` bookings past their end date with no recorded pickup, to the booker and team (and possibly a digest to managers). The dashboard section "Inte avslutade" lists them today; see "Closing a booking afterwards" in [SPEC.md](SPEC.md). Deduplicate through `notification_log` like the overdue reminder. Nothing should close automatically.

## Detect invalid team email addresses

Sending over SMTP only reveals addresses that the relay itself rejects. Most bounces arrive later at the sender address, which nothing reads. A bounce's `Final-Recipient` tells whether the team address itself failed or someone behind a forward did. Detecting this requires access to the sender mailbox or provider webhooks, and each group can have its own SMTP. A confirmation email step was considered and rejected.

## Let member groups book a district's equipment

Phase 2 of [organisation-types.md](organisation-types.md). Districts are now valid tenants, but only people who hold a district role in ScoutID can use them. To let a district lend equipment to its member kårer:

- Add `district_member_groups (district_group_id, member_group_id)`; ScoutID exposes no district → group hierarchy.
- Grant members of linked groups access to the district tenant (configurable default access level) and show it in their organisation switcher.
- Add a district setting to enable/disable member-group booking, plus UI to manage linked groups.

## Per-item descriptions for individually-tracked articles

Was item 14 in `docs/implementation/pre-release.md`'s Implementation order, deferred out of the pre-release scope (2026-07-08). New `description` column on `articles`, edit field in manager article view, display on pickup checklist. Independent, no dependencies.

## Booking list card comment preview

Was item 16 in `docs/implementation/pre-release.md`'s Implementation order, deferred out of the pre-release scope (2026-07-08). Last-comment preview + unread indicator on `BookingCard`. Split out from the comment thread redesign (item 7) since it needs a read/seen-state concept that doesn't exist yet.

## Clickable item-change entries in booking event thread

The booking comment thread redesign (`docs/implementation/pre-release.md`, item 7) wires up `items_changed` events for add/remove/swap so a plain description shows in the thread. Follow-up: make those entries clickable to show an actual diff (which article(s) were added/removed, before/after state) instead of just a text line. Needs a small UI (e.g. expandable row or a modal) and probably the event `metadata` already stores enough (article id/name) to build it without further backend changes.

## TypeScript 7 upgrade

Withheld from the dependency freshness audit (`docs/implementation/pre-release.md`, item 21) and again from the 2026-12-26 update (latest 7.1.2). TypeScript 7 is the native Go-ported compiler ("tsgo"), and `svelte-check`, editor tooling and ESLint plugins depend on the compiler API of the 5.x/6.x line. Revisit once `svelte-check` confirms full compatibility.

## Dependencies held back (2026-12-26)

- **Svelte 5.62+** - held at `~5.61` in `web/package.json`. 5.62 deprecates `{@const}` and `class:` directives, which gives 130 `svelte-check` warnings in 26 files. Migrate (`npx sv migrate const` covers most of them) once no large frontend branch is open, then restore the `^` range. About half a day including a visual check.
- **pnpm 11+** (on 10.34.10) - settings move from the `pnpm` key in `package.json` to `web/pnpm-workspace.yaml` (which now holds unfilled `allowBuilds` placeholders), and the Dockerfile has to copy that file. A few hours.
- **sqlc 1.32.0** (on 1.31.1) - install on each development machine, then regenerate. Under an hour.
- **`web/patches/@auth__sveltekit`** - still needed: 1.11.3 is the latest release and supports SvelteKit 1 and 2 only. Drop it when upstream supports SvelteKit 3. The package also imports the deprecated `$env/dynamic/private` and `$app/environment`, which the dev server warns about.
- **Open npm advisories** in `parse5`, `domutils`, `css-what`, `minimatch` and `glob`, all transitive through `mjml` (email compile) or the build tooling that `@scouterna/ui-webc` and `@scouterna/design-tokens` declare as dependencies. The running app does not feed them input. The fixes are new majors, so wait for those packages to move instead of forcing overrides.

## English user guide

`docs/guide.md` is the source for the in-app guide page and is currently written in Swedish only. An English version is needed once the English UI is fully rolled out. Deferred - low priority until there are actual English-speaking users.

## Auth redirect loop - remove debug logging

`hooks.server.ts` logs `[auth] redirect to login` and `[auth] stale session cookie detected` on every unauthenticated request. Once the fix has been confirmed stable in production, remove these `console.log` calls or gate them behind a `DEBUG_AUTH` env flag.

## Tailwind theme integration - dynamic class support

Several badge/status colors are currently hardcoded as inline styles because Tailwind v4 + `@scouterna/tailwind-theme` only includes classes that appear as static strings at build time. Dynamic class composition (e.g. `class={badgeCls}`) gets purged. Affected: approval level badges in browse. Fix: either safelist the relevant color classes in the Tailwind config, or investigate whether the `@scouterna/tailwind-theme` package exposes CSS custom properties that can be used for inline color values instead.

## ~~Admin UI for group/role management~~ → Access levels

**Superseded by the access levels feature** (see [access-levels.md](access-levels.md)). The static `role-mapping.json` is being replaced by DB-driven `team_claim_mappings` + per-team access levels. The `init-group` CLI bootstraps groups, and managers configure teams/access via the settings UI.

Remaining from the original item:
- Auto-register groups/troops/roles when users attempt to log in → implemented as auto-discovery in auth middleware
- Admin interface for access levels → being built as kanban UI on settings page
- Replace "project" concept → done, replaced with `role` team type

## Mention users in issue comments

Ability to add another user (manager or trusted) to an issue by mentioning them in a comment. Requires notification infrastructure (Step 7+).

## Booking editing - revert changes from the thread

Booking changes are logged in `booking_events`. Possible follow-up: a "revert this change" button.

## Quantity-tracked items - manager UI

**Partially built in Phase 2 Step 2c** (see [inventory-management.md](inventory-management.md)).

Done: count field on group edit page, group-count API endpoint, group events, article detail page with status summary.

Remaining:
- Count field inline on browse page expanded view (manager mode)
- Bulk actions toolbar UI on browse page (status change, location move, archive dropdowns)
- Per-physical-article list/edit UI for quantity tracked groups (edit individual purchase dates, prices)

## Subcategories

Categories are flat. The `categories` table supports `parent_id` but the UI doesn't use it yet.

## Date picker locale

Native `<input type="date">` uses browser/OS locale for week start day. Full control requires a custom date picker component.

## Race conditions on concurrent edits

No optimistic locking. Booking detail polls every 10s during active statuses. Consider `updated_at` checks on writes if conflicts become a real problem.

## Manager article swap on active bookings

Managers should be able to swap articles on `confirmed`/`approved` bookings, not just during pickup (`picked_up` status). Use cases: unexpected unavailability, delayed returns from other bookings, inventory rebalancing. When an article is given a new status, managers should be informed about potential unavailability issues.

## Date validation and overdue handling

- Overdue bookings (`end_date` in past, still `picked_up`) - visual warning, manager notification
- Delayed return date in the past - validate or warn
- Booking start date in the past - allow for retroactive bookings?
- Overdue reminder schedule (daily? configurable?)

## Quantity-tracked items - return flow

Grouped return UI for quantity-tracked items: one row per product group with count inputs instead of individual rows with identical names.


## Pickup date validation

Only allow pickup on or after the booking's start date. Browse/inventory should distinguish "reserved for today but not yet picked up" from "currently checked out".

## Browse - server-side filtering for very large inventories

The browse page still loads every non-archived article for the group (including descriptions and manager notes) and applies approval/availability filtering client-side. At the documented ~5,000-article upper bound this is fine, and it keeps filter toggles instant. If a group's inventory or payload grows much larger, consider server-side approval filtering, a lighter list response, and/or pagination.

## Performance follow-ups (2026-12-03)

Deferred while tightening the settings page and the contact/broken-link queries. None is urgent at the documented per-group bounds.

- **Settings tabs are not lazy components.** `/settings` renders all three tabs from one large `+page.svelte` with `{#if tab === ...}`; only the data loads in parallel. Extracting each tab (and lazy-loading the manager-only tab) would ship and hydrate less code.
- **Per-request user upsert.** `UpsertUserMiddleware` runs `UpsertUser` on every authenticated API request to refresh claims-derived fields. Most requests only need to read the user; consider writing only when the claims/name/picture/teams actually changed, or caching per token.
- **CSV import preview runs two queries per row.** `ImportPreview` calls `FindArticleImportMatch` and `CountMatchedArticles` for every duplicate row. Batch by `(common_name, location)` or fold the count into the match query for large files.
- **Image list correlated counts lack a `file_id` index.** `ListProductImagesByUploader` computes `own_group_count`/`other_group_count` with correlated subqueries on `product_images.file_id`, but there is no index on `file_id`. Add one if the uploads list grows.

## Seed script - date sprawl

Backdate article events in the seed script for realistic history spread. No API changes needed.

## Shared visual identity for interactive elements

Audit and standardize the visual language for interactive elements across the app:
- **Navigation links** (opens a new page): pill-button with › chevron. Blue for primary (article name, "Visa artikelsida"), neutral for secondary ("Redigera"). Currently used on browse and article detail pages - verify consistency everywhere.
- **In-page actions** (toggles something on the current page): underline text. Blue for primary ("Rapportera"), neutral for secondary ("Historik", "Avbryt").
- **Manager-only elements**: how to visually distinguish manager controls from user controls? Currently relies on conditional rendering only - no visual indicator that something is a manager feature.
- **Bulk vs individual actions**: bulk toolbar vs per-item links. Need clear visual distinction when manager mode is fully wired.
- **Destructive actions**: red underline text ("Ta bort artikel permanent"). Consistent?
- **Primary action buttons**: filled blue ("Spara", "Skapa artikel"). Consistent sizing and placement?

Extract shared button/link component or at least document the pattern in coding-conventions.md.

## Article comments - delete own recent comments

After adding a comment on the article detail page, the user should be able to delete it (at least for a short time, e.g. within 5 minutes or until someone else adds an event). Needs a `DELETE /articles/{id}/events/{event_id}` endpoint with ownership + time check.

## Article history management for managers

On the article edit page, managers should be able to manage the article's event history: edit descriptions, delete erroneous events, add backdated notes. This is an admin tool for correcting mistakes, not a user-facing feature.

## Quantity-tracked items - per-item editing on count increase

When increasing count on a quantity tracked group, new articles get default per-item fields (status: ok, no purchase date/price). The expandable per-physical-item list on the group edit page should allow inline editing of these fields (purchase_date, purchase_price, status) per item. Could also support setting defaults for new items (e.g. "all new items purchased today at X kr").

## ~~Three-tier access: view-only, booking, managing~~ → Access levels

**Superseded by the access levels feature** (see [access-levels.md](access-levels.md)). The four access levels (view, book, trusted, manager) cover this and more. Per-team configuration replaces the hardcoded three tiers.

## Quantity-tracked items - smarter count decrease on edit page

When decreasing count on the group edit page, the system currently archives the newest non-booked articles. This is too blunt - the manager may want to archive a specific article (e.g. the broken one, not the newest one). The per-physical-item list on the edit page should allow the manager to select which specific articles to archive when decreasing count, rather than auto-selecting. Could be checkboxes on the item list with an "Arkivera markerade" action.

## Duplicate article name checking on create

When creating articles, there's no check for duplicate `common_name` within the group. Creating two "Sibley 1" articles would cause confusion. The API should check for existing articles with the same `common_name + group_id` and return a warning (not a hard block - the manager may intentionally want duplicates across locations). The frontend should show the warning and let the manager confirm.


## Article groups normalization

The concept of a "product group" (articles sharing `commercial_name + location_id`) is implicit today - enforced by convention and propagation logic. Several features depend on this grouping:

- Shared fields (description, instructions, manager_notes, category_id) propagated on save
- Product images (per group)
- Availability grouping in browse/booking
- Quantity tracked count management
- Group events aggregation

A proper `article_groups` table would make this explicit:

```
article_groups (
  id uuid PK,
  group_id text FK → groups,
  commercial_name text,
  location_id uuid FK → locations,
  category_id uuid FK → categories,
  description text,
  instructions text,
  manager_notes text,
  approval_level text,  -- default for new articles in the group
  created_at timestamptz
)
```

Articles would get an `article_group_id` FK instead of duplicating shared fields. The `product_images` table (currently keyed on `group_id + commercial_name + location_id`) would re-key to `article_group_id`.

**Benefits**: single source of truth for shared fields, no propagation logic, cleaner FKs for images/packages/future features, simpler queries.

**Cost**: large refactor touching most article queries and handlers. Migration must create groups from existing articles and backfill FKs.

**Current approach**: `product_images` uses the composite key `(group_id, commercial_name, location_id)` - designed to be easily re-keyed to `article_group_id` later without structural changes. The table has its own UUID PK so all references (frontend, other tables) use the UUID and survive the re-keying. Migration path: add `article_group_id` column, backfill from composite key match, drop the three columns.


## ~~Availability filter - access-level-aware "show locked items"~~ → Done

Implemented in the access levels feature. Approval badges on the availability picker now reflect the selected team's access level: `low`-approval items show "Kräver godkännande" only for `view`/`book` teams (trusted+ auto-confirms). `high` always shows the badge. Badges update reactively when the team picker changes.

## Bokningar page - sort by status then start date

Bookings list should be sorted: submitted first, then approved/confirmed, then picked_up, then draft, then returned/rejected/cancelled. Within each status group, sort ascending by start_date. Currently the list is unsorted (server return order).

## Bokningar page - Additional fields
It should be possible to create additional fields about each object. The user chooses between a few pre-made ones (like Aktivitet, Kommentar), or to make a custom field. It should be possible to add multiple "columns" to the booking. Concerning filtering and sorting, it should be possible to filter and sort by these custom fields as well. And they should be included at export, when copying the booking etc.

## Bokningar booking flow - remove the Skicka button from the cart

The `notes` field was renamed to `title` and the booking comment thread (including posting comments while the booking is in `draft`) has shipped, so the naming and comments parts of this item are done. Remaining: remove the Skicka (submit) button from the floating cart, so users always review the booking on the dedicated booking page before submitting - which is also where they can write their comment.

## Group settings on tab bar

The group settings page has too many fields to fit comfortably. Consider a compact layout where the most important fields are always visible on the tab bar area, with a "Fler inställningar" expander for the rest. Needs design thinking about which fields are most-used (locations, categories) vs rarely changed (SMTP key, webhook URL, image upload role). Possibly a two-column layout on wider screens with sections collapsed by default on mobile.

## Quantity-tracked items - issue reporting during pickup

Quantity groups are now split by status category at pickup: ok items show the count picker, reported_usable items show their issue detail and "Hämtad ändå" / "Ta bort från bokning" options, and reported_unusable items are shown disabled. The "Felanmäl" button on ok rows opens the ReportIssueSheet.

What's still missing: when confirming a count lower than booked, prompt the user to report the shortfall as missing items. Currently the shortfall is silently left with no pickup_status.

## Pickup/return - AddItemSheet: non-approved item tap → new booking

When a non-approved item is tapped in `AddItemSheet`, a small inline hint shows "Kräver godkännande - skapa en ny bokning". The link to `/browse` is shown but no pre-fill of article or dates is passed. Could pre-fill the browse page with the cart's dates and the selected article as a search query for a smoother handoff.

## Pickup overview - booking hub page

The booking detail page (`/bookings/[id]`) shows an overview hub when `booking.status === 'picked_up'` with item pickup statuses and action buttons. Consider extracting the item status list into a reusable component (or extending `BookingItemsList`) to avoid duplicating the status badge logic between the overview and the checklist.

## Transient testcontainer termination under concurrent Docker work

`go test ./internal/handler/tests/` has intermittently failed with "Container terminated" when another Docker build (for example `docker compose ... --build` during a web build) runs at the same time. A rerun alone passes. It looks like testcontainers/ryuk contention rather than a test or product failure. Consider serialising container builds in CI or giving testcontainers a dedicated network/ryuk configuration.

## Notifications - blocking gaps (feat/notifications branch)

These must be resolved before the `feat/notifications` branch can merge.

**Integration tests for team notification settings** - `GET /teams/{id}/notification-settings` and `PUT /teams/{id}/notification-settings` (team email, prefs, gruppkanal_channels) have zero test coverage. No external dependencies - same pattern as `notification_prefs_test.go`. Should cover: team member can read/write, non-member is rejected, gruppkanal_channels NULL/empty/explicit values resolve correctly.

**Integration tests for force-notification-defaults** - `POST /group-settings/force-notification-defaults` has zero test coverage. Should verify: all users in the group have `notification_prefs` reset to `{}`, all teams have `gruppkanal_channels` reset to NULL, response contains correct reset counts.

**Integration test for PUT /teams/{id}/name** - trivial, no external dependencies.

## Notifications - deferred items

**`booking_any_created` is never sent** - It can be configured in the settings UI but nothing triggers it. Implement it or remove it.

**No settings rows for `booking_archive_warning` and `booking_item_blocked`** - Both are sent but cannot be turned off in the UI.

**Long repeated messages** - Chat lists every unit on its own line on each booking event and repeats the full history on each issue comment.

**Silent actions** - Pickup, return, auto-archive, automatic item swaps, deleting a reopened draft and `PUT /issues/{id}/assignees` (bulk assignment) send nothing.

**Unreachable approval re-check** - `BookingHandler.Update` reopens a booking to draft before re-evaluating approval on a team change, so that block never runs. Remove it.

**GChat card richness (Cards v2)** - `GChatNotifier.Send` currently posts plain text. Upgrade to `cardsV2` with a colour-coded header band (matching email event colours), key-value field widgets (dates, team, status, item count), and a CTA button row. All data is available from `BookingEmailData` / `IssueEmailData`. Phase 3.7 already adds the two-message thread structure (opener + detail) - card formatting is a pure visual upgrade on top of that and can be dropped in without structural changes.

**Personal GChat DMs** - Broadcast-only for now. Personal DMs require storing the user's Google identity at login (only feasible if the OIDC provider is Google Workspace).

**Slack / Teams** - Follow the same additive pattern as GChat: new `Notifier`, append channel id to `enabled_channels`, setup UI section in Integrationer. No other changes needed.

**Push notifications** - Requires service worker registration, push subscription storage per user/device, and a Web Push API sender. Channel taxonomy already documented in Phase 3.6 to keep the data model extensible.

**Email MJML logo cleanup** - The logo `<img>` is currently injected into a `<mj-text>` wrapper. A future pass should use a proper `<mj-image>` section with a conditional raw block for the text fallback.

## Custom domains - deferred items

**Token-authenticated self-service API** - Group admins should eventually set their own custom domain through an external API using scoped tokens, instead of the platform admin running `set-group-base-url`. The `api/internal/domains` service has `Set`, `Clear`, `Get` and `VerifyGroup`, but no actor and no audit columns (`base_url_updated_by/at` were dropped). Remaining work: an actor/audit trail, token issuance/scopes, ownership proof (DNS TXT or HTTP token), rate limiting, and audit surfacing. See [custom-domains.md](custom-domains.md).

**Caddy on-demand TLS ask endpoint** - A deployment using Caddy `on_demand_tls` could authorise certificate issuance by consulting `group_settings.base_url`. No endpoint exists yet; current deployments add custom hosts to the Caddy site block explicitly. Would remove the manual proxy step from the custom-domain checklist.

## Swapped-in article with a higher approval level

The automatic swaps (on a date change, on archive, and for delayed or broken items, including the nightly job) pick an equivalent unit without looking at its approval level. They can put an article on a booking that needs a higher approval level than the one it replaces, without re-evaluating approval. The manual swap at pickup does check it.

## Ended bookings first in the delayed-return swap queue

`FindWaitingBookingItemsForArticle` orders by start date and only the earliest booking is resolved per call. A `confirmed` booking that has ended and was never closed still counts as waiting, so it can sit first in the queue and keep a booking that is really waiting from getting the replacement.

## Guided tours

Short driver.js tours with per-user status, alongside the user guide. Designed, not implemented - see [tours.md](tours.md).

## Shared dialog shell for kit and merge dialogs

`SheetDialog.svelte` is used by some dialogs, but `AddToPackageSheet`, `PackagePicker`, `PackageViewDialog`, the dialog in `PackagesTab` and `MergeBookingDialog` build the same overlay, focus and Escape handling themselves. Move them to `SheetDialog`. It traps Tab inside the dialog, which is a behaviour change for any that do not today.

## Duplicated pre-lock permission and status checks

Booking handlers that take the assignment lock (`lockBookingForAssignment`) check permission and status before the lock and then repeat the status check after it. Decide which checks belong on which side and share them.

## Concurrent kit line edits can lose a change

`updatePackageLines` (`web/src/lib/packageLines.ts`) reads the package and then PUTs all its lines. A change saved by someone else between the two is overwritten. Fixing it needs a per-line endpoint or a version check on `PUT /packages/{id}`.

## Older dead code on main

- `web/src/lib/components/AvailabilityPicker.svelte` is not imported anywhere.
- 13 sqlc queries have no caller: `GetLocationByName`, `ListTeamClaimMappings`, `DeleteTeamClaimMapping`, `GetCategory`, `GetCategoryByName`, `ListBookingTeams`, `AllItemsPickedUp`, `CleanupStaleDrafts`, `GetGroupEnabledChannels`, `ArchiveOpenIssuesForArticle`, `UpdateGroupName`, `CountArticlesByLocation`, `CountArticlesByCategory`.
- 34 message keys are unused, mostly `page_profile_*`, plus `article_link_*`, `page_article_*_individuals`, `page_issues_btn_*_closed`, `page_bookings_personal`, `page_booking_pending_approval` and `common_error`.
- Uncalled API client methods: `getMe`, `updateArticleStatus`, `getProductImageMeta`, `replaceIssueAssignees`, `addIssueArticle`, `removeIssueArticle`. Check whether their endpoints are still needed.
- Uncalled Go functions: `IsGruppkanalEnabled` and `ResolvePersonalEmailPolicy` (`notifications/prefs.go`), `CheckPermission` (`handler/permissions.go`). `HasRole` (`auth/auth.go`) is called only from tests.

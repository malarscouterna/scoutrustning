# Accomplished

A living log of completed work - what was built, when, and why. Major features and revamps reference their own docs files. Smaller completions are written directly here.

When finishing a backlog item or spec milestone, log it here and remove it from the backlog / mark it done in the spec.

## 2027-01-02

### Team overview for equipment managers

`/settings/group/teams` was four columns by access level, with the selected team's panel below and often off screen. It is now a searchable list grouped by access level that shows member count, whether scouts can book, and the state of each shared channel: not connected, connected but unused, used, or last send failed. A team opens in a dialog over the list (`?team=<id>`) with its settings, the time and error of a failed send, and its members. New manager-only endpoints `GET /teams/overview` and `GET /teams/{id}/members`; migration 00039 records when a team's address or space last changed, so old failures are not shown for new ones.

### One team settings panel for leaders and managers

The team page and the manager's team list had separate editors that had drifted apart: managers could not choose channels or link a Chat space. Both now use `TeamSettings.svelte`, with one row per shared channel and the per-event choices collapsed behind "Anpassa". Setting a team's first group email address turns the channel on, as linking a space already did, and invalid addresses are refused. The team-to-space table under Google Chat in Kårinställningar is gone. Save errors are now shown. Integration tests cover the team notification settings endpoints.

### Settings split into pages

The four tabs on `/settings` were local state in one 3000-line page. They are now routes with their own server loads and access checks, and Kårinställningar is split into Allmänt, Avdelningar och roller, Utrustning and Notiser. The selected team is in the URL (`?team=<id>`). `/settings` redirects to `/settings/profile`, so links in old emails keep working. The Utrustning pill shows a dot while there are unacknowledged broken links.

### Scouts can book for their avdelning

Members of a troop without a role in ScoutID no longer get the leaders' access. Per troop, people with a role in it and managers choose whether they can book (migration 00038). They get at most `book`, no team settings, no trusted auto-approval and no team notifications beyond their own bookings. The API now also requires `book` access in the team to create, move or copy a booking to it. Dev persona `scout-flaskpost` tries it out. See "Members without a role" in [access-levels.md](access-levels.md).

## 2027-01-01

### Demo mode reaches the API, and logs mask email addresses

`docker-compose.yml` set `DEMO_MODE` only on web, so the API neither suppressed notifications nor refused the changes it is meant to refuse in demo. It is now set on both. Logos, unlinking a chat space and removing the account are refused too, and the settings page shows all locked fields as locked. `dev-seed.sh` sets the teams' shared addresses in the database, since the API refuses it in demo.

Email addresses are masked in all API logs, and failed notifications are logged with the member or team ID.

### Ready for Kubernetes

App changes for the move to the Scouterna cluster (phase 1 in [cluster-migration.md](cluster-migration.md)): the guides are part of the web image, the API shuts down cleanly on `SIGTERM`, serves `/metrics` and has a `migrate` command, and web has `/healthz`. `dev-seed.sh` can seed a deployment outside Docker Compose, and refuses to delete anything unless the API runs in dev or demo mode and uses the same database.

## 2026-12-26

### Booking form: date limits, visible errors, no lost edits

The server refuses past start dates (managers excepted) and dates more than 3 years away (see "Date limits" in [SPEC.md](SPEC.md)). The create form says what is missing or wrong next to the button, and the edit page shows errors next to what caused them. Unsaved title, date and team changes are saved before "Lägg till utrustning" leaves the page (they were lost before) and before submitting from the cart; other ways of leaving ask first. Test fixtures use dates relative to the current year.

### What the booking already holds is named while editing it

Availability leaves out every reserved article, the booking's own included, so equipment already added looked taken. "Lägg till från kit" now shows per line how many are already in the booking, proposes only the shortfall and leaves a covered line unticked. The add-item sheet keeps groups whose free units are all in the booking and counts free units as the server picks them; `/browse` in booking mode and the article page say how many are booked. Items not picked up do not count. `apply-package` lines carry `in_booking` (see [API.md](../API.md)).

### Team notifications follow the team by default again

On the profile, "Föredra gemensam" again means no own choice and is highlighted until the person picks "Alltid" or "Aldrig". The team/role rows are collapsed by default behind "Anpassa". See [notifications.md](notifications.md#dispatch-and-suppression).

### Choose lines and quantities when adding from a kit

The kit dialog lets each line be left out or given another quantity, capped by what is free for the booking's dates. `apply-package` takes the choice as `lines`. Kit covers are now shown in their own proportions instead of the blurred-fill square. See [packages.md](packages.md) and [API.md](../API.md).

### Reopened bookings get a new draft deadline

A booking reopened to draft counted its auto-archive deadline from creation, so an older one could be cancelled within the hour. The deadline now starts over at each reopening, and the archive warning is sent again for the new deadline. See "Availability" notes in [SPEC.md](SPEC.md).

### Closing as never picked up follows the cancel permission

An edit share could cancel an ended booking through "Stäng bokningen". Closing as never picked up now needs the same access as cancelling (owner, primary team, managers), and the dialog only offers it to them.

### Approval-required equipment is blocked on picked-up bookings

Adding items to a `picked_up` booking checked no approval. It now follows the same rule as applying a package (only `approval_level` `none`), and a swap at pickup cannot raise the level.

### Merge owner and approval rules adjusted

Bookings can be merged when they share the booker, the team or the external borrower. An earlier approval carries over when the dates are about the same (at most 2 days outside the approved period). See "Merging bookings" in [SPEC.md](SPEC.md).

### Close bookings afterwards

"Stäng bokningen" on an ended booking with no recorded pickup, "Markera allt som hämtat" on the pickup list, and an "Inte avslutade" dashboard section for managers. See "Closing a booking afterwards" in [SPEC.md](SPEC.md).

### A pickup starts with the first ticked item

"Starta utlämning" set the booking to `picked_up` at once, leaving a booking with nothing ticked that could not be finished, cancelled or returned. The button now only opens the list ("Öppna utlämningslistan"); the first ticked item starts the pickup and unticking the last one undoes it. "Påbörja återlämning" is hidden until something is collected. See "Leader: Pick up equipment" in [SPEC.md](SPEC.md).

### Removed booking items are logged on the article

`RemoveItem` now writes an `unbooked` article event (migration `00034`), so the article history shows removals and someone who only removed items from a booking finds it among their open bookings.

### Settings rows for the archive warning and blocked item notifications

Both were sent but could not be turned off in `/settings`. They now have rows in the personal, team and group default tables. They concern the booking team and creator, so they are not manager-only.

### Rejected bookings are included in the delayed-return swap

A rejected booking holds its items, but the swap for delayed or broken items skipped it, as did the delay preview. See [delayed-return-swap.md](delayed-return-swap.md).

### Archiving covers every reserving booking

Bulk archive only looked at confirmed, approved and picked up bookings, so drafts, submitted and rejected bookings kept archived articles. It now swaps, removes (draft, rejected) or blocks (all others) as described in [delayed-return-swap.md](delayed-return-swap.md). A blocked archive changes nothing, swaps are logged in the booking thread, and an article held by several bookings is swapped in all of them, not just the first.

### Article assignment is serialised

Adding items, date changes, pickup swaps, the automatic swaps and copying could give one article to two bookings when requests overlapped, and copying did not check availability at all. All of them now share the per-group advisory lock that package apply introduced (`booking_assignment.go`). A date change is atomic, and `POST /bookings/{id}/copy` takes the new dates, substitutes equivalent units and reports what it had to leave out, which the copy dialog shows.

## 2026-12-25

### Equipment packages: frontend

See [packages.md](packages.md) for the design and the status of the first version.

- **Settings**: a `Paket` tab for users who meet `permissions.package_manage` (`canManagePackages()` in `user.ts`), with list, create/edit, archive/restore and delete of archived packages; the `package_manage_role` select sits with the other permissions in Kårinställningar.
- **Booking**: "Lägg till ett kit" opens `PackagePicker` (bottom sheet on mobile) in two places: the booking edit page (`BookPage`, next to "Add equipment"; disabled with a hint until edited dates are saved, since the server applies the package to the stored dates) and the booking detail page in pickup mode. The result stays in a dismissible `PackageApplyResult` banner naming every line that was not added in full. On `BookPage` a non-draft booking is not reopened up front; `reopenedFrom` is set only when something was added, matching the server.
- **Cover, tags, grid**: packages can carry up to 10 tags and a cover image (own upload or a shared image, set from the editor once the package exists). `PackageBrowser` (search on name/description/tags, tag chips matching ALL selected tags, list/grid toggle remembered in `localStorage`, clear-filters) is shared by the Paket tab and `PackagePicker`; the picker opens a detail step (cover, description, lines) before confirming. `ImageUploadDialog` and `SharedImageBrowser` were generalised to take `defaultTitle` plus an `upload`/`add` callback, so articles and packages use the same dialogs. "My images" in settings also lists packages that use an image as cover.
- **Package filter on `/browse`**: a multi-select "Paket" filter beside categories and locations (`?package=<id>[,<id>]`, UUIDs like the other filters). An article matches when it is in ANY selected package (`filterArticlesByPackages` in `equipment.ts`: product name via `productName()` plus `location_id`), combined with all other filters, in inventory and booking mode; all matching articles show, not the suggested quantity. Packages come from `listPackages()` in `+page.server.ts` (the API only returns what the user may see); if that call fails the page loads without the filter and says so when the URL asks for one. Ids not in the list are ignored, and an ignored-only selection shows a notice instead of silently showing everything. Included in clear, the filter summary (print list) and the export file name; view links keep it because they clone the current URL. Tags are not a filter here.
- **Review fixes**: deleting one of "my images" now waits for the package usage and names the packages that lose their cover (a hidden package arrives as a null id/name; a failed check says so); the tag input no longer adds on blur; a failed cover removal has its own message and cover responses only touch the package they belong to; `PackagePicker` keeps the browser mounted so search/tag filters and scroll survive going back, and moves focus on both steps; list-view actions wrap below the text on narrow screens; image error keys (`invalid_file_type`, `image_processing_failed`, `invalid_format`, `source_image_not_found`, `image_not_shared`) are translated; package counts use `_one`/`_many` keys; browse cart counts and add/remove use `productName()` and `buildGroups` keys groups the same way, so articles without a commercial name count and add correctly.
- **Terminology**: the UI says "kit" (Swedish `kit`, neuter, same plural; English `kits`) for packages; keys, code, API and database keep `package`.
- **Read-only package view**: clicking a card or row in the settings Kit tab opens `PackageViewDialog` (cover, name, tags, description, visibility, lines with quantity, location and stale warnings), also for archived kits, with Edit and Close. The content is the new shared `PackageDetail`, also used by `PackagePicker`. Card actions stay siblings of the card button, so they never open the view.
- **Article page**: "Ingår i kit" lists the visible non-archived kits that contain the product at the article's location (opens the read-only view); users who may manage kits get "Lägg till i kit" (`AddToPackageSheet`, hidden for archived articles). Packages are re-read right before each whole-list `PUT`, saved one by one with per-package results and retry of the failed ones. New `getPackage()` in the API client.
- **Browse kit filter**: the chip row became `MultiSelectCombobox` (generic, in `$lib/components`): search on name and tags, multi-select, removable chips, clear, ARIA combobox/listbox with arrow keys, Enter, Escape and click-outside. Choices are collected while the list is open and written to the URL once when it closes (a URL change reloads the page data), so search text, scroll and focus survive. URL format and any-of semantics are unchanged.
- **Shared UI**: the search/filter/list of `AddItemSheet` was extracted into `CatalogSearchList`, `QuantityStepper` and `catalog.ts` (`groupKey`) and reused by the package line editor.

### Clearer booking notifications

- One message per submit and audience; a resubmit sends only the item changes.
- Approve, reject and cancel name the actor, with the reason, also in manager threads. New `booking_commented` event.
- Personal bookings show the booker. Linking a Chat space enables Google Chat as a shared channel.

### Notifications reach the right people

See [notifications.md](notifications.md#dispatch-and-suppression).

- Personal email is skipped only when a shared channel of the recipient's own team got the event. All manager teams are addressed, and reminders and overdue alerts now reach shared channels.
- "Föredra gemensam" stores an explicit `if_no_broadcast` choice instead of following the default. **UPDATE**: reverted; it means no own choice again (saves `null`, highlighted without an override).

## 2026-12-04

- Browse page: "Hanteringsläge" is now a manager-only third view (`?view=manage`) in the Lista/Rutnät toggle and "Visa arkiverade" moved into the filter panel; the leftover manager row is gone.

### SMTP sender name, IP-relay support, and test-applies-config

See [notifications.md](notifications.md) for the SMTP design.

- **Per-group SMTP without a password**: a stored `smtp_host` takes precedence even with no stored key; an empty username means no auth (IP-authenticated relays). Sender display name via migration `00031_notification_from_name.sql` and `SMTP_DEFAULT_FROM_NAME`.
- **Test applies config**: manager-only `POST /api/v1/group-settings/smtp-test` persists the config only after a successful test send; the UI has no separate SMTP Save button. `PUT /group-settings` is now a partial update so saving one section never resets another.

### Notification settings review pass (2026-12-04)

- `PUT /group-settings` no longer accepts SMTP fields (ignored like unknown JSON); SMTP is written only by `POST /group-settings/smtp-test` after a successful send. The demo-mode SMTP check on PUT is gone (smtp-test still returns `smtp_not_allowed_in_demo`).
- Removed the legacy `POST /me/test-email` endpoint, fixed a stored SMTP password being reused for a changed host or username, dropped the unused `base_url_updated_by/at` columns, and trimmed duplicated docs.

## 2026-12-03

### Per-group custom notification domains

See [custom-domains.md](custom-domains.md) for the design, verification rules and operator checklist.

- **Schema and resolution**: migration `00030_group_base_url.sql` adds `base_url` and verification state to `group_settings`; notification links use the custom URL only while it is verified and fall back to `APP_BASE_URL` otherwise.
- **Verification and alerts**: `api/internal/domains` probes `https://<host>/api/health` for the deployment's `INSTANCE_ID` (startup + daily), falls back after three failures and sends throttled admin alerts for failing active/primary domains.
- **Operation**: managed by platform admins via `set-group-base-url` / `init-group --base-url`; managers see a read-only status card. The web proxy now lets `/api/health` and `/api/v1/public/*` through without a session.

### Contact grouping, share trace, broken-link deep links, settings polish

- **Contacts grouped per team**: `GET /group-settings/contacts` now returns `{"teams": [...]}` with each manager-level team's `notification_email` and nested `members`. Every manager team is included, even with no shared address or no members; demo mode filters members to seeded personas but leaves teams unfiltered. The footer contact modal expands members per team and opens the existing user info card, which shows the contact address under a Contact heading.
- **Share changes in the booking thread**: adding or removing a booking share logs a `shares_changed` booking event (migration `00027`), merged for the same actor within 10 minutes with add/remove of the same target collapsing to its net effect, with the change list in `metadata` and a rendered summary in `message`. It is visible to anyone with view access and sends no notification. The booking detail reloads the thread after a share change.
- **Broken links deep-link to the article**: broken-link rows now carry `article_id` (the oldest matching article, `null` when all copies are gone). Kårinställningar renders responsive cards and links the article name to `/articles/{id}/edit`, falling back to `/browse?search=<product>` when there is no id. New indexes support the broken-links list and representative lookup (`00028`), plus a GIN index on `users(team_ids)` for membership checks used by contacts and notifications (`00029`).
- **Settings load**: `/settings` resolves `parent()` first, then all six API calls (locations, categories, teams, notification prefs, group settings, broken links) in one `Promise.all` instead of serializing the manager-only calls afterwards. No user-visible change.
- **Image empty state and picker hint**: `ImageUpload` shows a "No images yet" explainer when an article has none (images are shared per product and location) and the upload/browse buttons are translated. The share chooser notes that only people who have signed in can be found by name.
- **Dev reload speed**: Paraglide now uses `outputStructure: 'locale-modules'` instead of one module per message key. The generated message files dropped from 1,059 to 3, and the `/settings` dev module graph from roughly 1,100 modules to 30, removing the multi-second full-reload stall. Production client size is unchanged (3.3 MB), and `svelte-check`/build/smoke all pass.

## 2026-12-02

### Pre-release completion: booking sharing, CSV round-trip, contacts, v1

- **Booking sharing** (`booking_shares`, migration `00026`): a booking can be shared with users or teams, with permission `edit` (Kan ändra) or `view` (Kan bara se). Ownership never changes; the booking still belongs to its owner and primary team. View/edit/manage access split, primary-team approval resolution, share and user-search endpoints, and the Delad med ("Shared with") UI. See [booking-sharing.md](booking-sharing.md). Commits `5387430`, `6199852`.
- **CSV round-trip**: server-side import-compatible export, preview/confirm import with per-row duplicate actions, settings UI, updated help text and guide. The legacy one-shot import was removed. See [csv-roundtrip.md](csv-roundtrip.md). Commits `8980a61`, `901e529`, `a5d7a05`.
- **Contact surfaces**: logged-in footer with guide + contact modal, group manager contacts endpoint, `ADMIN_EMAIL` scoping, `/join` system contact and `init-group --contact-email`. Commits `6cb7f9c`, `a063770`.
- **Print-friendly pickup list** on booking detail: `c77acc9`.
- **Logged-out language switcher** on `/welcome`, `/join` and `/gdpr`: `5315ff0`.
- **API v1**: `/api/v0` → `/api/v1` across code, tests, scripts and living docs, and the release gate updated: `db4cc65`.
- **Fixes**: rejected bookings now reserve their items in availability (`8261f9e`); functional guide TOC anchors, issue reporter/assignee profile cards, translated booking event labels and blocked-item expected return date (`1b0e524`); guide updated for all shipped booking and CSV behaviour (`028307b`).

### Backlog cleanup - verified resolved items

Several backlog entries were verified against the current code and removed as already done:

- **Copy booking** - `CopyBookingModal.svelte` is wired into the dashboard, booking detail, and bookings list; it sets title/unit/dates before conflict-checking. Details in `pre-release.md`'s "Copy booking flow".
- **Date-change conflict UX** - `BookPage.svelte` populates `conflictingIds` from the API's `article_ids`, and `BookingItemsList` highlights each conflicting row with the remove-item hint.
- **Date change with items in cart** - the same revalidation path now handles the 409 and lets the user remove the marked items; date inputs are no longer disabled once items are added.
- **Stale drafts with items** - superseded by the auto-archive group settings (`draft_archive_days` / `rejected_archive_days`) and the 24h advance warning.
- **Personal notification email override** - `users.notification_email` (migration `00011`), the update/clear queries, the settings UI, and the `UserInfoCard` fallback are all in place.
- **Personal booking deprecation** - booking list queries join `users` for `creator_name`, and `BookingCard` shows it on personal bookings.
- **GChat key management integration tests** - `gchat_test.go` covers POST/DELETE of the key, listing spaces, and linking/unlinking a team space.
- **svelte-check Node compatibility** - `svelte-check` is `^4.x` on Node 24+ (the Docker image uses Node 26) and the project checks cleanly, so the Node 18 / vite-plugin-svelte 7 failure no longer applies.

## 2026-11-30

### Booking edit form after abandoning create mode

The `/book` page now renders its create/edit implementation in a child component keyed by the booking id. Switching from the create form to editing an existing booking therefore remounts the form with the server's booking data instead of reusing empty create-mode state. Edit fields also initialize directly from the loaded booking, so the form is populated before effects run.

## 2026-11-27

### Equipment filters and views

The equipment page now shares its filter/view model with the issues page: all state lives in the URL, the collapsible panel carries chips for multi-select category, location and status plus approval and availability filters, and grouping (category/location/none), sorting (name/approval/category/location) and list/grid views are switchable. Inventory browsing shows every non-archived status, including lost, while an active booking defaults the approval filter to items pre-approved for that booking's team (none always, low for trusted+, never high); managers and other inventory browsers start on "All". Availability filtering uses an inventory date picker (today by default) in inventory mode and the cart's date range in booking mode; the API's `is_available_on` field treats draft and submitted reservations as blocking, matching the add-item path. Grid cards are square and use a server-generated `_square.webp` (blurred cover fill), with the title and the non-redundant category/location line below the image, an approval dot and the quantity/individual availability count on the image, and an explicit image zoom button for the cover. Full approval wording and both category/location are in the details. Details open in a full-width panel directly below the clicked row, with the card overlay hidden and the first/card image skipped in the gallery. Square images reuse their existing thumbnail instead of generating a duplicate variant. Print produces a grouped inventory sheet and CSV exports one row per physical article. The API's article list endpoints now accept multiple category and location IDs.

## 2026-11-24

### Article links with health checking

Articles can now carry links to user guides, repair manuals and similar resources. Links are scoped to the product type (same `commercial_name`, else `common_name`) like description/instructions, so every copy and location shares one set. Creating another copy adds links without wiping the set; renames only move them when the old type disappears and the new one has no links (merges keep the target's links); deleting the last copy removes them. Each link has a free-text short label, an http(s) URL and `public`/`trusted` visibility, and editing uses the group's configured `article_edit_role`. Article, availability and booking-item responses include only the links the caller may see, while editors fetch the full set to avoid deleting trusted links. A hardened background checker (daily; 10 minutes in dev, plus "Check now") never records canceled runs, reports checked/total/truncated, and Kårinställningar shows failing links so managers can mark an expected failure (e.g. bot-blocked 403) as working, with an undo - it becomes active again only if the failure changes. See [article-links.md](article-links.md).

## 2026-11-22

### Organisation types: districts as tenants

Scoutrustning now supports Scoutnet organisations other than kårer. A tenant (`groups` row) records `org_type` and `scoutnet_id`; existing groups keep their raw Scoutnet group number as `id`, while other entity types use a prefixed key (`district:111`) because ScoutID's ID namespaces are separate. The auth middleware parses all memberships entity types (`groups`, `districts`, `regions`, `organisations`, `corps`, `networks`, `projects`) and resolves each via `TenantKey(type, id)`. Higher-level entities have no name in ScoutID, so the locally stored `groups.name` is used, and district roles (which have no translated name) auto-create teams from a humanised role key. `init-group` (alias `init-org`) gained `--org-type`/`--org-id`, `/join` offers groups and districts and validates the `(type, id)` pair, `/me` exposes `group_type` and typed `groups[]`, and the switcher shows the type. UI copy now uses "organisation" as the umbrella term. No child-table migration was needed. See [organisation-types.md](organisation-types.md).

### Booking item-change notifications on resubmit

Editing a pre-checkout booking now returns it to draft, so the next submission is the right moment to tell everyone what changed. Each `submitted` booking event stores a snapshot of item types (commercial name + location + count) in its metadata. On a resubmission, the server compares the snapshot with the current items and sends a `booking_items_changed` notification with net additions and removals, one row per item type. The diff is threaded into the same per-booking email/GChat thread and sent to the same audience as that submission's normal notifications: managers when approval is required, otherwise team + managers. Both email and GChat render a concise diff (added/removed sections); the email reuses the booking template with the full item list and comment history omitted. No notification is sent when nothing changed, on a first submission, or for legacy submitted events without a snapshot. The event is configurable in notification settings and defaults on.

### Pre-checkout edits and pickup completion

Editing a submitted, approved or confirmed booking now returns it to draft via `POST /bookings/{id}/reopen` (also called implicitly by update/add/remove item). Items stay reserved because draft is a reserving status, and the user must resubmit. A `reopened` booking event records the previous status in `metadata.from`; rejected bookings keep their original behavior so the manager's rejection reason stays as the last event. The `/book` edit page activates the cart for all pre-checkout statuses and waits for the reopen before linking to browse, so "Lägg till utrustning" no longer strands the user. `picked_up` bookings are unaffected by the edit downgrade.

A `picked_up` booking whose items are not all collected is labelled "Utlämning pågår" / "Pickup in progress" in list and detail badges. This is derived in the UI from item progress (`all_picked_up` from list queries, loaded items on the detail page), not a new database status.

New `POST /bookings/{id}/finish-pickup` lets a leader close a partial pickup. Uncollected items become `not_picked_up` (migration 00023), which releases their reservation and hides them from the return checklist; collected items keep the normal return flow. Availability, swap, delayed and return-completion queries were updated to ignore `not_picked_up` items. A `pickup_finished` event records how many items were released. Tests cover release, return completion, event logging, the no-picked-items error and cross-team access control.

## 2026-11-14

### Edit issue details (description, severity)

Issue reports could only change status and get comments; a wrong description or a misjudged severity could not be corrected. The issue page now has a **Redigera** button with an inline form for description and severity. The article cannot be changed.

- `PUT /issues/{id}` accepts `severity`. Editing details is allowed for the reporter and `issue_resolve_role`, only while the issue is `open`/`in_progress` (`409 issue_not_editable`).
- The title is no longer editable at all (`title` was previously accepted by `PUT` from any group member). It is an aggregate of article and severity (`issue_title`, `"<name> - <severity>"`), built by `issueTitle` in `Create` and regenerated by `regenerateIssueTitle` on every details edit: name from the linked article(s), language from the existing title (fallback: request language).
- A severity change re-derives the linked articles' condition with the existing `reapplyDerivedStatus`, so `usable` → `unusable` takes the article out of booking and back again.
- New event type `details_changed` (migration `00021`), metadata `{"changes": {"<field>": {"old", "new"}}}` for description/severity, rendered as one line per field. The derived title change is not logged.
- `GET /issues/{id}` returns `can_edit`, so the UI shows the button only to people who may use it.
- The current description is now shown at the top of the issue page. The first comment event still holds the original report text and its images.
- Tests: `TestIssueFlow_EditDetails` (edit, title regeneration both ways, `title` in body ignored, article condition, event log, validation, access control, multi-tenancy, locked when resolved) and `TestIssueFlow_EditKeepsTitleLanguage`.

## 2026-07-09

### Paraglide v2 migration

`@inlang/paraglide-sveltekit@0.16.1` (deprecated upstream, see `docs/implementation/BACKLOG.md`'s "Migrate Paraglide to v2" entry) replaced with `@inlang/paraglide-js` v2 used directly - the SvelteKit-specific adapter is no longer needed under v2. See [i18n.md](i18n.md) for the current architecture.

- `project.inlang/settings.json`: `sourceLanguageTag`/`languageTags` → `baseLocale`/`locales`, pathPattern placeholder `{languageTag}` → `{locale}`. Same underlying files (`api/internal/i18n/messages/{sv,en}.json`).
- `vite.config.ts`: `paraglide-sveltekit/vite` → `paraglideVitePlugin` from `@inlang/paraglide-js`, with an explicit `strategy: ['cookie', 'baseLocale']` and `cookieName: 'paraglide_lang'` - preserves the existing cookie-only, no-URL-prefix behavior exactly.
- `hooks.server.ts`: `i18n.handle()` replaced with `paraglideMiddleware()` (from generated `$lib/paraglide/server.js`) in the same position in the handle `sequence()`. `app.html`'s hardcoded `<html lang="sv">` changed to `<html lang="%lang%">`, filled in by the middleware's `transformPageChunk`.
- `+layout.svelte`: `<ParaglideJS>` wrapper and `i18n.ts` import removed entirely - v2 has no wrapper component, locale is request-scoped via `AsyncLocalStorage` set up by the middleware.
- Deleted `src/lib/i18n.ts` (the `createI18n(...)` setup). `src/lib/msg.ts`'s dynamic `m[key]()` lookup pattern needed no changes.
- **Verification note:** confirmed the core mechanism (cookie → per-request locale → `m.key()` resolution) directly by calling the generated `paraglideMiddleware` with fake `Request` objects carrying different `paraglide_lang` cookies, since scripting a full Keycloak OIDC login for an end-to-end curl check wasn't practical. Also hit a red herring while verifying in the dev container: `docker-compose.override.yml`'s anonymous `/app/node_modules` volume survives `docker compose up --build`, so the running dev container kept the pre-migration `node_modules` until the volume was explicitly removed and the container recreated - not a code issue, just a gotcha for anyone rebuilding this container after a dependency change.
- **Real bug found and fixed:** the web dev container has no route to `api/internal/i18n/messages/*.json` at all - `docker-compose.override.yml` only bind-mounts `./web:/app`, so `project.inlang/settings.json`'s `pathPattern` (`../api/internal/i18n/messages/{locale}.json`, resolving to `/api/...` inside the container) pointed nowhere. This is pre-existing, not introduced by this migration - under the old `paraglide-sveltekit`, a failed/skipped compile silently left whatever compiled output already existed on disk (inherited via the bind mount from a host-side `pnpm dev`/`pnpm build` run) untouched. Under v2, a cold start of the dev server (e.g. any container restart) actively recompiles and overwrites that file with an empty result when the source is unreachable, hard-crashing every page (`m.key is not a function`) instead of degrading silently. Fixed by adding `./api/internal/i18n/messages:/api/internal/i18n/messages:ro` to the `web` service in `docker-compose.override.yml`, so the container can compile from source like the host can.
- `pnpm run build`, `svelte-check` (0 errors/0 warnings), Go integration suite, and `smoke-test.sh` (7/7) all pass. Manually verified logged in via Keycloak in the running dev stack.

## 2026-07-08

### Delayed return - conflict handling (auto-swap, notification, frontend)

Full design and decision log in [delayed-return-swap.md](delayed-return-swap.md). When an item a booking is waiting on isn't available (still out past its own booking's end_date, damaged/broken/missing at return time, or a date change on the waiting booking itself creates the conflict), the system now tries to silently substitute an equivalent free unit before ever bothering anyone - and only notifies (naming the affected item, never the other booker) if no substitute exists.

**Backend**: `booking_items.expected_return_date` finally persisted (previously validated but discarded). New `handler/booking_swap.go` (`ResolveBlockedItemsForArticle`, `ResolveOverdueSwaps`) wired into mark-as-delayed, the `reported_usable`/`reported_unusable`/`missing` return-status branches, and a nightly pass (folded into the existing cleanup loop) with a 48h grace period so a slightly-late return doesn't lose its item to someone else needlessly. `Update`'s booking-date-conflict path now also swaps before it 409s - which fixes the copy-then-reschedule flow (item 10) for free, no copy-specific code needed. Reused the existing archive-conflict `FindReplacementArticle`/`SwapBookingItemArticleByArticle` queries (parameterized status filter) instead of duplicating them. New `booking_item_blocked` notification event, reusing the generic booking email template unchanged.

**Frontend**: `ReturnChecklist.svelte`'s delay form now previews the next booker who'd be blocked (via a new read-only `GET /bookings/{id}/items/{itemId}/delay-preview` endpoint) before saving; also fixed a previously-hardcoded Swedish warning string to go through Paraglide. Booking detail page shows a warning section when the booking is itself blocked on someone else's overdue item (`blocked_items`, `GetBlockedItemsForBooking` query), linking to the holder via the existing `UserBadge`/`UserInfoCard` components.

## 2026-05-24

### Notifications - post-review refactor (send.go + group_settings)

Addressed all open items from the notifications code review (`docs/implementation/notifications-review.md`). See that doc for the full resolved list.

**`send.go` duplication removed**: Extracted `sendBookingToTeam` (used by `SendBookingConfirmed` and `SendBookingCancelled`); replaced `issueBroadcastTexts` + `issueBroadcastEmail` (two independent `fetchIssueEmailData` calls) with a single `issueBroadcastData` returning `(msg, opener, detail)`; extracted `langOrDefault(pgtype.Text)` used by all three `from*Row` helpers.

**`teamIDStr` → `formatUUID`**: Renamed across `prefs.go`, `send.go`, `scheduler.go` - the old name implied team IDs but the function was used on booking and issue UUIDs too.

**`Update` handler atomicity**: `GroupSettingsHandler` now holds `Pool *pgxpool.Pool`. The `Update` method wraps `UpsertGroupSettings` + `UpdateSmtpSettings` in a single `pgx.Tx` - both writes commit or roll back together.

**SMTP masked value stored at write time**: Migration `00012_smtp_key_masked.sql` adds `smtp_key_masked TEXT NOT NULL DEFAULT ''`. Computed once via `crypto.MaskKey` when the key is written; `settingsToResponse` reads from the column directly - no decrypt on every GET.

Newest first.

---

## 2026-05-04

### feat/notifications branch - pre-merge fixes

Resolved all issues identified in the branch review (`docs/implementation/notifications-branch-review.md`).

**Critical - personal notification prefs end-to-end fix**

The Phase 3.6 JSONB shape (`{personal_email_policy, gruppkanal}`) was implemented in the backend but `PutMe` still accepted and stored the old `{email: bool}` per-channel format, silently discarding every user preference write. Fixed:

- `PutMe` in `notification_prefs.go` now accepts `map[string]*PerEventPrefs` (null removes user override for that event), matching the same format as the team/group settings endpoints.
- TypeScript `NotificationPrefs` type updated from `Record<string, Record<string, ChannelPref>>` to `Record<string, ResolvedPref>` where `ResolvedPref = {policy, source, default_policy}`.
- Profile page helpers (`notifEnabled`, `teamEventRadio`, `toggleNotif`, `setTeamEventRadio`) updated to read and write the new shape.
- `notification_prefs_test.go` fully rewritten - all 8 subtests pass against the live DB.
- Stale pref format in `scheduled_notifications_test.go` updated (`{"email":false}` → `{"personal_email_policy":"never"}`).
- Stale `gchat_webhook_url` reference removed from `inventory_test.go` (column dropped in migration 00009).
- GChat code review: booking events are fully wired; issue events have no GChat broadcast path and GChat key management endpoints lack integration tests - documented in `docs/implementation/notifications-phase35.md` and `docs/implementation/BACKLOG.md`.

**High - dead code removed**

`sendTestEmail` (unexported, never called in `send.go`) deleted along with its stale `html` import.

**Medium**

- Reminder deduplication: `sendReminderForBooking` now calls `HasNotificationBeenSent` before sending, preventing double-sends on server restart at the reminder window (mirrors the overdue-alert path).
- Migrations 00009 and 00010 now have `-- +goose Down` stub sections so `goose down` no longer errors.
- Unchecked `LogNotification` error in `scheduler.go` made consistent with `_ =` (all other call sites).

**Low - cleanup**

- `ResolvePrefs` signature simplified: removed unused `channels []string` and `isManager bool` parameters; call site in `GetMe` updated.
- `var timeNow = time.Now` and its `time` import removed from `template.go`.
- Empty `web/gchat-manager-guide.md` deleted.
- `docs/API.md` updated to document the current `PUT /me/notification-prefs` and `GET /me/notification-prefs` shapes.

---

## 2026-04-24

### Notifications - Steps 1-6

See [notifications.md](notifications.md) for the full design.

Steps 1-6 of the notification system are complete. Steps 7+ (actual sending, scheduled jobs, group defaults UI) are pending.

**Step 1 - Migration**: `users.max_access_level`, `users.notification_prefs` (JSONB), `group_settings.smtp_host/port/tls/user`, `group_settings.notification_defaults` (JSONB), `notification_log` table. (`migrations/00005_notifications.sql`)

**Step 2 - Group members API**: `GET /api/v0/users?access_levels=trusted,manager` - manager only. Demo mode protection: only persona IDs returned when `DEMO_MODE=true`. `GET /group-settings` now includes `notification_channels: ["email"]`.

**Step 3 - Issue assignee API**: `POST /api/v0/issues/{id}/assignees` and `DELETE /api/v0/issues/{id}/assignees/{userId}`. Assignment and removal each create an `issue_events` row with `event_type = "assignment"` and `metadata.action = "added"|"removed"`. Returns 409 on duplicate assignment.

**Step 4 - Assignee picker UI**: Issue detail page. Managers see chips with remove buttons plus a searchable "Tilldela" dropdown loaded from `GET /users`. Non-managers see read-only chip list. Access level shown in Swedish below each name.

**Step 5 - Preference data layer + API**: `internal/notifications/prefs.go` - event key constants, `systemDefaults`, `ResolvePrefs`, `IsEnabled`. Five endpoints: `GET/PUT/DELETE /me/notification-prefs` and `GET/PUT /group-settings/notification-defaults`. Partial merge on user PUT; full replacement on group PUT. `source` field (`user`|`group_default`|`system_default`) returned on GET.

**Step 6 - Preference UI**: "Notiser" section on the profile page. Semantic table with Bokningar/Ärenden groups. Columns driven by `notification_channels` from group settings (auto-adds new channels). Manager-only rows hidden for non-managers. `issue_assigned_to_me` is a locked informational row. Inheritance hint shown when source is not `user`. "Återställ till standard" resets and re-fetches. Toggles update immediately via `PUT /me/notification-prefs`.

---

## 2026-04-20

### Pickup / return flow revamp

See [pickup-return-revamp.md](pickup-return-revamp.md) for the full design doc.

Fixed 13 UX and state-management bugs in the pickup/return flow, plus 5 simplification proposals.

**Backend changes:**

- `UpdateItemPickup` no longer auto-reverts the booking to `confirmed`/`approved` when all pickups are undone. Once in `picked_up`, the booking stays there until cancelled or returned (Issue 3).
- `PUT /bookings/{id}` (metadata update) now blocks edits when status is `picked_up`. Item-level add/remove still allowed. Prevents the approval re-trigger bug when editing a picked-up booking (Issue 4).
- Removed `pre_pickup_status` column from `bookings` table (migration `00003_drop_pre_pickup_status.sql`). Removed the three sqlc queries (`SetPrePickupStatus`, `GetPrePickupStatus`, `NoItemsPickedUp`) and updated generated code (Proposal B).

**Frontend `+page.svelte`:**

- Lifted `reload()` into the parent page. Both checklists receive `onUpdate: () => Promise<BookingItem[]>` instead of doing their own `api.getBooking` calls. Parent owns a `reloading` flag; poll skips if a reload is in flight (Issues 13, Proposal C).
- Added `pickupStarted` flag - keeps the pickup checklist visible even if a poll returns an unexpected status (Issue 5).
- "Redigera" button hidden for `picked_up` bookings; replaced with a hint linking to `/browse` (Issue 4).
- Removed the "Personlig bokning" label - nothing shown when no team or external name (Issue 6).
- "Starta återlämning" always shown when booking is `picked_up` - no longer gated on `anyPickedUp` (Proposal E).

**Frontend `PickupChecklist.svelte`:**

- Quantity groups now split by status category: `ok` (count picker), `reported_usable` (amber, expandable with issue title/description/severity, "Hämtad ändå" + "Ta bort från bokning"), `reported_unusable` (red, disabled) (Issue 1).
- Partial pickup state visible mid-flow: "X / N st hämtade" shown as soon as any item is picked, picker remains to adjust (Issue 2).
- `markQuantityGroup` now uses the return value from `onUpdate()` directly for the stale-items bug fix (Issue 7).
- Removed `loadExtraAvailability` and the `max` cap - count picker uncapped, API rejects if unavailable (Issue 8, Proposal A).
- Issue detail expand for `reported_usable` rows: fetches `GET /api/v0/issues?article_id=...&status=open` on expand.
- "Ta bort från bokning" option on reported_usable and reported_unusable sub-groups (calls existing `removeBookingItem` per item).
- "Lägg till utrustning" button opens new `AddItemSheet`.

**Frontend `ReturnChecklist.svelte`:**

- `$effect` clears `activeItemId`/`activeGroupKey` when items update externally and the active form no longer has an unhandled item (Issue 9).
- "Slutför återlämning" guarded with `completing` flag - disabled while in flight, prevents double-tap 400 (Issue 10).
- `openGroupForm` always resets `quantityInputs[key_form]` to the current unhandled count (Issue 11).
- `onUpdate` signature changed to `() => Promise<BookingItem[]>` matching parent (Proposal C).
- "Lägg till utrustning" button opens `AddItemSheet`.

**New: `AddItemSheet.svelte`:**

Slide-up sheet for adding items during pickup or return. Article search with 300 ms debounce against `GET /api/v0/articles/availability`, +/- quantity picker, inline availability count, approval level warning. Calls existing `addBookingItems` on confirm (Proposal A).

---

## 2026-04-18

### Issues revamp - frontend (Phase 1 complete)

See [issues-revamp.md](issues-revamp.md) for the full design.

Completes the frontend side of the issues revamp (backend landed 2026-04-17). All 15 implementation steps are done.

**New pages**: `/issues/new` (report form with article search, severity picker, count for quantity-tracked), `/issues/[id]` (detail with event thread, assignees, manager status actions with optional comment).

**Rebuilt**: `/issues` list page - Mina/Övriga sections, "Visa avslutade" toggle. Dashboard - Felanmälan as a primary CTA in the top actions area.

**New/updated components**: `ReportIssueSheet` (reusable slide-up sheet, replaces `ReportIssueForm`), `IssueCard` (rebuilt around `Issue` type, groups quantity-tracked articles and shows "(N st)" count), `ReturnChecklist` (`lost` replaced with `missing`, confirmed broken/missing opens `ReportIssueSheet`).

**Article page**: shows active (open/in_progress) issues via `IssueCard`.

**Browse page**: "Rapportera" button added to quantity-tracked group rows.

**Quantity-tracked count**: `POST /api/v0/issues` accepts `count` - links N article rows from the same group and derives status on each. New `ListArticleIDsInGroup` sqlc query. `ListIssueArticles` now returns `individually_tracked` so cards and detail pages can group rows.

**Bug fixes**: `AddComment` accepted `comment` field but client sent `description` - fixed. Handler now returns full `IssueDetail`. `expand_less`/`expand_more` icons replaced with `▲`/`▼` (not in font subset).

---

## 2026-04-13

### UX revamp - dashboard, floating cart, and real-time item management

See [ux-revamp.md](ux-revamp.md) for the full design doc.

**Dashboard** (`/`): Replaced the tab-based landing page with a full dashboard. Four CTA buttons (Boka, Visa utrustning, Inställningar, Användarguide). Two-column layout (md+) with bookings on the left and issues on the right. Draft bookings activate the cart when tapped. Sections: draft bookings, pending approvals (manager), active bookings, expandable "Visa avslutade", issues I reported, active issues (manager), expandable resolved issues. Footer with group name, user name, and logout.

**Floating cart** (`FloatingCart.svelte`): FAB bottom-right, visible when a draft booking is active in localStorage. Expands into a panel showing items grouped by location, with inline -/count/+ controls and × to remove. "Visa bokning" and "Skicka" actions. Badge shows item count with pop/bump animation. Cart state in `$lib/stores/cart.svelte` with localStorage key `active-booking-id`. Refresh signal so all add/remove operations update the badge live.

**Navigation**: Replaced tab/bottom-bar navigation with a minimal sticky top bar: logo (→ /) + "Hem" and "Bokningar" links, visible on all pages. No bottom bar.

**Browse page - cart mode**: When a cart is active, browse switches data source to `checkAvailability(startDate, endDate)` and shows "X kvar" counts. Inline -/count/+ controls per group. Cart mode banner below top bar. Deactivating cart reverts to normal mode without losing the draft.

**Book page**: Cart management page at `/book?id={id}`. Editable dates, team, notes. Item list grouped by location with -/count/+ controls. "Lägg till utrustning" → `/browse`, "Skicka bokning", "Avbryt bokning".

**Article detail - add to cart**: "Lägg till i bokning" button when a cart is active.

**Item removal priority**: When removing from cart, prioritizes removing reported_usable > under_repair > incoming > ok, keeping best items as long as possible.

**Feedback fixes** (post-launch):
- Submitted bookings excluded from "Aktiva" section (were duplicated in both pending and active)
- +/- controls in booking view
- Badge counter: red, larger, CSS pop/bump animation
- Back navigation: replaced `history.back()` with named destination links
- Issues page: two sections (Mina ärenden / Ovriga ärenden), "Visa avslutade" toggle
- Cart persists cleared on persona switch
- Item names in floating cart linked to article page
- Items grouped by location in cart and booking view, sorted by category then name
- Approval level badges on browse group rows (none: no badge, low: amber with role-aware label, high: red)
- Browse expansion reordered: image - counts/state rows - text descriptions
- Persistent nav links: "Hem" and "Bokningar" on all pages, replaced per-page back arrow

---

## 2026-04-12 (in progress)

### Access levels - schema and CLI foundation

First step of the access levels migration. See [access-levels.md](access-levels.md) for the full design doc.

**Migration consolidation**: All 16 existing migrations consolidated into a single `00001_init.sql`. Old migrations moved to `migrations/old/`. No seed data in migration - moved to `init-group` CLI.

**`units` → `teams` rename**: Table renamed from `units` to `teams`, `unit_claim_mappings` to `team_claim_mappings`, `used_by_unit_id` to `used_by_team_id`. Type values changed from `unit`/`project` to `troop`/`role`.

**New columns**: `teams.access_level` (view/book/trusted/manager), `group_settings.default_access_unknown/troop/role`, `group_settings.image_upload_role` now uses access levels instead of role names, `users.active_group_id` (for future multi-group support).

**`init-group` CLI**: Subcommand of the API binary (`/app/server init-group --group-id 766 --group-name "Mälarscouterna" --manager-claim "group:766:it_manager" --team-name "IT-gruppen"`). Creates group, group_settings, default category, manager team, and claim mapping. Idempotent.

**Teams API**: Route changed from `/api/v0/units` to `/api/v0/teams`. Create accepts `access_level`, `claim_scope`, `claim_id`. New update and delete endpoints. List includes claim mappings per team.

**`role-mapping.json` removal started**: Auth middleware no longer loads role-mapping.json. JWT claim parsing stubbed pending step 3 (auth refactor). Dev persona path unchanged.

Remaining steps: auth refactor (Claims struct with TeamMembership), booking approval refactor, dev personas + seed script, frontend, tests.

---

## 2026-04-09

### Inventory management foundation (Phase 2 Step 2a+2b)

Built the foundation for equipment manager inventory management. See [inventory-management.md](inventory-management.md) for the full design doc.

**Group settings**: `group_settings` table with per-group notification config (email from-address, encrypted SMTP key via AES-256-GCM, Google Chat webhook URL). GET/PUT endpoints, manager-only. Settings UI as "Gruppinställningar" tab on the profile page.

**Location/category CRUD UI**: Reusable `CrudList.svelte` component. Deletion blocked when articles reference the entity (409 with count).

**Article create/edit forms**: Shared `ArticleForm.svelte` with create and edit modes. Create mode supports multi-article creation (count field + editable name list for individually tracked, count-only for quantity tracked). Pre-fill from existing article group via `?from=` query param. New `manager_notes` field (private, amber-highlighted, manager-only). Added `purchase_date` and `purchase_price` to API handlers.

**Article detail page**: `/articles/[id]` read-only view for all users - description, instructions, status, report issue, event history. Manager notes visible only to managers. Edit link for managers.

**CSV import**: Basic import UI on profile page settings tab (uses existing API endpoint).

**API client**: `ApiError` class preserving full response body for richer error messages (e.g. article count on 409).

**Svelte 5 cleanup**: Resolved all pre-existing `state_referenced_locally` warnings and a11y label issues across browse, book, bookings, and return checklist pages. Zero svelte-check warnings. Added rules to prevent regressions.

### Integration tests for inventory management

`TestInventoryManagement` with 6 subtests: group settings CRUD, leader access denied, location/category delete blocked by articles, empty location deletable, article with manager_notes and purchase fields.

---

## 2026-04-07

### Mobile responsiveness overhaul

Fixed horizontal overflow and layout issues across all pages on phone-sized screens. Replaced tables with flex-wrap layouts, made rows and buttons wrap properly, fixed book page sticky bar hidden behind mobile nav. Moved persona switcher to top-right on mobile with scroll support. Removed redundant `manager-it` persona. Fixed user guide not loading by mounting `docs/guide.md` into web container.

### Friendly error for unconfigured groups

Users logging in via ScoutID from a group not in `role-mapping.json` previously got a 500 error (FK violation in UpsertUserMiddleware). Fixed:
- Go API: `UpsertUserMiddleware` detects the group_id FK violation and returns 403 with `"group_not_found"` error key
- Frontend: `parseUserFromSession` now returns `oidcName` when the user is authenticated but their group isn't mapped
- Layout shows a friendly Swedish message: "Din scoutkår är inte konfigurerad" with different text for demo (points to persona switcher) vs production (contact equipment manager)
- Unmapped users are redirected to `/` to prevent page load functions from crashing
- Added `X-Dev-Claims` header support in auth middleware for testing arbitrary claims
- Integration test: `TestAuth_UnknownGroupReturns403`

---

## 2026-04-06

### Demo mode, env generator, and deployment hardening

Built a complete deployment story: `gen-env.sh` generates `.env` for dev/demo/prod modes. Demo mode requires OIDC login but keeps the persona switcher for testing. Production strips all dev features. API port bound to localhost only, SvelteKit proxy strips auth headers from browser requests.

### Swedish usage guide

Added `/guide` page rendering `docs/guide.md` - covers browsing, booking, pickup/return, issue reporting, and role differences. Serves as demo walkthrough in demo mode.

### Mobile layout with bottom navigation bar

Replaced top-only navigation with a responsive bottom bar for mobile. Desktop keeps the sidebar.

### v0.2.0 released

Second release via Release Please. Includes approval flow, demo mode, deployment hardening, and guide.

---

## 2026-04-05

### Three-level approval flow with booking event history

Replaced the boolean `requires_approval` with a three-level model (`none`, `low`, `high`) per article. Project leaders auto-approve `low` items, managers auto-approve everything. Booking events table tracks the full approval conversation (submit → reject with message → resubmit → approve). See spec Phase 2 Step 1.

### Article status refactor - separate condition from booking state

Removed statuses that duplicated booking state (`booked`, `loaned`, `drying`, `new`). Article status now purely represents condition. Availability is always computed from booking data. Added `expected_available_date` for `incoming` and `under_repair` articles. See [article-status-refactor.md](article-status-refactor.md).

### Browse page availability display

Browse page now shows computed availability per article: reserved/loaned indicators with booking info, expected dates for incoming/under repair items. Header counts reflect real-time availability.

### CSV import count column

CSV import supports a `count` column - rows with count > 1 create multiple quantity-tracked articles from a single row.

### Event history limit, draft cleanup, pickup revert

- Article event history supports `?limit=N` with "show all" in the UI
- Background goroutine cleans up empty draft bookings after 48 hours
- ~~Undoing all pickups reverts booking to pre-pickup status via `pre_pickup_status` column~~ **UPDATE (2026-04-20):** This behaviour and column were removed - see pickup/return flow revamp entry.

### Shared test container

All integration tests share a single Postgres container via `TestMain` - each test truncates and reseeds for isolation. Significant speedup.

### Hot reload in Docker

Added `air` for Go API hot reload and Vite HMR for SvelteKit, both working inside Docker Compose.

---

## 2026-04-04

### OIDC authentication with ScoutID

Real JWT validation against Keycloak JWKS in Go API. SvelteKit handles OIDC login via `@auth/sveltekit`. Role mapping from Scoutnet token claims via `role-mapping.json`. Dev persona switcher kept alongside real auth. See spec Phase 3 Step 1.

### Access control, dev persona switcher, and unit/project model

Full role-based access control across all endpoints. Units and projects stored in same table with `type` column. Dev persona switcher with cookie-based role switching. Unit-scoped booking visibility. 6 test suites, 23 subtests.

### Issue reporting via article events

Replaced separate `issue_reports` table with article status + `article_events` audit trail. Any user can report, managers resolve by changing status. See [issues-and-events.md](issues-and-events.md).

### Pickup checklist and return flow

Per-item pickup with swap support. Return flow with status per item (OK/delayed/broken/lost). Partial returns keep booking open. Broken/lost auto-creates issue reports. Quantity-tracked items grouped in UI.

### CI/CD setup

Release Please for automated versioning + changelog. GitHub Actions for Docker image builds. v0.1.0 released.

---

## 2026-04-03

### Initial build - from scaffold to working booking loop

Built the entire Phase 1 in one session:
- Project scaffold (Go API + SvelteKit + Postgres in Docker Compose)
- API foundation: JWT auth middleware, sqlc, test harness with testcontainers-go
- Article CRUD + CSV import from the real Mälarscouterna inventory spreadsheet
- Article browsing with category/location/search filters, grouped by product + location
- Booking flow: create draft, add items with availability checking, submit, cancel, copy
- Location-scoped availability with double-booking prevention
- Booking UI with cart, date picker, booking list, booking detail

## 2026-04-10

### Image upload infrastructure and display (Phase 2 Step 3, partial)

See [images.md](images.md) for the full design doc.

**Image processing pipeline**: `api/internal/images/` package using govips (libvips CGO wrapper). Accepts JPEG, PNG, WebP, HEIC up to 25MB. Strips all EXIF metadata, auto-rotates. Client-side crop via cropperjs with selectable format (landscape 4:3, portrait 3:4, square 1:1). Server validates ratio and produces two WebP variants: source (1920px longest edge, q80) and thumbnail (300px height, q70). On-demand JPEG conversion for download via `?format=jpeg` query parameter.

**MIME detection**: Byte-level content sniffing - `http.DetectContentType` for JPEG/PNG, RIFF header check for WebP, ftyp box brand check for HEIC/HEIF.

**`product_images` table** (migration 00014): Stores per-image metadata (title, description, format, shared flag, attribution). `file_id` separate from row `id` to support shared images referencing the same files on disk. Migration 00015 replaced `name_display` with `attribution_mode` (`first_name`/`full_name`/`custom`) + `attribution_name` for flexible photographer attribution.

**API endpoints**: `POST /images/product` (upload with metadata + crop), `POST /images/product/from-shared` (add shared image to article group), `GET /images/product` (list for article group), `GET /images/product/{id}` (metadata + ref count), `PUT /images/product/reorder` (manager), `DELETE /images/product/{id}` (uploader or manager), `GET /images/shared` (browse cross-group), `GET /images/my` (user's uploads with usage counts), `GET /images/my/{id}/articles` (articles using image), `DELETE /images/my/{id}` (delete own image from all articles), `POST /images/issue` (any user), `GET /images/{uuid}.webp` and `GET /images/{uuid}_thumb.webp` (serve with immutable cache).

**Upload permission**: Controlled by `image_upload_role` group setting (`any`/`leader`/`project_leader`/`equipment_manager`, default `leader`). Added to `group_settings` table in migration 00014.

**Frontend**: `ImageCropDialog` (cropperjs with format switcher), `ImageUploadDialog` (crop + metadata + attribution radio buttons + sharing), `ImageUpload` (upload button on article page), `ImageViewer` (PhotoSwipe lightbox gallery). "Mina bilder" section on profile page shows user's uploads with details (format, date, article links, usage counts, delete).

**Docker changes**: API Dockerfile adds `gcc musl-dev vips-dev` (build) and `vips` (runtime). `images` Docker volume in `docker-compose.yml`, local `./data/images` mount in dev override. `IMAGE_DIR` env var.

**Seed script**: Uploads images from `docs/seed-images/` directory, mapping filenames to commercial names.

**Integration tests**: Upload with metadata, serve WebP/JPEG, delete with ref counting, access control, shared image browsing, format variants.

**sqlc queries**: `InsertProductImage`, `GetProductImage`, `ListProductImagesByIds`, `ListSharedImages`, `DeleteProductImage`, `CountProductImagesByFileId`, `ListProductImagesByUploader`, `ListArticlesUsingImage`, `GetImageUploadRole`, `RemoveImageIdFromAllArticles`, `GetArticleGroupImageIds`, `UpdateArticleGroupImageIds`.

### Browse page manager mode + article detail enhancements (Phase 2 Step 2c, partial)

See [inventory-management.md](inventory-management.md) for the full design doc.

**Browse page links and edit buttons**: All users see article links in expanded view - individually tracked articles get pill-button links on common_name, quantity tracked groups get "Visa artikelsida ›" link. Managers see "Redigera ›" buttons alongside. Consistent link styling: pill-button with › chevron for navigation, underline text for in-page actions (Rapportera, Historik).

**Manager mode toggle**: "Hanteringsläge" checkbox (session state, manager only) with "Skapa artikel" button. Checkboxes per group and per article for bulk selection (state management done, toolbar UI remaining).

**API - bulk operations**:
- `PUT /articles/bulk` - bulk status change, location move, archive with conflict detection + auto-replacement in active bookings
- `POST /articles/group-count` - atomic count adjustment for quantity tracked groups, logs single `count_changed` event, protects representative (oldest article never archived)
- `PUT /articles/{id}?group=true` - applies shared fields to all articles in a quantity tracked group
- `GET /articles/{id}/group-events` - aggregated event history across all articles in a group

**Article detail page - quantity tracked support**: Detects quantity tracked groups and shows status summary (e.g. "42 OK, 3 under reparation"), aggregated purchase info (unique dates/prices across group), and collapsed group events (consecutive same-type events within 60s shown as "Bokad ×3"). Report issue available for all article types.

**Edit form - three layouts**:
- Individually tracked: blue "Gemensamt" section (shared fields) + neutral "Enskild artikel" section (per-item fields)
- Quantity tracked (`?group=true`): single blue box with all fields + count
- Create: flat layout (unchanged)

**Shared field propagation**: Saving an individually tracked article auto-propagates description, instructions, manager_notes, and category_id to all siblings with the same commercial_name. Approval level and location are per-item (different locations may need different approval rules).

**Name validation**: Warning when common_name doesn't start with commercial_name.

**CSV import**: Now reads `instructions` and `manager_notes` columns. Example CSV enriched with realistic descriptions, instructions, manager notes, and rum/lage data.

**Terminology**: "Materialare" → "Utrustningsansvarig" across all UI.

**Cleanup**: Extracted shared `$lib/labels.ts` module - `statusLabels`, `statusColors`, `approvalLabels`, `eventTypeLabels`, `eventTypeColors` - replacing duplicated constants across browse, article detail, issues, and ArticleEventHistory. Removed unused SQL queries (`GetOldestArticleInGroup`, `ListArticlesByGroup`). Removed unused `onCountChange` prop.

**Bug fix**: Quantity tracked count change from edit page wasn't working - `goto('/browse')` in `onSubmit` aborted the async chain before `onCountChange` ran. Fixed by consolidating the full save sequence (update article + count change + navigate) in the edit page's `handleSubmit`.

**Migration**: `00012_count_changed_event.sql` - adds `count_changed` to the `article_events` event_type check constraint.

**Integration tests**: `TestBrowseManagerMode` with 9 subtests: bulk status change, bulk location move, leader access denied, group count increase (with event verification), group count decrease, group update applies to all, shared field propagation (including approval_level NOT propagating), group events aggregation, count change via edit page flow, leader access denied on group-count.

**Browse page - expandable info**: "Visa info ▼" toggle in expanded view shows description, instructions, and manager notes (amber box, manager only). Shared across both individually and quantity tracked groups via Svelte 5 render snippet.

**Browse page - inline count field**: Quantity tracked groups show an "Antal" number input in the expanded view (manager only). Submits on change via the group-count API.

**Article detail - comment input**: Text input + "Spara" button above the history section. Calls `POST /articles/{id}/events` (new endpoint, returns 204). History refreshes immediately after adding (key-based re-render for individually tracked, explicit reload for quantity tracked). Notes excluded from event collapsing - comments always show individually.

**Group edit - per-physical-item list**: Expandable "Visa enskilda artiklar (N st)" section below the form showing each physical item with status badge, purchase date, and purchase price.

**Fixes**: Report issue form wraps on narrow screens. "Anteckning" → "Kommentar" in event type labels and input placeholder.

**Bulk actions toolbar**: Manager mode toolbar with status change (ok/under repair/lost/archive), location move, and approval level dropdowns. Comment input appears for status/location changes. Per-article checkboxes in individually tracked expanded view. Archive option hidden when quantity tracked groups are selected (use count field on edit page instead). Events logged with comment for all bulk operations.

**Browse page cleanup**: "Visa arkiverade" moved to manager-only row with "Hanteringsläge". Badge shows available/nonArchived count (archived items excluded). Removed inline count field from browse - count changes only on edit page where per-item list is visible. "Inköpspris per styck" label on create form.

**Backlog additions**: View-only access tier, smarter count decrease on edit page, duplicate article name checking on create, per-item editing on count increase.

## 2026-04-11

### Shared image browser + image metadata editing (Phase 2 Step 3 continued)

See [images.md](images.md) for updated step tracking.

**Shared image browser** (`SharedImageBrowser.svelte`): Modal with search (debounced 300ms), 2/3/4-column responsive grid, potential match indicator (green "Match" badge, sorted to top), expandable description per card. Two-phase flow: browse → confirm with editable title (pre-populated as `{commercialName} {index}`) and description (pre-populated from original). Wired into `ImageUpload` as "Bläddra" button alongside "Ladda upp".

**Shared image deduplication**: `ListSharedImages` SQL query uses `DISTINCT ON (file_id)` to show one entry per physical image, preferring the current group's row.

**Image metadata editing**: New `PUT /images/product/{imageId}` endpoint (uploader or manager). `UpdateProductImage` sqlc query. `ImageViewer` shows "Redigera" link per image when user has permission (manager: any image, user: own images). Full-width inline edit form with title, description, attribution ("Fotograf"), and shared checkbox. Editable from article detail page, article edit page, and profile "Mina bilder".

**Attribution always stored**: Attribution radio buttons moved out of the sharing conditional in upload dialog - always visible as "Fotograf". Attribution is saved regardless of shared flag. Shown on article page, edit page, shared browser, and fullscreen - not on inventory browse or booking pages.

**PhotoSwipe improvements**: Fullscreen caption now shows title + description + attribution (was title-only). Correct initial dimensions via `data-pswp-width`/`data-pswp-height` attributes derived from format metadata (landscape 1920×1440, portrait 1440×1920, square 1920×1920) - eliminates layout shift on open.

**ImageViewer `showMeta` prop**: Controls whether attribution and edit buttons appear below thumbnails. Metadata is always fetched when `commercialName`/`locationId` provided (for fullscreen captions). Article detail + edit pages pass `showMeta`; browse page does not.

**Crop dialog mobile fix**: Format buttons (Liggande/Stående/Kvadrat) and Beskär button moved from top bar to bottom bar, preventing overlap with persona switcher on phones.

**API client additions**: `SharedImage` type, `listProductImages`, `listSharedImages`, `addFromShared`, `updateProductImage`.

**`ListProductImages` response**: Now includes `uploaded_by` field for frontend permission checks.

## 2026-04-22

### i18n - Swedish and English (Phases 1–5)

Full internationalisation system covering both frontend and backend. See [i18n.md](i18n.md) for architecture.

**Foundation (Phase 1)**: Migration 00004 adds `users.language` and `group_settings.default_language`. `api/internal/i18n` package with `T()` and `Supported()` using `//go:embed`. Paraglide-SvelteKit installed with cookie-based language detection (no URL prefixes). Language resolved per request: user preference → group default → `sv`. `/api/v0/me` returns resolved `language`. `hooks.server.ts` activates Paraglide; `+layout.server.ts` sets `paraglide_lang` cookie.

**Backend strings (Phase 2)**: Issue title generation in `issues.go` uses `i18n.T()` with the request's `paraglide_lang` cookie.

**Frontend labels.ts removal (Phase 3)**: `labels.ts` deleted. All status/label maps replaced with Paraglide message calls. Non-translatable Tailwind colour maps extracted to `styles.ts`. `msg.ts` helper for runtime key construction.

**Shared components (Phase 4)**: `ReportIssueSheet`, `AddItemSheet`, `PickupChecklist`, `ReturnChecklist`, `BookingItemsList`, `ArticleEventHistory` fully migrated. All string keys added to `sv.json` and `en.json`.

**Language preference UI (Phase 5)**: `PUT /api/v0/me/language` endpoint. Profile page: personal language select (with note that user-generated content is unaffected) and group default language select in manager tab.

**Dev tooling**: Air watches `.json` files so embedded message changes trigger a Go rebuild. Paraglide Vite plugin watches message files via the inlang project for HMR.

## 2026-12-26

### Booking action log

Every booking-changing action now writes a `booking_events` entry (migration 00035 adds `pickup_started`, `return_marked`, `return_finished`, `copied`). Automatic swaps for delayed items are shown as system actions. See the `booking_events` section of [SPEC.md](SPEC.md).

Long booking logs are collapsed in the thread UI. Entries with a message a person typed (notes, submit, approve and reject messages) stay visible.

### Archive rule on all status changes

The status endpoint, the article edit and quantity count reduction now archive by the same rule as bulk archive, under the assignment lock. The UI lists the blocking bookings.

### Kit change history

Who changed a kit and when, stored in `package_events` (migration 00036) and shown collapsibly in the kit edit form. See [packages.md](packages.md).

### Save a booking as a kit

"Spara som kit" on the booking page creates a kit from the booking's equipment. See [packages.md](packages.md).

### Compare a booking with a kit

"Jämför med kit" shows missing, extra and differing lines and can add what is missing. See [packages.md](packages.md).

### Kits from the article page

"Add to kit" can create a new kit, and a kit's quantity for the product can be changed or removed from the article page. See [packages.md](packages.md).

### Merge bookings

"Slå ihop en annan bokning med denna" on the booking page moves another booking's equipment here and cancels it, with a linked note on both (migration 00037 adds the `merged` event). All or nothing, and never past approval. See "Merging bookings" in [SPEC.md](SPEC.md).

### Booking status and reservation fixes

Status changes run under the assignment lock, released and returned items only take their article back while it is free, a picked-up booking cannot be submitted, and merging restarts the draft archive deadline and notifies managers about a submitted booking. See "Availability" and "Merging bookings" in [SPEC.md](SPEC.md).

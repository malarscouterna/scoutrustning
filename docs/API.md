# API Reference - v1

Base URL: `/api/v1`

All endpoints under `/api/v1` require authentication, except `/api/health` and `/api/v1/public/*` (group logos). In dev mode, use the `X-Dev-Role-Override` header with a persona from `dev-personas.json`.

Endpoints marked 🔒 require `manager` access level.

In demo mode these return `403` `not_allowed_in_demo`, since all visitors share
one group: Google Chat key and spaces, team notification settings, group logos
and `DELETE /me`. `POST /group-settings/smtp-test` returns
`smtp_not_allowed_in_demo`, and `PUT /me/notification-email` is ignored.

---

## Health

### `GET /api/health`
No auth required.

**Response** `200`
```json
{"status": "ok", "instance_id": "e38e1ac48edcd26f2d05bfcfe1cdbb5a"}
```

`instance_id` identifies this deployment and is the marker custom-domain
verification checks. It is omitted when `INSTANCE_ID` is not configured.

### `GET /metrics`
Prometheus metrics in text format. No auth required, but only reachable on the
API port: the web proxy forwards nothing outside `/api/*`.

Besides the standard Go and process metrics:

| Metric | Labels |
|---|---|
| `http_requests_total` | `method`, `route`, `status` |
| `http_request_duration_seconds` (histogram) | `method`, `route` |
| `db_pool_acquired_connections`, `db_pool_idle_connections`, `db_pool_max_connections` | - |

`route` is the route pattern (e.g. `/api/v1/bookings/{id}`), never the actual
path, so the metrics hold no IDs.

### `GET /healthz` (web server)
Answered by the SvelteKit server itself with `200` and the body `ok`, without
login. It does not check the API.

---

## Articles

### `GET /api/v1/articles`
List all articles for the group. Returns joined location and category names.

**Query parameters** (all optional):
- `search` - filter by commercial_name or common_name (case-insensitive substring match)
- `category_id` - filter by a single category UUID
- `category_ids` - comma-separated category UUIDs; takes precedence over `category_id`
- `location_id` - filter by a single location UUID
- `location_ids` - comma-separated location UUIDs; takes precedence over `location_id`
- `status` - filter by status (e.g. `ok`, `incoming`, `under_repair`)
- `mine` - `true` to only show articles linked to the user's bookings or issue reports
- `with_availability` - `true` to enrich each article with current booking context (who has it, when it's coming back)
- `date` - ISO date (e.g. `2026-06-15`), used with `with_availability=true`. Defaults to today. Shows booking state and `is_available_on` as of this date.

When `with_availability=true`, each article includes:
- `current_booking_id` - UUID of the active booking (confirmed/approved/picked_up) overlapping the date, or null
- `current_booking_status` - booking status (`confirmed`, `approved`, `picked_up`), or empty
- `current_booking_end_date` - when the booking ends, or null
- `current_booking_team_name` - name of the team using it, or null
- `is_available_on` - whether the article is bookable for the requested date. This
  also accounts for reservations in `draft` and `submitted` bookings, unlike the
  `current_booking_*` display fields.

Article `approval_level` values:
- `none` - freely bookable
- `low` - trusted and manager teams auto-confirm, book-level teams need manager approval
- `high` - always needs manager approval (including managers themselves)

**Response** `200` - array of articles ordered by category, then commercial name, then common name.

### `GET /api/v1/articles/{id}`
Get a single article by ID.

**Response** `200` | `404`

### 🔒 `POST /api/v1/articles`
Create an article.

**Body**
```json
{
  "commercial_name": "Sibley",
  "common_name": "Sibley 1",
  "category_id": "uuid",
  "location_id": "uuid",
  "status": "ok",
  "individually_tracked": true,
  "approval_level": "none",
  "description": "",
  "instructions": "",
  "place": "Shelf 3",
  "purchase_date": "2024-03-15",
  "purchase_price": "1299.50",
  "manager_notes": "Internal note"
}
```
Required: `common_name`, `category_id`, `location_id`. Status defaults to `ok`. `approval_level` defaults to `none`. `purchase_date`, `purchase_price`, `manager_notes` are optional.

**Response** `201` | `400` | `403`

### 🔒 `PUT /api/v1/articles/{id}`
Update an article. Same body as create.

**Response** `200` | `400` | `403` | `404`

Setting `status` to `archived` follows the rule under `PUT /articles/bulk`: `409` `article_has_active_bookings` when a booking blocks it, and then no field is changed.

### 🔒 `DELETE /api/v1/articles/{id}`

**Response** `204` | `403` | `404`

### Article links

Links (user guides, repair manuals, videos, …) are stored per product type, not
per physical copy: all articles with the same `commercial_name` (or `common_name`
when the commercial name is empty) share one set, matching how `description` and
`instructions` propagate. Renaming the product type moves the links with it, and
deleting the last copy removes them.

Every article in `GET /api/v1/articles` and `GET /api/v1/articles/{id}` includes a
`links` array. Links with `visibility: "trusted"` are omitted unless the caller has
`trusted` or `manager` access. The public shape is:

```json
{ "id": "uuid", "label": "Användarinstruktion", "url": "https://example.com/manual", "visibility": "public" }
```

The same array is included on the grouped `/api/v1/articles/availability`
response and on booking items, so the booking flow shows the same links.

Creating, updating and deleting links requires the group's configured
`article_edit_role` (default `manager`). `POST`/`PUT` accept
`{"label": "...", "url": "https://...", "visibility": "public"|"trusted"}`.
URLs must be http(s), labels 1–120 characters, max 20 links per product type.
`PUT` returns `409` if the new URL already exists on the product type.

Article create/update also accept an optional `links` array (same objects).
On **create** the links are added (upsert), so creating another copy of a product
type never wipes its shared links. On **update** the array replaces the full set,
except when the commercial name changes: links follow a rename only when no other
copy still uses the old name and the new name has no links of its own; otherwise
the old product (or the merge target) keeps its links.

Rename/merge summary:
- Other copies still use the old name → they keep the links; the renamed copy
  shows the new product type's links (possibly none).
- Renaming the last copy to a brand-new name → links move.
- Renaming the last copy into an existing product → the target's links win and
  the old product's links are removed.

### 🔒 `GET /api/v1/articles/{id}/links`
All links for the article's product type, including checker state
(`last_status`, `last_http_status`, `last_error`, `failure_kind`,
`last_checked_at`, `acknowledged`). Requires article edit permission.

**Response** `200` | `403` | `404`

### 🔒 `POST /api/v1/articles/{id}/links`
Add a link (upsert by URL). **Response** `201` | `400` | `403` | `404`

### 🔒 `PUT /api/v1/articles/{id}/links/{linkId}`
Update label/URL/visibility. **Response** `200` | `400` | `403` | `404` | `409`

### 🔒 `DELETE /api/v1/articles/{id}/links/{linkId}`
**Response** `204` | `403` | `404`

### 🔒 `GET /api/v1/group-settings/broken-links`
Links whose latest check failed, active failures first, then acknowledged ones.
Manager only. Each row includes `article_name`, `acknowledged` and `article_id`
for display and deep-linking. `article_id` is the oldest article whose product
type matches the link's scope, so the UI can open its editor directly; it is
`null` when every copy has been removed but the link row has not been cleaned up
yet. `article_name` falls back to the link's `scope_key` in that case.

### 🔒 `POST /api/v1/group-settings/broken-links/{id}/ack`
Mark the current failure as expected ("working for members"). It becomes
`acknowledged` in the list and is no longer treated as active. It becomes active
again if a later check fails differently. **Response** `204` | `403` | `404`

### 🔒 `DELETE /api/v1/group-settings/broken-links/{id}/ack`
Undo an acknowledgement. **Response** `204` | `403` | `404`

### 🔒 `POST /api/v1/group-settings/check-links`
Run the checker now, oldest-checked links first (max 200).
**Response** `200` `{"checked": 4, "broken": 1, "total": 4, "truncated": false}`
`truncated` is true when the run hit its deadline or the group has more links
than the per-run limit.

### 🔒 `GET /api/v1/articles/export.csv`
Import-compatible CSV export for every non-archived article. Manager only
(article edit permission). `Content-Type: text/csv; charset=utf-8`, UTF-8 BOM,
`Content-Disposition: attachment; filename="articles-export.csv"`.

Columns (canonical import contract):

```
commercial_name,common_name,count,description,instructions,manager_notes,location,place,tags,requires_approval,individually_tracked
```

- `tags` is the article's category name (`requires_approval` is the raw
  approval level: `none`, `low`, or `high`).
- Individually-tracked articles get one row each with `count=1` and
  `individually_tracked=true`.
- Quantity-tracked articles collapse to one row per `commercial_name` +
  `location` + `common_name` with `count` = number of non-archived units and
  `individually_tracked=false`. Distinct quantity sets that share a product and
  location but use different `common_name`s therefore stay separate rows. A
  singleton quantity group exports `count=1` + `individually_tracked=false` so
  it re-imports as quantity-tracked.
- Mixed groups emit the individually-tracked articles as their own rows plus
  one aggregate row per quantity-tracked `common_name` subgroup.
- Archived articles are excluded; `status` is not exported.

**Response** `200` (CSV stream) | `403`

### 🔒 `POST /api/v1/articles/import/preview`
Parse a CSV upload (multipart field `file`) and classify each row without
writing anything. Manager only. Locations/categories are resolved but never
created.

**Response** `200`
```json
{
  "rows": [
    {
      "row_number": 2,
      "fields": {
        "commercial_name": "Sibley",
        "common_name": "Sibley 1",
        "count": 1,
        "description": "...",
        "instructions": "...",
        "manager_notes": "",
        "location": "Hajkförrådet",
        "place": "Stora rummet",
        "tags": "Sova",
        "requires_approval": "low",
        "individually_tracked": true
      },
      "status": "duplicate",
      "count": 1,
      "duplicate": {
        "article_id": "uuid",
        "common_name": "Sibley 1",
        "location": "Hajkförrådet",
        "existing_count": 1,
        "changed_fields": ["description"]
      }
    }
  ]
}
```

- Duplicate key: trimmed `common_name` + `location` within the group
  (case-sensitive). A location that does not exist yet cannot match and the row
  is `new`.
- `status`: `new`, `duplicate`, or `error`.
- A row missing `common_name` is `error` with `error: "common_name_missing"`.
  Malformed CSV rows are `error` with `error: "invalid_csv_row"`. Nothing else
  is an error at preview time.
- `existing_count` is the number of non-archived articles matching the key.
- `changed_fields` lists importable fields that differ from the matched
  representative article (`commercial_name`, `description`, `instructions`,
  `manager_notes`, `location`, `place`, `category`, `requires_approval`).

**Response** `200` | `400` (missing file / unreadable header) | `403`

### 🔒 `POST /api/v1/articles/import/confirm`
Apply reviewed rows in one transaction. Manager only. Request body:

```json
{
  "rows": [
    {
      "row_number": 2,
      "action": "create",
      "fields": { "...same shape as preview..." },
      "duplicate_article_id": null
    }
  ]
}
```

- `action`: `create`, `update`, or `skip`.
- `create` resolves or creates the location + category and writes `count`
  units, honoring `individually_tracked`.
- `skip` is a no-op.
- `update` re-validates that `duplicate_article_id` exists in the caller's
  group and still matches `common_name` + `location` at confirm time, then
  writes `commercial_name`, `description`, `instructions`, `manager_notes`,
  `place`, category, and `approval_level`. It never changes `status` or the
  unit count. Quantity-tracked rows (`count > 1` or
  `individually_tracked=false`) apply the shared fields to every non-archived
  article in the group; if the CSV count exceeds the existing count, the
  difference is created as new quantity-tracked units. Counts are never
  reduced.
- Any invalid row rolls back the entire transaction and returns `400` with
  `{"error": "<key>", "row_number": n}`. Error keys:
  `common_name_missing`, `invalid_action`, `invalid_requires_approval`,
  `duplicate_article_id_required`, `invalid_duplicate_article_id`,
  `duplicate_not_found`, `duplicate_mismatch`.

**Response** `200`
```json
{
  "created": 4,
  "updated": 1,
  "skipped": 2,
  "units_added": 2
}
```

`created` counts every article unit created (including units added by an
`update`); `units_added` is the subset added by `update` rows; `updated` counts
update rows applied; `skipped` counts skipped rows.

**Response** `200` | `400` | `403`

### `GET /api/v1/articles/availability`
Check available article counts grouped by commercial_name for a date range.

**Query parameters**:
- `start_date` (required) - ISO date (e.g. `2026-06-01`)
- `end_date` (required) - ISO date (e.g. `2026-06-05`)
- `category_id` - filter by category UUID
- `location_id` - filter by location UUID
- `bookable_only` - `true` (default) hides items with `approval_level` != `none`, `false` shows all

Results are grouped by commercial_name + location. Same product in different locations shows as separate groups. An article without a commercial name is grouped, and returned in `commercial_name`, under its common name, which is also what booking items are added by. Every reserved article is left out of the counts, including those on the caller's own booking.

**Response** `200`

### `PUT /api/v1/articles/{id}/status`
Update article status. Manager-only. Valid statuses: `ok`, `incoming`, `under_repair`, `archived`. The `reported_*` statuses (`reported_usable`, `reported_unusable`, `reported_missing`) are set automatically via the issues system (`POST /api/v1/issues`), not via this endpoint. Use `archived` for confirmed-gone articles. Archiving follows the rule under `PUT /articles/bulk` and can respond `409` `article_has_active_bookings`.

`expected_available_date` is only valid for `incoming` and `under_repair` statuses. When set, the article becomes bookable for date ranges starting on or after this date.

**Body**
```json
{
  "status": "under_repair",
  "comment": "Sent for repair",
  "expected_available_date": "2026-07-01"
}
```
Required: `status`. `comment` optional. `expected_available_date` optional, only for incoming/under_repair.

**Response** `200` (updated article) | `400` | `403` | `404`

### `GET /api/v1/articles/{id}/events`
Get the event history for an article. Returns logged events (status changes, issue reports, resolutions, returns) ordered by most recent first.

**Query parameters** (all optional):
- `limit` - maximum number of events to return. When set, response includes `has_more` to indicate if more events exist beyond the limit.

**Response** `200`
```json
{
  "events": [{"id": "uuid", "event_type": "...", "description": "...", "metadata": {}, "actor_name": "...", "created_at": "..."}],
  "has_more": false
}
```

Event types: `status_change`, `issue_reported`, `issue_resolved`, `count_changed`, `booked`, `unbooked`, `picked_up`, `returned`, `note`.

Events with attached images have `image_ids` (array of UUID strings) in the `metadata` object.

### `POST /api/v1/articles/{id}/events`
Add a note to an article's event history.

**Body**
```json
{"message": "Checked the wiring", "image_ids": ["uuid1"]}
```
Required: `message`. `image_ids` optional array of issue image UUIDs.

**Response** `204`

### `GET /api/v1/articles/{id}/group-events`
Get the aggregated event history for all articles in a quantity tracked group (matched by commercial_name + location). Returns events from all articles in the group, ordered by most recent first.

**Query parameters** (all optional):
- `limit` - maximum number of events to return. When set, response includes `has_more`.

**Response** `200` - same format as `/articles/{id}/events`, with additional `article_name` field per event.

---

### 🔒 `PUT /api/v1/articles/bulk`
Bulk update articles. Supports status change, location move, and archive with conflict detection.

For archive: every booking that reserves one of the articles (`draft`, `submitted`, `rejected`, `confirmed`, `approved`, `picked_up`) is moved to an equivalent free unit (same product type and location) where there is one, with a `swap` event in the booking thread. Without one, a `draft` or `rejected` booking loses the item (noted in the thread), while any other booking blocks the archive: the response has `updated: 0` and lists the `conflicts`, and nothing is changed - no article, booking or other field in the request. The same rule applies to every other archiving path: `PUT /articles/{id}/status`, `PUT /articles/{id}` and a count reduction with `POST /articles/group-count`. Those respond `409` when blocked, with nothing changed:
```json
{"error": "article_has_active_bookings", "conflicts": [{"article_id": "uuid", "article_name": "Tält 1", "booking_id": "uuid", "booking_dates": "2026-06-01 — 2026-06-05", "booking_team": "Yggdrasil"}]}
```
CSV import never archives.

**Body**
```json
{
  "article_ids": ["uuid1", "uuid2"],
  "status": "archived",
  "location_id": "uuid"
}
```
At least one of `status` or `location_id` required.

**Response** `200`
```json
{
  "updated": 5,
  "conflicts": [
    {
      "article_id": "uuid",
      "article_name": "Sibley 3",
      "booking_id": "uuid",
      "booking_dates": "2026-06-05 - 2026-06-08",
      "booking_team": "Yggdrasil"
    }
  ]
}
```

### 🔒 `POST /api/v1/articles/group-count`
Adjust the count of a quantity tracked article group. Creates or archives article records to match the new count. Logs a single `count_changed` event on the representative (oldest) article. Never archives the representative (`409` `cannot_reduce_count`). A reduction archives units no booking holds first, then units held only by draft or rejected bookings; booked units follow the archive rule under `PUT /articles/bulk` and can respond `409` `article_has_active_bookings`.

**Body**
```json
{
  "commercial_name": "Liggunderlag",
  "location_id": "uuid",
  "new_count": 12
}
```

**Response** `200`
```json
{"count": 12}
```
`409` with `cannot_reduce_count` if too many articles are in active bookings to reduce to the requested count.

---

### `GET /api/v1/articles/availability/articles`
List individual available articles for a date range. Used for swap selection during pickup.

**Query parameters**:
- `start_date` (required) - ISO date
- `end_date` (required) - ISO date
- `exclude_booking_id` - ignore date-range conflicts caused by this booking itself (so its own dates don't count against it)
- `exclude_own_items` - default `true`. When `true`, the booking's own current items are also removed from the result (used when offering *new* items to add/swap). Pass `false` to instead revalidate the booking's *existing* items against a date range - e.g. after an edit that doesn't change dates, to confirm none of them have become conflicting.
- `commercial_name` - filter by commercial name

**Response** `200` - array of individual articles with `id`, `commercial_name`, `common_name`, `location_name`, `place`
```

---

## Bookings

### `GET /api/v1/bookings`
List bookings visible to the current user. Leaders see their own bookings, bookings for their teams, and bookings shared with them (directly or through a shared-with team). Equipment managers see all bookings in the group.

Shared bookings are included in the list and are not distinguished from own bookings - there is no share flag or share count in the response.

Access errors are deliberate: a booking ID from another tenant returns `404`, while a booking in the caller's tenant that they cannot access returns `403`. This intentionally hides the existence of other tenants' bookings.

**Response** `200`

### `POST /api/v1/bookings`
Create a draft booking. When `used_by_team_id` is set, the user must be a member of that team (the team ID must appear in their token claims), have at least `book` access in that team and meet the group's booking permission; the same applies when a booking is moved to a team or copied. A personal booking (no team) needs the group's personal-booking permission. Equipment managers are exempt from both checks.

**Body**
```json
{
  "start_date": "2026-06-01",
  "end_date": "2026-06-05",
  "used_by_team_id": "uuid or null",
  "used_by_external": "string or null",
  "used_by_external_contact": "string or null",
  "title": "string"
}
```
Required: `start_date`, `end_date`, `title` (non-empty). `end_date` must not be before `start_date`.

**Date limits** (also applied by `PUT` and `copy`): a `start_date` before today in Sweden (`Europe/Stockholm`) is refused with `start_date_in_past`, except for equipment managers, who may record bookings afterwards. No one may set a date more than 3 years from today, in either direction: `date_too_distant` with `params.years`.

**Response** `201` | `400` | `403` (not a member of the team, or not allowed to book for it)

### `GET /api/v1/bookings/{id}`
Get booking with its items (including article details) and shares. Access: creator, equipment manager, primary-team member, or anyone the booking is shared with.

**Response** `200` | `403` | `404`
```json
{
  "booking": { ... },
  "items": [
    {"id": "uuid", "commercial_name": "Sibley", "common_name": "Sibley 1", "location_name": "Hajkförrådet", ...}
  ],
  "auto_approves": true,
  "archive_deadline": "2026-06-10T12:00:00Z",
  "blocked_items": [
    {
      "booking_item_id": "uuid", "commercial_name": "Sibley", "common_name": "Sibley 1",
      "holder_booking_id": "uuid", "holder_user_id": "3000924", "holder_name": "...", "holder_picture": null,
      "expected_return_date": "2026-06-12"
    }
  ],
  "shares": [
    {
      "id": "uuid", "user_id": "3000924", "team_id": null, "name": "Hanna Yggdrasil",
      "picture": "url | null", "email": "hanna@example.com", "permission": "edit",
      "team_name": null, "team_type": null, "team_notification_email": null
    },
    {
      "id": "uuid", "user_id": null, "team_id": "uuid", "name": "Valborgskommittén",
      "picture": null, "email": null, "permission": "view",
      "team_name": "Valborgskommittén", "team_type": "role", "team_notification_email": null
    }
  ],
  "caller_access": "owner",
  "can_manage_shares": true
}
```
`caller_access` is one of `owner`, `manager` (equipment manager or primary-team member), `edit`, `view`, or `""`. `can_manage_shares` is true for owners, equipment managers and primary-team members only - the same set allowed to add/remove shares and cancel. `can_close` is true when the booking can be closed afterwards (see `POST /bookings/{id}/close`). `auto_approves` is computed from the booking's *primary team* access level, not the caller's own teams.

`archive_deadline` is when the booking will be auto-archived, `null` unless it is a `draft` or `rejected` booking and the group's setting for it is not 0. A draft counts from its creation, or from the latest time it was reopened to draft or had another booking merged into it; a rejected booking from its rejection. The `booking_archive_warning` notification is sent once per deadline, so a new countdown warns again.

`blocked_items` (docs/implementation/delayed-return-swap.md) lists this booking's own items whose `start_date` has arrived but the exact same article is still held, unresolved, by another `picked_up` booking - empty once auto-swap resolves it or the holder returns the item.

### `PUT /api/v1/bookings/{id}`
Update a booking. Allowed on draft, submitted, approved, confirmed, and rejected bookings. Blocked once the booking is in `picked_up` status - use item-level endpoints instead. Access: creator, primary-team member, a share with `edit` permission, or equipment manager.

All fields are optional - only provided fields are updated. `title`, if provided, must be non-empty. The date limits under `POST /bookings` apply only to a date that differs from the stored one, so a booking that has started (or ended) stays editable when its dates are resent unchanged. If dates change, all existing items are re-validated against availability - conflicting items are first silently swapped to an equivalent free unit if one exists (docs/implementation/delayed-return-swap.md decision 7); only items with no equivalent still 409. The edit is atomic: a rejected one keeps the articles, dates and status it had.

Changing ownership - `used_by_team_id`, `used_by_external`, or `used_by_external_contact` - needs the manage set (creator, primary-team member, or equipment manager); an `edit` share cannot move the booking to another team or person. An `edit` share may still send these fields unchanged (the edit form always submits the unit on save), and the new owner must also satisfy the create rules.

**Body**
```json
{
  "start_date": "2026-06-02",
  "end_date": "2026-06-06",
  "used_by_team_id": "uuid or null",
  "used_by_external": "string or null",
  "used_by_external_contact": "string or null",
  "title": "Updated title"
}
```

**Response** `200` | `400` | `403` | `404` | `409` (items not available for new dates, no equivalent unit found)

### `POST /api/v1/bookings/{id}/items`
Add articles to a booking by commercial_name and quantity. Eagerly assigns specific available articles. Allowed on editable bookings (not returned/cancelled). Access: creator, primary-team member, a share with `edit` permission, or equipment manager.

A change to a `submitted`, `approved`, `confirmed` or `rejected` booking returns it to `draft`. With `?during_pickup=true`, sent from the pickup list, a `confirmed` or `approved` booking keeps its status, unless an added article needs approval for the booking's team (or the booking is personal). The same parameter works on `DELETE .../items/{itemId}` and `POST .../apply-package`.

**Body**
```json
{"commercial_name": "Sibley", "quantity": 2, "location_name": "Hajkförrådet"}
```
A `picked_up` booking is never reopened for approval, so only articles with `approval_level` `none` can be added to it: `409 pickup_add_requires_approval` when the request could only be met with articles that need approval.

`location_name` is optional - if omitted, assigns from any location. `commercial_name` is the product type name: for articles without a commercial name it is their `common_name`, as in availability grouping.

**Response** `201` | `400` | `404` | `409` (not enough available)

Every path that assigns articles to a booking (adding items, applying a package, copying, merging, swapping at pickup, a date change, and the automatic swaps) is serialised per group with a transaction-scoped advisory lock, so two of them never hand out the same article.

### `GET /api/v1/bookings/{id}/compare-package?package_id={id}`
How a booking differs from a package. Read only. Access: anyone who may view the booking; the package must be visible to the caller and not archived.

Lines are per product type and location; the booking's `not_picked_up` items do not count.

**Response** `200` | `400 package_id required` | `403` | `404` | `409 package_archived`
```json
{
  "missing":   [{"commercial_name": "Stormkök", "location_id": "uuid", "location_name": "Ladan", "booked": 0, "in_package": 2, "stale": false}],
  "extra":     [],
  "differing": [],
  "matching": 1
}
```
`missing` lines are only in the package, `extra` lines only in the booking, `differing` lines in both with different quantities.

### `POST /api/v1/bookings/{id}/apply-package`
Add an equipment package's lines to a booking. Additive: quantities sum with what the booking already holds. One transaction and one ordinary item change: the booking is reopened to `draft` as for any item edit (only when at least one article was added), and the thread gets one merged `items_changed` event. Items that need approval are added as normal, except on a `picked_up` booking: it is never reopened for approval, so only articles with `approval_level` `none` are added to it (the rule the add-item sheet applies) and the shortfall is reported as `requires_approval`. It takes the same per-group assignment lock as adding items, so it never takes an article another request is assigning. Access: same as adding items (creator, primary-team member, a share with `edit` permission, or equipment manager) and the package must be visible to the caller.

Lines that are stale or have fewer free articles than requested are added as far as possible and reported, never dropped silently.

**Body**
```json
{"package_id": "uuid"}
```

`lines` (optional) chooses what to add instead of every line in full: only the listed lines are added, each with the given quantity, which may be lower or higher than the package's. A line is identified by its product type and location and must be in the package.

```json
{"package_id": "uuid", "lines": [{"commercial_name": "Tält", "location_id": "uuid", "quantity": 3}]}
```

`requested` in the response is then the chosen quantity, and lines left out are not reported. Availability and approval rules are the same as without `lines`: more than is free is added as far as possible and reported. `400 invalid request body` for an empty list, a line given twice, a quantity outside 1-999, or `lines` together with `missing_only`, `commercial_name` or `location_id`. `409 package_line_gone` (nothing added) when a listed line is not in the package.

Optional fields, used to add what a compared booking is short of: `"missing_only": true` adds each line's quantity minus what the booking already holds (nothing where it has enough), and `commercial_name` together with `location_id` limits the call to one line (`400 invalid request body` if only one is given). `requested` in the response is then the shortfall.

**Response** `200`
```json
{
  "added": 4,
  "items": [
    {"commercial_name": "Tält", "location_name": "Kammaren", "requested": 2, "added": 2, "in_booking": 0, "reason": ""},
    {"commercial_name": "Stormkök", "location_name": "Kammaren", "requested": 2, "added": 1, "in_booking": 0, "reason": "insufficient_availability"},
    {"commercial_name": "Gammal", "location_name": "Kammaren", "requested": 1, "added": 0, "in_booking": 0, "reason": "stale"}
  ]
}
```
`added` at the top is the total number of articles added. `reason` is `""` (line added in full), `"stale"` (no non-archived article remains for the line), `"insufficient_availability"` (fewer free articles than requested for the booking's dates) or `"requires_approval"` (the booking is `picked_up` and the remaining free articles need approval). `requested` is what was asked for on top of the booking (with `missing_only`, the shortfall), so what the booking already holds is never counted as unavailable; `in_booking` is what it held of the line before the call, not counting `not_picked_up` items. The response does not include the updated booking - refetch `GET /bookings/{id}`.

**Errors** `400` (`booking is not editable`, `package_id required`, `invalid request body`) | `403` | `404` (booking, or package that does not exist, belongs to another group or is above the caller's access level) | `409` `package_archived`, `package_line_gone`

### `DELETE /api/v1/bookings/{id}/items/{itemId}`
Remove an item from an editable booking. Access: creator, primary-team member, a share with `edit` permission, or equipment manager. Removing the only collected item of a `picked_up` booking restores the status it had before the pickup.

**Response** `204` | `400` | `403` | `404`

### `POST /api/v1/bookings/{id}/submit`
Submit a draft booking. Access: creator, primary-team member, a share with `edit` permission, or equipment manager. Auto-confirms based on the booking's *primary team* access level (read from the database, regardless of who submits) and article approval levels:
- `none` items: always auto-confirmed
- `low` items: auto-confirmed for `trusted` and `manager` teams, needs approval for `book`-level teams and personal bookings
- `high` items: always needs manager approval (including managers - they can approve their own)

A `picked_up` booking cannot be submitted (`400`).

If `force_approval` is true, the booking always goes to `submitted` regardless of approval levels - useful when the leader wants a manager to review even freely bookable items.

If any item triggers approval (or `force_approval` is set), the whole booking transitions to `submitted` and a `submitted` booking event is created with the optional message.

Each submitted event stores an item snapshot. On a resubmission, the server compares the current items with the previous snapshot and sends a `booking_items_changed` notification when item types were added or removed. The diff then replaces the normal submission message, in the same email/GChat thread; when approval is required it goes to managers marked as awaiting approval. `message` is included in the notification. Approve, reject and cancel notifications name the actor (with the reason), also in manager threads about the booking, and a new booking note sends `booking_commented`.

**Body**
```json
{
  "message": "Vi behöver detta för hajk, kort varsel",
  "force_approval": false
}
```
All fields optional.

**Response** `200` | `400` | `403` | `404`

### 🔒 `POST /api/v1/bookings/{id}/approve`
Approve a submitted booking. Transitions to `confirmed`. Creates an `approved` booking event.

**Body**
```json
{"message": "Godkänt, lycka till!"}
```
`message` is optional.

**Response** `200` | `403` | `404`

### 🔒 `POST /api/v1/bookings/{id}/reject`
Reject a submitted booking. Transitions back to `draft` so the leader can edit and resubmit. Creates a `rejected` booking event.

**Body**
```json
{"message": "Boka färre, vi har inte tillräckligt"}
```
`message` is optional.

**Response** `200` | `403` | `404`

### `GET /api/v1/bookings/{id}/events`
Get the event history for a booking. Returns all booking events ordered chronologically (oldest first). Access: same as `GET /bookings/{id}` (creator, manager, primary team, or anyone the booking is shared with).

**Response** `200`
```json
[
  {
    "id": "uuid",
    "booking_id": "uuid",
    "actor_id": "3000005",
    "actor_name": "Hanna Yggdrasil",
    "event_type": "submitted",
    "message": "Vi behöver detta för hajk - 3 föremål",
    "typed_message": true,
    "metadata": {},
    "created_at": "2026-06-01T10:00:00Z"
  }
]
```

Event types: `submitted`, `approved`, `rejected`, `cancelled`, `note`, `items_changed`, `dates_changed`, `details_changed`, `auto_archived`, `swap`, `reopened`, `pickup_started`, `pickup_finished`, `return_marked`, `return_finished`, `copied`, `merged`, `shares_changed`.

`typed_message` is `true` when `message` holds text a person typed: notes, approvals and rejections with a message, and submissions with one (stored in front of the item count). The UI never hides those entries.

Every action that changes a booking logs an event. Ticking single items as picked up or returned OK does not, and neither does reopening a rejected booking by editing it (it is recorded for the archive deadline but not listed). A new booking starts with a pre-submission `items_changed` entry, which later item changes merge into. `message` is a stored Swedish summary; clients localise the event type. `metadata.system` is `true` on automatic swaps for delayed or broken items: show the system, not `actor_id` (which holds the waiting booking's creator), as the actor. `copied` is logged on both bookings, with `metadata.to` on the source and `metadata.from` on the copy. `merged` works the same way: `metadata.from` on the booking that was kept and `metadata.to` on the one that was merged into it and cancelled.

`return_marked` collects items marked `delayed`, `reported_usable`, `reported_unusable` or `missing` (`metadata.items`: `item_id`, `name`, `status`, `expected_return_date`), merging per actor within 10 minutes; a new mark on an item replaces its earlier one.

`items_changed` and `shares_changed` collapse a burst of actions by the same
actor into a single row when they stay within 10 minutes of each other and no
other event intervenes. Each merge bumps the row's `created_at` so it sorts as
the latest activity. `shares_changed` `metadata` holds the change list:
`{"changes": [{"action": "added"|"removed", "target_type": "user"|"team", "name": "...", "permission": "edit"|"view"}]}` - `permission` is only present on additions. Its `message` is the rendered summary, e.g. `Delade bokningen med Anna (kan ändra)` or `Tog bort delningen med Erik`. Within the merge window, opposite actions for the same target collapse to their net effect: add then remove drops the entry, remove then add keeps one addition with the latest permission, and an event left with no changes is deleted. Anyone who can view the booking sees the entry in the comment thread.

### `POST /api/v1/bookings/{id}/events`
Add a note to a booking. Any user with view access to the booking - including a share with `view` permission - can add notes regardless of booking status.

**Body**
```json
{"message": "Glömde säga - vi behöver hämta tidigt på morgonen"}
```
`message` is required.

**Response** `201` | `400` | `403` | `404`

### `POST /api/v1/bookings/{id}/cancel`
Cancel a booking. Drafts are deleted entirely (returns 204). Other bookings transition to `cancelled` (returns 200). Cannot cancel returned or already cancelled bookings. Access: creator, primary-team member, or equipment manager - a share never qualifies.

**Response** `200` | `204` | `400` | `403` | `404`

### `GET /api/v1/bookings/{id}/merge-candidates`
Bookings that can be merged into this one: sharing the creator, the team or the external borrower (a missing team or borrower matches nothing), manageable by the caller, not returned or cancelled, no return started, with at least one item to move. A picked-up booking is only listed for a `confirmed`, `approved` or `picked_up` booking. The list is empty when this booking is itself returned, cancelled or being returned. Item availability and approval are checked by the merge, not here. Access: creator, primary-team member, or equipment manager - a share never qualifies.

**Response** `200` | `400` | `403` | `404`
```json
[
  {"id": "uuid", "title": "Hajk", "status": "confirmed", "start_date": "2026-06-01", "end_date": "2026-06-05", "item_count": 3,
   "creator_name": "Hanna Yggdrasil", "team_name": "Yggdrasil", "used_by_external": null}
]
```

### `POST /api/v1/bookings/{id}/merge`
Move the items of another booking (the source) into this one and cancel the source. Needs the same rights as cancelling, on both bookings. This booking keeps its dates, title, creator, team, external borrower, shares and comments; the source keeps its comments. Both get a `merged` event. Nothing changes unless every item can be moved. Items the source released as `not_picked_up` are not moved. Picked-up items stay picked up.

**Body**
```json
{"source_booking_id": "uuid"}
```

The status of this booking afterwards:

| Situation | Status |
|---|---|
| This booking is `picked_up`, or a moved item is collected | `picked_up` |
| `draft` or `rejected` | `draft` |
| `submitted` | `submitted` (a resubmission notification is sent) |
| `confirmed` or `approved`, a moved item needs approval | `submitted` (a submit notification is sent) |
| `confirmed` or `approved`, otherwise | unchanged |

A moved item needs no new approval if the approval rules do not require one for this booking's team, or if an earlier approval carries over. It does when the source was `confirmed`, `approved` or `picked_up`, its period overlaps this booking's and at most 2 days of this booking's period fall outside it. If the two bookings have different teams, the source must also have been approved by a manager, with nothing added or resubmitted since; an automatic confirmation does not count. A `picked_up` result never takes items that need approval.

**Errors**

| Status | `error` |
|---|---|
| `400` | `merge_same_booking`, `merge_booking_closed`, `merge_different_owner`, `merge_return_started`, `merge_picked_up_into_unapproved`, `merge_nothing_to_move` |
| `409` | `merge_items_on_both`, `merge_items_not_available`, `merge_items_need_approval` - `params.names` and `params.count` list the items |

An item already collected only has to be free of other bookings for the dates; other items must also be in a bookable condition.

**Response** `200` | `400` | `403` | `404` | `409`
```json
{"booking": { ... }, "items_moved": 3}
```

### `POST /api/v1/bookings/{id}/copy`
Create a new draft booking with the same team, title, and items as the source. The body is optional: `{"start_date": "2026-06-01", "end_date": "2026-06-05"}` sets the copy's dates, otherwise today (in Sweden) + 7 days is used as a placeholder. Given dates follow the date limits under `POST /bookings`. Availability is checked for those dates: an item whose article is taken or no longer bookable gets an equivalent free unit (same product type and location), and is left out when there is none, so `items_copied` can be lower than `items_total`. Requires `book` access, view access to the source, and ownership rights over the source: the caller must be an equipment manager, a member of the source's team who may book for it (see `POST /bookings`), or (for a personal/external source with no team) hold the personal-booking permission. The copy is created by the caller but keeps the source's team (or personal/external borrower), so a caller cannot use it to create a booking for a team they do not belong to.

**Response** `201` | `400` | `403` | `404`
```json
{
  "booking": { ... },
  "items_copied": 5,
  "items_total": 5
}
```

### `POST /api/v1/bookings/{id}/shares`
Share a booking with a user or team. The target is exactly one of `user_id` or `team_id`; `permission` is `edit` (may change booking contents) or `view` (read + comment only). Access: creator, primary-team member, or equipment manager - a share cannot manage shares. No notification is sent, but the change is recorded in the booking thread as a `shares_changed` event (see the events endpoint), and sharing works in every booking status.

The target must exist in the caller's group. Sharing with the booking's creator or its primary team is rejected as redundant, and sharing with the same target twice returns `409`.

**Body**
```json
{"user_id": "3000924", "permission": "edit"}
```
or
```json
{"team_id": "uuid", "permission": "view"}
```

**Response** `201` | `400` | `403` | `404` | `409`
Returns the updated share list:
```json
[
  {"id": "uuid", "user_id": "3000924", "team_id": null, "name": "Hanna Yggdrasil", "picture": "url | null", "email": "hanna@example.com", "team_name": null, "team_type": null, "team_notification_email": null, "permission": "edit"},
  {"id": "uuid", "user_id": null, "team_id": "uuid", "name": "Valborgskommittén", "picture": null, "email": null, "team_name": "Valborgskommittén", "team_type": "role", "team_notification_email": null, "permission": "view"}
]
```
Error keys: `booking_share_invalid_permission`, `booking_share_invalid_target`, `booking_share_redundant_target`, `booking_share_duplicate`.

### `DELETE /api/v1/bookings/{id}/shares/{shareId}`
Remove a share. Access: creator, primary-team member, or equipment manager. Logs a
`shares_changed` event in the booking thread (no notification is sent). Returns
`404` when the share is not part of this booking in the caller's group.

**Response** `200` | `403` | `404`
Returns the updated share list in the same shape as above.

### `POST /api/v1/bookings/{id}/pickup`
Changes nothing and returns the booking. Kept for compatibility: a booking becomes `picked_up` when the first item is collected (see the item pickup and swap endpoints). Access: creator, primary-team member, a share with `edit` permission, or equipment manager. `400` unless the booking is `confirmed` or `approved`.

**Response** `200` | `400` | `403` | `404`

### `POST /api/v1/bookings/{id}/finish-pickup`
Finish a partial pickup. Items still lacking a pickup status are set to `not_picked_up`, which releases their reservation (they become bookable for overlapping dates) and excludes them from the return checklist. At least one item must already be marked `picked_up` or `swapped`; the booking stays in `picked_up` status so collected items can be returned normally. Logs a `pickup_finished` booking event with the number of released items (possibly 0) in `metadata.not_picked_up`; finishing again without releasing anything logs nothing. Access: creator, primary-team member, a share with `edit` permission, or equipment manager.

**Response** `200` | `400` | `403` | `404`

```json
{"released": 2, "picked": 3}
```

### `POST /api/v1/bookings/{id}/collect-all`
Mark every item without a pickup status as `picked_up`. The booking must be `confirmed`, `approved` or `picked_up`, and becomes `picked_up` when anything was marked. Until the end date (Europe/Stockholm) articles that are `reported_unusable` or `reported_missing` are left unmarked and a `picked_up` article event is logged per item. After it, this registers a pickup afterwards: every item is marked, no article events are written and the thread entry says so. Access: same as item pickup.

**Response** `200` | `400` | `403` | `404`
```json
{"collected": 3}
```

### `POST /api/v1/bookings/{id}/close`
Register afterwards what happened to a booking with nothing recorded as collected: a `confirmed` or `approved` booking whose end date has passed (Europe/Stockholm), or a `picked_up` booking with no collected item. `GET /bookings/{id}` reports this as `can_close`. Access: `returned_unrecorded` as for pickup and return (creator, primary-team member, a share with `edit` permission, or equipment manager). `never_picked_up` cancels the booking and so needs the same access as `cancel`: creator, primary-team member or equipment manager.

**Body**
```json
{"outcome": "never_picked_up"}
```

| `outcome` | Result | Thread event |
|---|---|---|
| `never_picked_up` | `cancelled`, items released | `cancelled` |
| `returned_unrecorded` | `returned`, items `picked_up` and `returned_ok` (`not_picked_up` items stay) | `return_finished` |

The event's actor is whoever closed it, `metadata.after_the_fact` is `true` and the message says it was registered afterwards. No pickup or return article events are written, and no notification is sent.

**Response** `200` (the booking) | `400` (`booking_cannot_be_closed`, unknown outcome) | `403` | `404`

### `PUT /api/v1/bookings/{id}/items/{itemId}/pickup`
Set the pickup status for a single booking item. Booking must be `confirmed`, `approved` or `picked_up`. The first collected item moves the booking to `picked_up` and logs `pickup_started` (`metadata.from` holds the previous status). Access: creator, primary-team member, a share with `edit` permission, or equipment manager. Logs a `picked_up` article event with the acting user.

Sending an empty string clears the pickup status, and any return registered for the item (undo). Clearing the last collected item restores the previous status and removes the `pickup_started` entry. Items released by `finish-pickup` are then reserved again if their article is still free, and removed from the booking otherwise.

**Body**
```json
{"pickup_status": "picked_up"}
```
`409 item_held_by_other_booking` (`params.name`) when the change would reserve a released (`not_picked_up`) or returned item again while another booking holds the article. The same applies to `PUT .../items/{itemId}/return` when undoing a return or changing it to `delayed`.

Valid `pickup_status` values for this endpoint: `picked_up`, `""` (undo). Swaps set `swapped` via the swap endpoint, and finishing a partial pickup sets `not_picked_up` via `POST /bookings/{id}/finish-pickup`.

To report an issue discovered at pickup, use `POST /api/v1/issues` separately after marking the item.

**Response** `200` | `400` | `403` | `404`

### `POST /api/v1/bookings/{id}/items/{itemId}/swap`
Replace the article on a booking item during pickup. The new article must be available for the booking's date range. The new article must have `approval_level` `none`, or be the same product type with no stricter level than the article it replaces (`409 pickup_add_requires_approval`). Sets pickup_status to `swapped`, which counts as collected. Booking must be `confirmed`, `approved` or `picked_up`; a swap on one of the first two starts the pickup. Access: creator, team members, or equipment manager. Logs a `picked_up` article event for the new article.

**Body**
```json
{"new_article_id": "uuid"}
```

**Response** `200` | `400` | `403` | `404` | `409` (article not available)

### `POST /api/v1/bookings/{id}/return`
Transition a picked_up booking to `returned`. All items must have a final return status (not null, not delayed). Access: creator, primary-team member, a share with `edit` permission, or equipment manager.

**Response** `200` | `400` | `403` | `404`

### `PUT /api/v1/bookings/{id}/items/{itemId}/return`
Set the return status for a single booking item. Booking must be in `picked_up` or `returned` status; a successful change to a `returned` booking reopens it to `picked_up` and logs a `reopened` event. Access: creator, primary-team member, a share with `edit` permission, or equipment manager.

Side effects: `reported_usable`/`reported_unusable`/`missing` no longer set article status directly. The caller is expected to create an issue via `POST /api/v1/issues` with the matching severity and `booking_id`. Article status is then derived from open issues. The `lost` return status has been removed - use `missing` severity when creating an issue.

- `returned_ok` - no change to article status, logs `returned` event
- `delayed` - no article status change, item stays on loan
- `reported_usable` / `reported_unusable` / `missing` - records return status only; caller must `POST /api/v1/issues` separately
- `""` (undo) - no change to article status

**Body**
```json
{
  "return_status": "returned_ok",
  "expected_return_date": "2026-06-10"
}
```
Valid values: `returned_ok`, `delayed`, `reported_usable`, `reported_unusable`, `missing`, `""` (undo). `expected_return_date` required when status is `delayed`.

Side effects (docs/implementation/delayed-return-swap.md): `delayed`, `reported_unusable`, and `missing` each try to silently substitute an equivalent free unit into whichever other booking is currently blocked by this exact article, logging a `swap` booking event on that booking; `reported_usable` only upgrades a waiting booking onto a strictly-`ok` unit if one exists (opportunistic, never notifies). If no equivalent unit is found, the blocked booking's team/creator is notified instead - the current (late) booker is never named in that notification.

**Response** `200` | `400` | `403` | `404`

### `GET /api/v1/bookings/{id}/items/{itemId}/delay-preview`
Read-only preview (docs/implementation/delayed-return-swap.md) of who would be blocked if this item's return were delayed until the given date - powers the "next expected user" hint while a manager is still filling in the form, before saving. Makes no changes. Access: same as `GET /bookings/{id}` (creator, manager, primary team, or anyone the booking is shared with).

**Query params**: `expected_return_date` (required, `YYYY-MM-DD`).

**Response** `200` | `400` | `403` | `404`
```json
{"blocked": false}
```
or
```json
{"blocked": true, "booking_id": "uuid", "holder_user_id": "3000924", "holder_name": "...", "holder_picture": null}
```

---

## Issues

Issue reports are first-class entities. Each issue has a URL, lifecycle, assignees, and an event thread. Article status (`reported_usable`, `reported_unusable`, `reported_missing`) is derived from open issues - not set directly.

### `GET /api/v1/issues`
List issues for the group. Any authenticated user.

**Query params**: `status` (comma-separated: `open,in_progress,resolved,archived`), `severity` (comma-separated: `usable,unusable,missing`), `mine=true` (issues the user reported or is assigned to), `include_mine=true` (adds an `is_mine` boolean per issue; used by managers to split the group list in one request), `article_id` (UUID), `location_ids` (comma-separated location UUIDs; matches issues with at least one linked article at any of the locations), `search` (case-insensitive substring; matches title, description, reporter/assignee names, article and location names, the issue UUID with or without hyphens, and comments in the thread).

**Response** `200` - array of issue objects with nested `articles` and `assignees` arrays, plus `is_mine` (always present; only computed when `include_mine=true`).

### `GET /api/v1/issues/exists`
Returns `{"exists": true|false}` indicating whether the group has any issues at all, or any of the current user's issues with `mine=true`. Used by the UI to distinguish “no issues yet” from “no issues match the current filters”.

### `POST /api/v1/issues`
Create an issue. Any authenticated user.

**Body**
```json
{
  "article_id": "uuid",
  "severity": "unusable",
  "description": "Strap is broken",
  "booking_id": "uuid",
  "image_ids": ["uuid"],
  "count": 2
}
```
Required: `article_id`, `severity` (`usable`/`unusable`/`missing`), `description`. Optional: `booking_id` (links issue to the booking that triggered the report), `image_ids`, `count` (for quantity-tracked articles: how many units are affected, default 1 - links that many article rows from the same group).

Title is auto-generated from article name + severity (e.g. "Sibley 6p - Ej användbar").

**Response** `201` (full issue detail) | `400` | `404`

### `GET /api/v1/issues/{id}`
Get full issue detail including events, assignees, and linked articles. Any authenticated user.

**Response** `200` | `404`
```json
{
  "id": "uuid", "title": "string", "description": "string",
  "severity": "usable|unusable|missing",
  "status": "open|in_progress|resolved|archived",
  "reporter": {"id": "string", "name": "string"},
  "booking_id": "uuid|null",
  "articles": [{"id": "uuid", "commercial_name": "string", "common_name": "string", "location_id": "uuid", "location_name": "string", "individually_tracked": true}],
  "assignees": [{"user_id": "string", "user_name": "string", "assigned_at": "timestamptz"}],
  "events": [{"id": "uuid", "actor_name": "string", "event_type": "comment|status_change|assignment|article_added|article_removed|details_changed", "description": "string", "metadata": {}, "created_at": "timestamptz"}],
  "can_edit": true,
  "created_at": "timestamptz", "updated_at": "timestamptz"
}
```

`can_edit` is true when the current user may edit `description`/`severity` (see `PUT` below) and the issue is `open` or `in_progress`.

### `PUT /api/v1/issues/{id}`
Update issue fields. All fields are optional; only the ones sent are changed.

- `status` requires `issue_resolve_role` (manager by default).
- `description` and `severity` (the issue's details) can be edited by the reporter or anyone at `issue_resolve_role`, and only while the issue is `open` or `in_progress` (`409 issue_not_editable` otherwise). `description` is trimmed and must not be blank. The linked article cannot be changed here.
- `title` is not editable (a `title` field in the body is ignored). It is always generated as `"<commercial name> - <severity>"` (i18n key `issue_title`) and is regenerated on every details edit: name from the linked article(s), severity from the new value, in the language the title was first generated in.
- A `severity` change re-derives the condition of the linked articles (e.g. `usable` → `unusable` moves them from `reported_usable` to `reported_unusable`).
- Changed details are logged as one `details_changed` event with `metadata.changes` = `{"<field>": {"old": "...", "new": "..."}}` for `description`/`severity` when the value actually changed. The derived title change is not logged separately.

**Body**
```json
{"description": "string", "severity": "usable|unusable|missing", "status": "in_progress", "comment": "Optional comment logged alongside the status change"}
```

**Response** `200` (full issue detail) | `400` | `403` | `404` | `409`

### `POST /api/v1/issues/{id}/comments`
Add a comment (with optional images). Any authenticated user.

**Body**
```json
{"description": "Checked it - needs replacement", "image_ids": ["uuid"]}
```

**Response** `201` (full issue detail) | `400` | `404`

### `POST /api/v1/issues/{id}/assignees`
Add a single assignee. Manager only.

**Body** `{"user_id": "string"}`

**Response** `201` (full issue detail) | `400` | `403` | `404` | `409` (`already_assigned`)

### `DELETE /api/v1/issues/{id}/assignees/{userId}`
Remove an assignee. Manager only.

**Response** `204` | `403` | `404`

### `PUT /api/v1/issues/{id}/assignees`
Replace the full assignee list. Manager only.

**Body** `{"user_ids": ["string"]}`

**Response** `200` (array of assignees) | `403` | `404`

### `POST /api/v1/issues/{id}/articles`
Add an article to the issue. Manager only.

**Body** `{"article_id": "uuid"}`

**Response** `200` (full issue detail) | `403` | `404`

### `DELETE /api/v1/issues/{id}/articles/{articleId}`
Remove an article from the issue. Manager only.

**Response** `200` (full issue detail) | `403` | `404`

---

## Teams

Teams represent troops ("Avdelning") and roles ("Roll") - the organizational groups that bookings are made for. Each team has a configurable access level (view, book, trusted, manager). Membership comes from OIDC token claims, mapped via `team_claim_mappings`.

### `GET /api/v1/teams`
List all teams for the group, ordered by name. Includes claim mappings and `members_can_book` per team, but no notification settings, since every member can read it.

**Response** `200`
```json
[
  {"id": "uuid", "name": "Yggdrasil", "type": "troop", "access_level": "book", "claim_mappings": [{"claim_scope": "troop", "claim_id": "17443"}], ...},
  {"id": "uuid", "name": "IT-gruppen", "type": "role", "access_level": "manager", "claim_mappings": [{"claim_scope": "group", "claim_id": "it_manager"}], ...}
]
```

### 🔒 `GET /api/v1/teams/overview`
The equipment managers' team list, ordered by name.

**Response** `200` | `403`
```json
[
  {
    "id": "uuid", "name": "Yggdrasil", "type": "troop", "access_level": "book", "members_can_book": false,
    "claim_mappings": [{"claim_scope": "troop", "claim_id": "17443"}],
    "member_count": 3,
    "email": {"connected": true, "used": true, "failure": {"at": "2027-01-02T12:00:00+00:00", "error": "550 user unknown"}},
    "gchat": {"connected": false, "used": false, "failure": null}
  }
]
```
- `connected`: the team has a group email address / a linked space. `used`: the channel is also among the effective ones (the team's choice, else the group default).
- `failure` is set when the latest delivery to that channel failed, ignoring skipped ones and failures from before the address or space was last changed.
- `member_count` counts people who have logged in, as of their latest visit. In demo mode only the personas are counted.

### 🔒 `GET /api/v1/teams/{id}/members`
Everyone connected to the team, those with a role first, then by name. No email addresses. `member_only` marks a member without a role (a scout). In demo mode only the personas are listed.

**Response** `200` | `400` | `403` | `404`
```json
[{"id": "3000006", "name": "Fredrik Flaskpost", "picture": null, "member_only": false}]
```

### 🔒 `POST /api/v1/teams`
Create a team with optional claim mapping.
```json
{"name": "Yggdrasil", "type": "troop", "access_level": "book", "claim_scope": "troop", "claim_id": "17443"}
```
`type` defaults to `troop`. Valid values: `troop`, `role`.
`access_level` defaults to `book`. Valid values: `view`, `book`, `trusted`, `manager`.
`claim_scope` and `claim_id` are optional - creates a claim mapping if both provided.
`members_can_book` defaults to `false` and may only be `true` for a `troop` (`400` otherwise). It lets members of the troop without a role (scouts) book for it; see "Members without a role" under `GET /me`.

**Response** `201` | `400` | `403`

### 🔒 `PUT /api/v1/teams/{id}`
Update a team's name, type, access level, or whether members without a role can book.
```json
{"name": "Yggdrasil", "type": "troop", "access_level": "trusted", "members_can_book": true}
```
All fields optional - only provided fields are updated. `members_can_book: true` on a non-troop is `400`; changing the type to `role` sets it to `false`. `GET /teams` returns the field.

**Response** `200` | `400` | `403` | `404`

### `PUT /api/v1/teams/{id}/members-can-book`
Choose whether members without a role can book for the troop. For people with a role in it, and equipment managers.
```json
{"members_can_book": true}
```
**Response** `200` | `400` (not a troop) | `403` | `404`

### 🔒 `DELETE /api/v1/teams/{id}`
Delete a team. Blocked if the team has active bookings (409).

**Response** `204` | `403` | `404` | `409`

### `GET /api/v1/teams/{id}/notification-settings`
A team's notification settings. For people with a role in the team, and equipment managers.

**Response** `200` | `403` | `404`
```json
{
  "notification_email": "yggdrasil@example.org",
  "notification_prefs": {"booking_confirmed": {"gruppkanal": false, "personal_email_policy": "always"}},
  "gchat_space_id": "spaces/AAA111",
  "gruppkanal_channels": ["email", "gchat"],
  "default_gruppkanal_channels": []
}
```
`gruppkanal_channels` is `null` while the team follows the group's `default_gruppkanal_channels`.

### `PUT /api/v1/teams/{id}/notification-settings`
Partial update, same access as above. Omitted (or `null`) fields are kept.
```json
{"notification_email": "yggdrasil@example.org", "notification_prefs": {}, "gruppkanal_channels": ["email"]}
```
- `notification_email` is trimmed; `""` clears it. Setting the first address also adds `email` to the team's channels, unless the request has `gruppkanal_channels`. Replacing or clearing it keeps the channels.
- `notification_prefs` replaces all per-event choices; `{}` restores the defaults.
- `gruppkanal_channels` keeps only connected channels (`email` needs an address, `gchat` a linked space).

**Response** `204` | `400` (`invalid email address`) | `403` (also in demo mode) | `404`

### `PUT /api/v1/teams/{id}/gchat-space`
Link the team to a Google Chat space: `{"gchat_space_id": "spaces/AAA111"}`. Adds the bot and turns the channel on. Same access as above.

**Response** `204` | `400` | `403` | `502` (the bot could not be added)

### `DELETE /api/v1/teams/{id}/gchat-space`
Unlink the space. Same access as above.

**Response** `204` | `403`

---

## Equipment packages

Preconfigured sets of equipment a leader can add to a booking. The UI calls packages "kit" (Swedish and English "kits"); the API, database and code keep the name `package`. A package is a group-wide template of lines; each line is a product type + location + quantity. See [`docs/implementation/packages.md`](implementation/packages.md).

A line's `commercial_name` is the product type name used by availability grouping: the article's `commercial_name`, or its `common_name` when it has none. Lines survive individual articles being archived, lost or renumbered.

Renames and moves: when an article update (`PUT /articles/{id}`, with or without `?group=true`), a bulk location move (`PUT /articles/bulk` with `location_id`) or a CSV import update (`POST /articles/import/confirm`) renames a product type or moves it to another location, the package lines follow, under the same conditions as article links except that lines are per location: a line moves only once no non-archived article remains under the old name at that location, otherwise the remaining copies keep it. The bulk and import paths decide once per distinct old (name, location), after all their updates and in the same transaction; if the copies of one old key end up under several new names or locations (for example two import rows renaming sibling copies differently), the line stays where it is (and shows as stale). If a package already has a line for the new name and location, the two are merged by summing quantities (capped at 999).

Visibility: each package has `visibility` (`view`, `book`, `trusted`, `manager`). A caller whose access level is below it never sees the package - list omits it and get/update/delete/apply answer `404`.

Managing (create, update, delete, catalog) requires `max_access` at least `group_settings.package_manage_role` (default `trusted`; see `permissions.package_manage` in `GET /me`), otherwise `403`. Error responses are `{"error": "<key>"}`.

**Package object**
```json
{
  "id": "uuid",
  "name": "Spårarhajk",
  "description": "Allt för en hajk",
  "visibility": "book",
  "archived": false,
  "tags": ["Hajk", "Sommar"],
  "image": {"id": "uuid", "file_id": "uuid", "format": "landscape", "title": "", "attribution": ""},
  "created_by": "3000002",
  "created_at": "2026-12-25T10:00:00Z",
  "updated_at": "2026-12-25T10:00:00Z",
  "items": [
    {
      "id": "uuid",
      "commercial_name": "Tält",
      "location_id": "uuid",
      "location_name": "Kammaren",
      "quantity": 3,
      "available_articles": 2,
      "stale": false
    }
  ]
}
```
`tags` is always an array (never null). `image` is the cover image or `null`; the image files are served from `/api/v1/images/{file_id}.webp`, `{file_id}_thumb.webp` and `{file_id}_square.webp`. `items` are ordered by `commercial_name`, then location name. `available_articles` is the number of non-archived articles (any condition, any booking state) in the line's group; `stale` is `true` when it is 0.

### `GET /api/v1/packages`
List the packages visible to the caller. Every package carries its `items` (current stale flags included), loaded in one query. Query `include_archived=true` also returns archived packages, but only for callers who meet `package_manage_role` (ignored otherwise; non-managers never see archived packages).

**Response** `200` - array of package objects.

### 🔒 `GET /api/v1/packages/catalog`
The groups a package line may be newly added for: every product type + location with at least one non-archived article, independent of dates and booking state (items under repair or booked out are included). These are exactly the groups `POST`/`PUT` accept as new lines. Requires `package_manage_role`.

**Response** `200`
```json
[
  {"commercial_name": "Tält", "location_id": "uuid", "location_name": "Kammaren", "category_name": "Övrigt", "article_count": 3}
]
```
Sorted by `commercial_name`, then location name.

### `GET /api/v1/packages/{id}`
**Response** `200` (package object) | `400` | `404` (missing, other group, above the caller's access level, or archived and caller does not meet `package_manage_role`)

### 🔒 `GET /api/v1/packages/{id}/events`
The package's edit history, newest first. Requires `package_manage_role` and that the package is visible to the caller. The history is deleted with the package.

**Response** `200` | `403` | `404`
```json
[
  {
    "id": "uuid", "user_id": "3000002", "user_name": "Gillis", "user_picture": null,
    "event_type": "item_quantity_changed",
    "detail": {"commercial_name": "Sibley", "location_id": "uuid", "location_name": "Kammaren", "quantity": 3, "old_quantity": 1},
    "created_at": "2026-06-01T10:00:00Z"
  }
]
```

| `event_type` | `detail` |
|---|---|
| `created` | `name` |
| `renamed`, `visibility_changed` | `from`, `to` |
| `item_added`, `item_removed`, `item_quantity_changed` | `commercial_name`, `location_id`, `location_name`, `quantity` (and `old_quantity` for a change) |
| `archived`, `unarchived` | empty |

One save can log several events. Description, tag and cover changes are not logged, and neither are lines that move because their articles were renamed or relocated.

### 🔒 `POST /api/v1/packages`
Create a package with its lines.

Instead of `items`, `from_booking_id` takes the lines from a booking the caller may view (the same access as `GET /bookings/{id}`): one line per product type and location, with the number of the booking's items in it (capped at 999). Items marked `not_picked_up` are left out. A product whose articles have all been archived since becomes a stale line. Errors: `400 invalid id`, `403 forbidden` (booking not viewable), `404 booking not found`, `400 booking_has_no_items`, `400 too_many_items`, and `400 invalid request body` when `items` is sent too.

**Body**
```json
{
  "name": "Spårarhajk",
  "description": "",
  "visibility": "book",
  "items": [{"commercial_name": "Tält", "location_id": "uuid", "quantity": 3}]
}
```
`name` is required (trimmed, max 200 characters); `description` max 2000; `tags` is optional (see below); `visibility` defaults to `book` and may not be above the caller's own access level; `items` is optional. Each line needs a non-empty `commercial_name`, a `location_id`, `quantity` from 1 to 999, no duplicate (`commercial_name`, `location_id`) pairs, at most 200 lines, and must match at least one non-archived article in the caller's group.

**Response** `201` (package object) | `400` | `403`

**Tags.** Each tag is trimmed with inner whitespace collapsed; empty tags are dropped and case-insensitive duplicates removed (the first spelling is kept). Tags are stored as typed: other packages' spellings are not applied, so a package can freely change the casing of its tags. At most 10 tags after normalising (`too_many_tags`), each at most 40 characters, counted as characters not bytes (`tag_too_long`). There is no tags endpoint: derive suggestions from the package list.

Error keys: `name_required`, `too_many_tags`, `tag_too_long`, `name_too_long`, `description_too_long`, `invalid_visibility`, `too_many_items`, `commercial_name_required`, `invalid_location_id`, `invalid_quantity`, `duplicate_item`, `unknown_article_group` (with `params.commercial_name` and `params.location_id`), and `403 visibility_above_access`.

### 🔒 `PUT /api/v1/packages/{id}`
Replace the whole package. The body is the same as for create, with these differences: omitted `visibility`, `archived` or `tags` keep the stored value (`"tags": []` clears them), and omitted `items` keeps the lines (an empty array removes them all). Lines are replaced atomically in one transaction; a line that stays keeps its `id`. Only lines new to the package are checked against existing articles, so a package whose articles were archived since can still be saved. Archive and unarchive with `"archived": true|false`.

**Body**
```json
{"name": "Spårarhajk", "description": "", "visibility": "trusted", "archived": false, "items": [{"commercial_name": "Tält", "location_id": "uuid", "quantity": 4}]}
```

**Response** `200` (package object) | `400` | `403` (below `package_manage_role`, or `visibility_above_access`) | `404`

### 🔒 `POST /api/v1/packages/{id}/image`
Set or replace the package's cover image from a multipart upload. Same form fields (`file`, `title`, `description`, `format`, `shared`, `attribution`; `commercial_name` and `location_id` are not used), size limit, processing and error keys as `POST /images/product` (`file_too_large`, `file_required`, `read_failed`, `invalid_file_type`, `invalid_format`, `image_processing_failed`, `save_failed`, `db_insert_failed`). The previous cover's row is removed, and its files too unless another `product_images` row uses them. `image_upload_role` does not apply: `package_manage_role` is required instead, and the package must be visible to the caller.

**Response** `200` (package object) | `400` | `403` | `404`

### 🔒 `POST /api/v1/packages/{id}/image/from-shared`
Set the cover from an existing image: one of the caller's group's own images or one with `shared = true`. The package gets its own `product_images` row on the same `file_id`, so deleting the source image (or the package) does not affect the other. Same access rules as above.

**Body** `{"source_image_id": "uuid", "title": "", "description": ""}`

**Response** `200` (package object) | `400` | `403` (`forbidden`, or `image_not_shared`) | `404` (`package not found`, or `source_image_not_found`)

### 🔒 `DELETE /api/v1/packages/{id}/image`
Remove the cover. Files are deleted only when no other row references them (and only after the database change is committed). Also `204` when there is no cover.

**Response** `204` | `403` | `404`

### 🔒 `DELETE /api/v1/packages/{id}`
Permanently delete a package, its lines and its cover (row and, when unreferenced, files). Only archived packages can be deleted.

**Response** `204` | `403` | `404` | `409` `package_not_archived`

---

## Locations

### `GET /api/v1/locations`
List all locations for the group, ordered by sort_order.

**Response** `200`

### 🔒 `POST /api/v1/locations`
```json
{"name": "Hajkförrådet", "sort_order": 1}
```
**Response** `201` | `400` | `403`

### 🔒 `PUT /api/v1/locations/{id}`
**Response** `200` | `400` | `403` | `404`

### 🔒 `DELETE /api/v1/locations/{id}`
**Response** `204` | `403` | `404` | `409` (`has_articles` with `count`)

Package lines for the location are removed with it (a location can only be deleted once no article uses it, so those lines could never resolve again).

### `GET /api/v1/categories`
List all categories for the group, ordered by sort_order.

**Response** `200`

### 🔒 `POST /api/v1/categories`
```json
{"name": "Sova", "parent_id": null, "sort_order": 1}
```
**Response** `201` | `400` | `403`

### 🔒 `PUT /api/v1/categories/{id}`
**Response** `200` | `400` | `403` | `404`

### 🔒 `DELETE /api/v1/categories/{id}`
**Response** `204` | `403` | `404` | `409` (`has_articles` with `count`)

---

## Images

Product images are shared per product type + location (`commercial_name + location_id`). Multiple images per product, stored in `product_images` table with metadata (title, description, format, sharing, attribution). Issue images are standalone, referenced by UUID in article event metadata.

Images are stored as WebP on a Docker volume. Up to three variants per image: source (2560px longest edge, 2048px for square, q85), thumbnail (400px height, q75), and square (512×512 blurred cover, q75). Thumbnail width varies by format (landscape 533×400, portrait 300×400, square 400×400). Square-format images have no separate square variant - their 1:1 thumbnail is used instead. On-demand JPEG conversion for download.

### 🔒 `POST /api/v1/images/product`
Upload a product image. Multipart form upload. Accepts JPEG, PNG, WebP, HEIC up to 25MB. Client crops via cropperjs; server validates ratio, strips EXIF, generates source + thumbnail WebP plus a 512×512 square variant for landscape/portrait images. Appends to `image_ids` on all articles matching commercial_name + location_id. Upload permission controlled by `image_upload_role` group setting.

**Form fields**:
- `file` - image file (pre-cropped by client)
- `commercial_name` - product type (e.g. "Sibley")
- `location_id` - location UUID
- `title` - image title (optional, defaults to empty)
- `description` - image description (optional)
- `format` - `landscape` (4:3), `portrait` (3:4), or `square` (1:1). Default: `landscape`
- `shared` - `true` to share with other scout groups (optional, default false)
- `attribution_mode` - `first_name` (default), `full_name`, or `custom`
- `attribution_name` - free text attribution (only used when mode is `custom`)

**Response** `200`
```json
{"image": {"id": "uuid", "file_id": "uuid", "title": "...", ...}, "image_ids": ["uuid", ...]}
```

### 🔒 `POST /api/v1/images/product/from-shared`
Add a shared image to an article group. Creates a new `product_images` row referencing the same files on disk.

**Body** (JSON):
- `source_image_id` - UUID of the shared image
- `commercial_name` - target product type
- `location_id` - target location UUID
- `title` - title for the new reference
- `description` - description for the new reference

**Response** `200` - same as upload

### `GET /api/v1/images/product`
List product images for an article group. Rows that are a package cover are left out, so an article image that was also set as a package cover is listed with the article's own row (its own id, title and metadata).

**Query parameters**: `commercial_name`, `location_id`

**Response** `200` - array of image objects

### `GET /api/v1/images/product/{imageId}`
Get metadata for a single product image, including `ref_count` (how many product_images rows reference the same file).

### `PUT /api/v1/images/product/{imageId}`
Update metadata for a product image. Uploader or equipment manager can edit.

**Body** (JSON):
```json
{
  "title": "Sibley 3",
  "description": "Insida med extra markis",
  "shared": false,
  "attribution": "Anna, Mälarscouterna"
}
```

**Response** `200` | `400` | `403` | `404`

### 🔒🔧 `PUT /api/v1/images/product/reorder`
Reorder images for an article group. Manager only.

**Body** (JSON): `{"commercial_name": "...", "location_id": "...", "image_ids": ["uuid", ...]}`

### 🔒 `DELETE /api/v1/images/product/{imageId}`
Delete a product image. Removes from article `image_ids`, deletes `product_images` row. Files deleted only if no other rows reference the same `file_id`. Uploader or equipment manager can delete. The id of a package cover row is refused with `404 image_not_found` (covers are removed through `DELETE /packages/{id}/image`).

**Query parameters**: `commercial_name`, `location_id`

**Response** `204`

### `GET /api/v1/images/shared`
Browse shared images across all groups plus own group's images. Attribution resolved per `attribution_mode`.

**Query parameters**: `search` (optional, filters on title/description)

### `GET /api/v1/images/my`
List images uploaded by the current user, with usage counts (`own_group_count`, `other_group_count`). Package covers made from an image of the same group are not counted as separate places (the cover survives deleting the image), except the listed row itself; in other groups a cover counts only when that group has no other row on the file.

### `GET /api/v1/images/my/{imageId}/articles`
List article groups using a specific image (deduplicated by commercial_name + location).

### `GET /api/v1/images/my/{imageId}/packages`
List the packages in the caller's group whose cover is this image, so the UI can warn before a delete. Same rule as `DELETE /images/my/{imageId}`: only the uploader or a manager (`403 can_only_delete_own_images`; `404 image_not_found` for an unknown image). Response `200`: `[{"id": "uuid", "name": "Spårarhajk"}]`. A package the caller may not see (visibility above their access level, or archived while they lack `package_manage_role`) is returned as `{"id": null, "name": null}`, so the UI can say that a hidden package uses the image without naming it. The articles list above keeps its shape.

### `DELETE /api/v1/images/my/{imageId}`
Delete own image. Removes from all articles' `image_ids` in the group, clears the cover of any package using it, deletes row, deletes files if no other references. Package covers uploaded through `POST /packages/{id}/image` appear in `GET /images/my` like any other upload (and in `GET /images/shared` for their own group, or for everyone when uploaded with `shared=true`).

### `POST /api/v1/images/issue`
Upload an issue report image. Any authenticated user. No crop. Returns UUID for inclusion in issue report metadata.

**Form fields**: `file` - image file

**Response** `200`
```json
{"image_id": "uuid"}
```

### `GET /api/v1/images/{uuid}.webp`
Serve the source image. Returns `image/webp` with immutable cache headers.

### `GET /api/v1/images/{uuid}_thumb.webp`
Serve the thumbnail.

### `GET /api/v1/images/{uuid}_square.webp`
Serve a 512×512 square variant with a blurred, cover-cropped copy of the image behind the contained original. Generated at upload for landscape/portrait product images; generated lazily and cached to disk for images uploaded before the variant existed.

For square-format product images (or any source that is already 1:1), this URL serves the existing `{uuid}_thumb.webp` instead - no duplicate `_square.webp` file is created.

### `GET /api/v1/images/{uuid}.webp?format=jpeg`
Convert and serve as JPEG (quality 85) with `Content-Disposition: attachment` for download.

---

## Users

### 🔒 `GET /api/v1/users`
Returns users who have logged into the group. Manager only.

**Query params**: `access_levels` - comma-separated list (`trusted,manager`). Filters by the user's highest effective access level. Default: no filter.

In demo mode, returns only configured personas; real user records are hidden.

**Response** `200`
```json
[{"id": "string", "name": "string", "email": "string", "access_level": "trusted"}]
```

### `GET /api/v1/users/search`
Share picker for bookings. Requires at least `book` access (view-level users get `403`). Searches group members by name (case-insensitive substring), excludes the caller, and returns at most 20 results. Emails are never included.

**Query params**: `q` - name substring. An empty `q` returns an empty list.

**Response** `200` | `403`
```json
[{"id": "3000924", "name": "Hanna Yggdrasil", "picture": "url | null"}]
```

### `GET /api/v1/users/{id}`
Returns another group member's info for the user info card: name, profile picture, notification email, team affiliations, and open bookings. Any authenticated group member can call this.

A team the user belongs to without a role has `member_only: true` (omitted otherwise) and an `access_level` capped at `book`.

`open_bookings` includes bookings the user owns, or has participated in via a non-management action (add or remove items, pickup, return - logged on `article_events`). Submit/approve/reject don't count. Status filter depends on the caller's role: managers see all non-terminal statuses (`draft, submitted, approved, rejected, confirmed, picked_up`); non-managers see only `submitted, approved, confirmed, picked_up`.

`issues` lists open/in-progress issues the target user reported or is assigned to. Only populated when the *caller* has `issue_resolve` permission - otherwise an empty array (not a 403, since the rest of the response is still valid).

**Response** `200`
```json
{
  "id": "string",
  "name": "string",
  "picture": "string | null",
  "notification_email": "string | null",
  "teams": [{"id": "string", "name": "string", "type": "troop", "access_level": "trusted", "member_only": true}],
  "open_bookings": [{"id": "string", "status": "submitted", "start_date": "2026-06-01", "end_date": "2026-06-05", "used_by_team_id": "string", "team_name": "string", "used_by_external": "string", "title": "string"}],
  "issues": [{"id": "string", "title": "string", "severity": "unusable", "status": "open", "created_at": "2026-06-01"}]
}
```

---

## User

### `GET /api/v1/me`
Returns the authenticated user's resolved profile.

**Response** `200`
```json
{
  "member_id": "12345",
  "group_id": "766",
  "group_name": "Mälarscouterna",
  "group_type": "group",
  "name": "Anna Svensson",
  "email": "anna@example.com",
  "picture": "string | null",
  "teams": [...],
  "max_access": "manager",
  "language": "sv",
  "groups": [
    { "id": "766", "scoutnet_id": "766", "type": "group", "name": "Mälarscouterna", "is_primary": true },
    { "id": "district:111", "scoutnet_id": "111", "type": "district", "name": "Mälardalens distrikt", "is_primary": false }
  ],
  "permissions": {
    "image_upload": "book",
    "booking": "view",
    "article_edit": "manager",
    "issue_resolve": "manager",
    "manager_notes": "manager",
    "personal_booking": "book",
    "package_manage": "trusted"
  }
}
```
`permissions.package_manage` is the minimum access level that may create, edit, archive and delete equipment packages (`book`, `trusted` or `manager`). A user may manage packages when `max_access` is at least that level.

**Members without a role.** A troop entry in the token with `roles` empty, `null` or missing is a plain member (a scout). It gives a membership only if the team has `members_can_book` and an access level of at least `book`; the entry in `teams` then has `member_only: true` and `access_level: "book"`, never `trusted` or `manager`. A role in the same team wins. Such a member can see and handle the team's bookings, but not its settings (name, notification settings, Chat space), is never given trusted auto-approval for it, and gets no team notifications beyond their own bookings.

`language` is the resolved language (`sv` or `en`): user preference → group default → `sv`.

`groups` lists every registered organisation the member belongs to (from all entity types in the JWT's `memberships` claim, filtered to ones with a matching DB tenant) - normally just one entry. `id` is the internal tenant key (`766` for a group, `district:111` for a district), while `scoutnet_id` is the entity ID in its own Scoutnet namespace; `type` is the Scoutnet entity type. `group_id`/`group_name`/`group_type` reflect whichever organisation is currently active, resolved from an `X-Active-Group-Id` header (set by the frontend from an `active-group-id` cookie) if present and valid, else the primary org, else the first match.

### `DELETE /api/v1/me`
Self-service removal of the caller's own profile - **global, across every registered group the member belongs to**, not just the currently-active one. Does not delete any row - scrubs `name`, `email`, `picture`, `notification_email`, `notification_prefs`, `team_ids`, `role_team_ids`, and resets `max_access_level` to `view` on all of the member's `(id, group_id)` rows in one statement, so existing bookings/events/etc. authored by this member stay linked but are no longer attributable. Logging in again with the same member ID restores the full profile for whichever group they log back into (the existing upsert-on-login overwrites the scrubbed fields).

**Response** `204` on success.

### `PUT /api/v1/me/language`
Set the user's personal language preference.

```json
{ "language": "en" }
```
`language`: `"sv"` | `"en"` to set a preference, `null` or `""` to clear (inherit group default).

**Response** `204` | `400` (unsupported language) | `401`

### `GET /api/v1/me/notification-prefs`
Returns the effective (merged) notification preferences for the active group. Resolution order: user → team → group → system defaults.

**Response** `200`
```json
{
  "prefs": {
    "booking_confirmed": {"policy": "if_no_broadcast", "source": "system_default", "default_policy": "if_no_broadcast"},
    "booking_reminder":  {"policy": "never",           "source": "user",           "default_policy": "if_no_broadcast"},
    "booking_rejected":  {"policy": "always",          "source": "group_default",  "default_policy": "always"}
  }
}
```
`policy`: `"always"` | `"if_no_broadcast"` | `"never"`.
`source`: `"user"` | `"team_default"` | `"group_default"` | `"system_default"`.
`default_policy`: the non-user effective default (what the user would get if their override were removed).

### `PUT /api/v1/me/notification-prefs`
Partial update - only keys present in the body are changed. A `null` value removes the user's override for that event (reverts to team/group/system default).

**Body**
```json
{
  "booking_confirmed": {"personal_email_policy": "always"},
  "booking_reminder":  {"personal_email_policy": "never"},
  "booking_rejected":  null
}
```

**Response** `204` | `400`

### `DELETE /api/v1/me/notification-prefs`
Resets all user-level preferences for the active group. Subsequent `GET` returns team/group/system defaults.

**Response** `204`

### 🔒 `GET /api/v1/group-settings/notification-defaults`
Returns group-level notification defaults. Manager only.

**Response** `200`
```json
{
  "defaults": {"booking_confirmed": {"personal_email_policy": "always", "gruppkanal": true}},
  "system_defaults": {"booking_confirmed": {"personal_email_policy": "if_no_broadcast", "gruppkanal": true}},
  "default_gruppkanal_channels": ["email"]
}
```

### 🔒 `PUT /api/v1/group-settings/notification-defaults`
Full replacement of group notification defaults. Manager only.

**Body**
```json
{
  "defaults": {"booking_confirmed": {"personal_email_policy": "always", "gruppkanal": true}},
  "default_gruppkanal_channels": ["email", "gchat"]
}
```

**Response** `204` | `400` | `403`

---

## Group Settings

Unless marked otherwise, endpoints in this section require `manager` access level.

### `GET /api/v1/group-settings/contacts`
Any authenticated group member. Lists every team with `manager` access level,
each with its members nested, so a member can contact a specific team or person
directly. Every manager-level team is included even when it has no shared
address or no members. The platform/system contact (`admin_email`) is
deliberately not included - it is only returned by the manager-only
`GET /group-settings` and by `GET /join/contact` for the public signup page.

**Response** `200`
```json
{
  "teams": [
    {
      "id": "uuid",
      "name": "Utrustningsgruppen",
      "type": "role",
      "notification_email": "utrustning@example.com",
      "members": [
        {"id": "3000002", "name": "Gillis Utrustning", "picture": "https://.../gillis.png", "email": "gillis@example.com"}
      ]
    }
  ]
}
```
`notification_email` is `""` when the team has no shared address. `members` is
`[]` for a team with no members. A member's `email` is their
`notification_email` when set, otherwise their login email; `picture` is `null`
when they have no profile picture. A user who belongs to several manager teams
appears under each one. In demo mode, members are filtered to the seeded
personas; the teams themselves are not filtered.

### 🔒 `GET /api/v1/group-settings`
Returns group settings. SMTP key is returned masked.

**Response** `200`
```json
{
  "notification_email_from": "utrustning@example.com",
  "notification_from_name": "Utrustningsgruppen",
  "smtp_host": "smtp.example.com",
  "smtp_port": 587,
  "smtp_tls": "starttls",
  "smtp_user": "apikey",
  "smtp_key_set": true,
  "smtp_key_masked": "sk-...7f2a",
  "system_smtp_configured": true,
  "system_smtp_from": "noreply@example.com",
  "system_smtp_from_name": "Scoutrustning Notis",
  "smtp_effective_source": "custom",
  "smtp_effective_from": "utrustning@example.com",
  "smtp_effective_from_name": "Utrustningsgruppen",
  "default_approval_level": "none",
  "default_access_unknown": "view",
  "default_access_troop": "book",
  "default_access_role": "book",
  "image_upload_role": "book",
  "package_manage_role": "trusted",
  "default_language": "sv",
  "notification_channels": ["email"],
  "admin_email": "admin@example.com",
  "base_url": "https://utrustning.example.se",
  "base_url_status": "active",
  "base_url_effective": "https://utrustning.example.se",
  "base_url_checked_at": "2026-12-03T10:00:00Z",
  "base_url_last_error": ""
}
```
`notification_from_name`: optional sender display name for the group. Empty
means "use the system default" (`SMTP_DEFAULT_FROM_NAME`, default
`Scoutrustning Notis`).

`system_smtp_from_name`: the deployment-level sender display name.

`smtp_effective_source`, `smtp_effective_from` and `smtp_effective_from_name`
are read-only. They describe the SMTP configuration notification emails
currently use: `custom` when the group has `smtp_host`, `system` when only
`SMTP_DEFAULT_HOST` is configured, otherwise `none`. A custom host does not
require a password: IP-authenticated relays are supported.

`package_manage_role`: minimum access level (`book`, `trusted` or `manager`, default `trusted`) that may manage equipment packages. Writable through the partial `PUT /group-settings`; `view` and unknown values give `400 invalid_setting`. Every member can read the effective value as `permissions.package_manage` in `GET /me`.

`notification_channels`: ordered list of active channel identifiers for this group. Currently always `["email"]`. Used by the frontend to determine which columns to render in the notification prefs table.

`admin_email`: the deployment's platform/system contact (`ADMIN_EMAIL`), not a
group-level setting. Shown to managers as their escalation contact; empty string
when unset. Never returned to regular members.

`base_url` and its companion fields are read-only here. They describe the
organisation's optional custom notification domain: `base_url_status` is
`unset`, `pending`, `active` or `failing`; `base_url_effective` is the origin
notification links currently use (the custom URL when active, otherwise
`APP_BASE_URL`); `base_url_checked_at` is the last verification attempt (null
when never checked) and `base_url_last_error` is empty on success. The URL is
set by platform admins via `set-group-base-url` or `init-group --base-url`, not
through `PUT /group-settings`. See
[`docs/implementation/custom-domains.md`](implementation/custom-domains.md).

### 🔒 `PUT /api/v1/group-settings`
```json
{
  "default_approval_level": "none",
  "default_access_unknown": "view",
  "default_access_troop": "book",
  "default_access_role": "book",
  "image_upload_role": "book",
  "default_language": "sv"
}
```
Partial update: omitted fields keep their stored values. This is important
because the settings page saves one section at a time. Covers approval and
access defaults, permission roles, language and archive days.

SMTP fields (`notification_email_from`, `notification_from_name`, `smtp_host`,
`smtp_port`, `smtp_tls`, `smtp_user`, `smtp_key`) are not accepted here and are
ignored like any unknown field. SMTP is configured only through
`POST /group-settings/smtp-test`.

`base_url` is intentionally not accepted either. Custom notification domains are
managed by platform admins through the CLI so DNS and Keycloak setup stay under
operator control; group managers only read the status.

**Response** `200` | `400` | `403`

### 🔒 `POST /api/v1/group-settings/smtp-test`
Tries the submitted SMTP configuration by sending a test email to the manager,
and persists the configuration only if the send succeeds. A failed test leaves
the saved configuration untouched.

**Body**
```json
{
  "use_custom_smtp": true,
  "notification_email_from": "utrustning@example.com",
  "notification_from_name": "Utrustningsgruppen",
  "smtp_host": "smtp.example.com",
  "smtp_port": 587,
  "smtp_tls": "starttls",
  "smtp_user": ""
}
```
`use_custom_smtp: false` tests and then applies the system default, clearing
the group override. `smtp_key`: omit it to keep an existing key, send a
non-empty value to replace it. The stored key is reused only if the host and
username are unchanged; otherwise the request fails with `400`
`smtp_password_required` and the password must be sent again. An empty
`smtp_user` means "no authentication" and clears any stored key; a non-empty
`smtp_user` with no key available is rejected the same way. A custom host with
an empty username and no key is a valid IP-authenticated relay. In demo mode the
endpoint returns `403` `smtp_not_allowed_in_demo`. This is the only endpoint
that writes SMTP settings.

**Response** `200` (updated settings, same shape as `GET`) | `400` | `403` |
`502` when the SMTP server rejects the send. On `502` the error message contains
the SMTP error and nothing is saved. Managers are trusted to configure outbound
SMTP, so the endpoint connects to the submitted host; platform operators who
need to restrict destinations should do so at the network layer.

---

## Signup

### `GET /api/v1/join/contact`
Returns the platform/system admin address for the public `/join` page, so an
applicant knows who to contact about the service itself. Mounted on the
`AllowUnmapped` router like `POST /join`, so a ScoutID login is still required,
but no registered group membership is. Only applicants with no registered group
may read it: a mapped member already has their own group's contacts
(`GET /group-settings/contacts`) and gets `403`.

**Response** `200` | `403` (caller already belongs to a registered group)
```json
{"admin_email": "admin@example.com"}
```
`admin_email` is an empty string when `ADMIN_EMAIL` is not configured.

### `POST /api/v1/join`
Submit an application to register a Scoutnet organisation. Mounted with auth's
`AllowUnmapped` mode: the caller must be logged in through ScoutID, but the
organisation does not need to be registered yet. The submitted `org_id` +
`org_type` pair is cross-checked against the caller's `memberships` claim.

**Body**
```json
{
  "org_id": "111",
  "org_type": "district",
  "group_name": "Mälardalens distrikt",
  "role_name": "Distriktsstyrelsen",
  "role_key": "distriktsstyrelsen",
  "team_name": "Distriktsstyrelsen",
  "contact_email": "distrikt@example.com",
  "group_size": "1200",
  "interested_in_custom_domain": false
}
```

`org_type` defaults to `group`. The handler emails the configured `ADMIN_EMAIL`
with the application and a ready-to-run `init-group --org-type=... --org-id=...
--contact-email=...` command (the contact email pre-fills the manager team's
shared address), and sends a confirmation to `contact_email`.

**Response** `200` | `400` | `403`

## Error format

All errors return:
```json
{"error": "error_key"}
```

Error keys are short English strings (e.g. `"invalid id"`, `"article not found"`, `"forbidden"`, `"group_not_found"`). The frontend maps these to translated user-facing messages.

Notable error keys:
- `group_not_found` (403) - the user's group (from JWT claims) doesn't exist in the database. Returned by the user upsert middleware when the group_id FK constraint fails.
- `has_articles` (409) - returned by `DELETE /locations/{id}` and `DELETE /categories/{id}` when articles reference the entity. Response includes `"count": N`.

---

## Authentication

In production: `Authorization: Bearer <jwt>` header with a valid Keycloak token.

In dev mode (`DEV_MODE=true`): `X-Dev-Role-Override: <persona>` header. Available personas:
- `manager-equipment` - manager access via Utrustningsgruppen
- `project-unit-leader` - trusted access via Valborgskommittén + book via Yggdrasil
- `project-leader` - trusted access via Valborgskommittén
- `leader-team-it` - manager access via IT-gruppen + book via Yggdrasil
- `leader-yggdrasil` - book access via Yggdrasil
- `leader-flaskpost` - book access via Flaskpostorné
- `other-kar-leader` - book access in group 999 (Testkåren), team Avdelning 1, for multi-tenancy testing
- `view-only` - view access (no teams, gets `default_access_unknown`)

Also in dev mode: `X-Dev-Claims: <json>` header with a JSON-encoded claims object for testing arbitrary claim combinations (used by integration tests).

# CSV round-trip: import-compatible export and guided import

Status: implemented 2026-12-02. This is the design record for the
import-compatible export and the two-phase CSV import in
`docs/implementation/pre-release.md` (Phase 2, items 16 and 17).
Tracks status against that checklist.

## Problem

Two separate problems with the current CSV tools:

1. **No round-trip.** The export on `/browse` is an inventory/status report
   with localized headers and one row per physical article. It cannot be
   edited and fed back into the import, and the import contract (canonical
   English headers, `count` for quantity-tracked groups) is only documented,
   never produced.
2. **No safety on import.** Import is one-shot: it skips rows without
   `common_name`, happily creates duplicates, and gives no chance to review
   before writing. Real user testing showed the flow is hard to understand,
   and re-importing the same file duplicates the inventory.

## Part 1 - import-compatible export

Server-side, manager-only endpoint `GET /articles/export.csv` (or an equivalent
route under the article handler), with a button next to Import in the
`/settings/group/equipment` page. This is separate from the browse export, which stays
as the day-to-day inventory/status report.

Format rules:

- Comma-separated, UTF-8 with BOM (so Excel opens it correctly),
  `encoding/csv` quoting for fields containing commas/quotes/newlines. The BOM
  is stripped from the header and the first data cell on import, so a file
  exported here re-imports cleanly without a phantom first column.
- Canonical English headers, exactly the import contract:
  `commercial_name, common_name, count, description, instructions,
  manager_notes, location, place, tags, requires_approval,
  individually_tracked`.
- **Individually-tracked** articles: one row per article.
- **Quantity-tracked** product group (`commercial_name + location +
  common_name`): one row with `count = N` (number of non-archived articles in
  the group), so the round-trip recreates the group rather than N individual
  rows. `common_name` is part of the grouping because one location +
  commercial name can hold several distinct quantity sets.
- `tags` is the article's category name (the import maps `tags` to a
  category).
- Archived articles are excluded. `status` is not exported - import cannot
  apply it, so exporting it would be a one-way loss. The export is data, not
  state.
- Values are exported as stored (no localized status/approval labels), so the
  file is portable between Swedish and English sessions.

Mixed groups (some articles individually tracked, some not) are exported as
individually-tracked rows plus one aggregate `count` row for the
quantity-tracked members. The import's duplicate detection then flags the
overlap and the user chooses what to do - this is intentionally not solved by
hiding data in the export.

## Part 2 - two-phase import

Replace the single Import button with preview -> confirm.

### Step 1: preview (no writes)

`POST /articles/import/preview` (multipart, same field name `file`) runs the
existing parser and resolves locations/categories exactly like the real
import, but writes nothing. Response:

```
{
  "rows": [
    {
      "row_number": 2,
      "fields": { "commercial_name": "...", "common_name": "...", ... },
      "status": "new" | "duplicate" | "error",
      "count": 1,
      "duplicate": {
        "article_id": "...",        // representative matched article
        "common_name": "...",
        "location": "...",
        "existing_count": 2,
        "changed_fields": ["description", "place"]
      },
      "error": "common_name_missing"
    }
  ]
}
```

Duplicate detection key: **`common_name` + `location` within the group**. That
is the row's natural identity; a quantity group intentionally shares
`common_name`, so a `count` row matches the group and compares
`existing_count` with the file's `count`. `commercial_name` differences are
reported via `changed_fields`, not treated as a different article.

Rows missing `common_name` are `error`. No other row is an error at preview
time; anything else is a decision for the user.

### Step 2: review UI

A compact panel (dialog/modal or inline expansion in the import section), not
a 320-row table:

```
Importerar 320 rader
[ 316 nya ] [ 3 dubbletter ] [ 1 fel ]

Dubbletter (3)                    Åtgärd för alla: [Hoppa över ▾]
  Stormkök 1 · Hajkförrådet       [Uppdatera ▾]   (beskrivning ändrad)
  Sibley 1 · Kårstugan            [Hoppa över ▾]
  Tält 4 · Karsvik                [Skapa ny ▾]    (befintligt antal 2, i filen 3)

Fel (1) - åtgärda filen och ladda upp igen
  rad 57: common_name saknas

[ Avbryt ]                    [ Importera 316 nya, 1 uppdaterad, 2 överhoppade ]
```

- `new` rows need no action.
- Duplicates default to **skip**. A bulk dropdown overrides all duplicates at
  once; a per-row dropdown overrides individual rows.
- Errors are read-only; the user fixes the file and uploads again.
- The confirm button previews the resulting counts before committing.

Actions for a duplicate row:

- `skip` - leave the existing article(s) untouched.
- `update` - write the CSV fields onto the matched article/group. Updates all
  importable fields: `commercial_name`, `description`, `instructions`,
  `manager_notes`, `location`, `place`, `tags` (category),
  `requires_approval`. Never `status`, never `count`, never
  `individually_tracked`: a file that tries to change the tracking mode is
  rejected with `individually_tracked_mismatch` (converting between quantity
  and individual tracking is a separate operation in the article UI).
- `create` - force a new article/group even though a match exists (intentional
  duplicate such as a second unit at another place, or a deliberate split).

For a count row where the file has more units than `existing_count`, the UI
shows the difference and offers `update` (fields only) or `add N units` (create
the missing quantity-tracked articles). Reducing the count is never implicit -
it is not offered as an import action; a manager reduces counts through the
normal inventory UI where archiving is explicit.

### Step 3: confirm

`POST /articles/import/confirm` receives the parsed rows plus the decisions
(row index + action) and applies them in **one transaction**. The server
re-validates group scope and re-runs duplicate detection at confirm time, so
an article created between preview and confirm cannot be silently
overwritten. No temp table and no server-side batch session - the preview
response is the state, and the client sends back only the decisions plus the
parsed fields it was shown.

## Decisions

- Duplicate key is `common_name + location`, not `common_name` alone, because
  two locations may legitimately hold the same-named physical item.
- Categories are matched case-insensitively and keep the stored name: a CSV
  `tags` value of `MAT` resolves to the existing `Mat` category instead of
  creating a duplicate, and the stored name is not rewritten.
- Default duplicate action is **skip** (safe).
- `update` writes all importable fields, including empty ones (it is a sync of
  the listed fields, not a fill-the-blanks operation).
- The one-shot import is replaced, not kept as a second path. Fewer modes,
  fewer surprises.
- The preview endpoint reuses the exact same parsing/normalization functions
  as import (including legacy `title`/`titelgrupp` and
  `plats`/`rum`/`lage` fallbacks) rather than a parallel parser.
- The existing inline help text ("no automatic duplicate detection yet") and
  the `docs/guide.md` CSV section must be updated when this ships, including
  the new export and the preview step.

## API summary

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/articles/export.csv` | Import-compatible export (manager) |
| `POST` | `/articles/import/preview` | Parse + classify, no writes (manager) |
| `POST` | `/articles/import/confirm` | Apply rows + decisions transactionally (manager) |

All endpoints are group-scoped from the JWT and manager-only, matching the
existing import path.

## Docs to update when implemented

- `docs/API.md` - the three endpoints and their request/response shapes.
- `docs/guide.md` - export, preview, duplicate actions, count behaviour.
- `web/src/routes/settings/+page.svelte` - remove the "no automatic duplicate
  detection yet" sentence from the inline help.
- `docs/implementation/pre-release.md` - tick items 16 and 17.

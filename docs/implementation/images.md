# Image Handling

Design doc for image upload, processing, storage, and display. Covers both product images and issue report images.

## Overview

Two types of images:

1. **Product images** - per product type + location (`commercial_name + location_id`). All articles of the same type at the same location share images. Client-side crop enforced (cropperjs) with selectable format: landscape (4:3), portrait (3:4), or square (1:1). Images can be shared with other scout groups.
2. **Issue report images** - attached to article events when reporting issues. Any user uploads. No crop requirement.

**Important**: Images are compressed for web display. Originals are not saved on the server - only the processed WebP variants are stored. The UI makes this clear during upload.

## Architecture

```
Browser → cropperjs (crop) → SvelteKit proxy → Go API → process (govips) → disk (Docker volume)
                                                       ← serve from disk ←
```

- Upload: `POST /api/v0/images/product` and `POST /api/v0/images/issue`
- Serve: `GET /api/v0/images/{uuid}.webp`, `GET /api/v0/images/{uuid}_thumb.webp`, and `GET /api/v0/images/{uuid}_square.webp`
- Storage: Docker volume mounted at `/data/images` in the API container
- Processing: govips (libvips CGO wrapper) - handles JPEG, PNG, HEIC input; outputs WebP

## Storage model

### `product_images` table

```sql
product_images (
  id               uuid PK DEFAULT gen_random_uuid(),
  file_id          uuid NOT NULL,  -- references files on disk ({file_id}.webp / {file_id}_thumb.webp / {file_id}_square.webp)
  group_id         text NOT NULL FK → groups,
  uploaded_by       text NOT NULL FK → users,  -- member ID, for audit
  title            text NOT NULL DEFAULT '',
  description      text NOT NULL DEFAULT '',
  format           text NOT NULL DEFAULT 'landscape', -- 'landscape' (4:3), 'portrait' (3:4), 'square' (1:1)
  shared           boolean NOT NULL DEFAULT false,
  attribution      text NOT NULL DEFAULT '',           -- resolved display string, e.g. "Anna, Mälarscouterna"
  created_at       timestamptz NOT NULL DEFAULT now()
)
```

`file_id` is separate from the row `id` because shared images create new rows pointing to the same files on disk. Row `id` is unique per group reference; `file_id` identifies the physical files.

### Attribution

`uploaded_by` stores the member ID (FK to users) for audit. The `attribution` column stores the resolved display string for photographer credit when the image is shared. The client builds this string from one of three modes in the upload UI:

| Mode | Example result |
|---|---|
| First name + group (default) | "Anna, Mälarscouterna" |
| Full name + group | "Anna Svensson, Mälarscouterna" |
| Custom free text | "Foto: Scouternas Folkhögskola" |

The API stores and returns only the final string - the mode is a UI-only concept.

### Article references

`articles.image_ids` (jsonb array of UUID strings) references `product_images.id`. All articles sharing `commercial_name + location_id` store the same array. This is the existing model from migration 00013.

When a product image is added to an article group, the `product_images` record stores the canonical title and description set by the uploader. The `image_ids` array on articles just references these - no per-article override of metadata. When browsing shared images and adding one to a different article, the title is set to match the new article's name, and the description is pre-populated from the original but editable before saving. This creates a new `product_images` row referencing the same files on disk - see "Shared images" below.

### Package covers

`packages.image_id` references the package's own `product_images.id` (`ON DELETE SET NULL`), so deleting that row - the package's cover removal, deleting the package, or "my images" - clears the cover. A cover is either an original upload (`POST /packages/{id}/image`, `is_reference = false`, therefore listed in "my images" and, for the uploader's own group, in the shared browser) or a reference row on a shared file (`POST /packages/{id}/image/from-shared`). A package never shares a row with an article: deleting an article image or a package cover cannot affect the other. `GET /images/product` leaves cover rows out (a cover made from an article image has the same `file_id`, and the article must see and edit its own row), `DELETE /images/product/{id}` refuses a cover row's id with `image_not_found`, and the usage counts in `GET /images/my` do not count a cover made from the group's own image as another place. `GET /images/my/{id}/packages` is limited to the uploader or a manager and returns `{id: null, name: null}` for packages the caller may not see. Files go only when the last row using the `file_id` is deleted, after the transaction has committed. Upload permission for covers is `package_manage_role`, not `image_upload_role`. Covers are always shown from `_thumb.webp`, in their own proportions (a locked height in list and grid); the blurred-fill `_square.webp` is for product tiles only. The shared upload, processing and file helpers live in `internal/images/shared.go` and are used by both the product image endpoints and packages.

### Issue report images

`article_events.metadata` jsonb field. The `image_id` key stores the UUID. Events of type `issue_reported` can have an attached image. Issue images don't use the `product_images` table - they're standalone files on disk.

### Why a table instead of jsonb metadata

The original plan stored images as bare UUIDs with no metadata. The new requirements (title, description, sharing, uploader attribution, format) need structured per-image data that:
- Is queryable (browse shared images across groups)
- Has FK integrity (uploader → users)
- Supports cross-group references

A table is the right fit. The `image_ids` jsonb array on articles stays as the lightweight reference.

## Shared images

When group B adds a shared image from group A to one of their articles:
- A **new `product_images` row** is created in group B's scope, with a new title (matching group B's article name) and description (pre-populated from group A's original, editable)
- The new row stores the **same `file_id`** as the original - both point to the same files on disk
- The new row has its own `shared` flag (defaults to false - group B can choose to share it further)

**Deletion**: If group A deletes the original image, the files are removed from disk only if no other `product_images` rows reference the same `file_id`. If other rows exist, only the DB row is deleted. If the files are gone, the serve endpoint returns 404 and the frontend shows a placeholder.

**Browse shared images**: `SELECT FROM product_images WHERE shared = true` (cross-group) plus `WHERE group_id = @group_id` (own group). Returns image metadata + resolved attribution string. A "potential match" indicator highlights images whose title or description matches the current article's commercial name.

## Processing pipeline

Using `github.com/davidbyttow/govips/v2`:

1. Accept upload (multipart form, max 25MB)
2. Validate MIME type (JPEG, PNG, HEIC/HEIF, WebP)
3. Load with govips (auto-detects format, applies EXIF rotation)
4. Strip all EXIF/metadata
5. For product images: crop to the format specified by the client (the client sends pre-cropped data via cropperjs, but the server validates the ratio and trims if needed)
6. Generate up to three variants:
   - **Source**: longest edge 2560px (2048px for square), WebP quality 85
   - **Thumbnail**: 400px height (width varies by format), WebP quality 75
   - **Square**: 512×512 blurred-cover, WebP quality 75 - only for landscape and portrait formats (see below)
7. Save as `{file_id}.webp`, `{file_id}_thumb.webp`, and (when generated) `{file_id}_square.webp`
8. Insert `product_images` row, update `image_ids` on articles
9. Return the image metadata

Images uploaded before square variants existed get their `_square.webp` lazily on the first request (see "Square variant" below). No database migration or backfill is needed.

### Thumbnail dimensions

Thumbnails are saved at **400px height**. Width varies by format:

| Format    | Aspect | Thumb size | CSS display (phone) | CSS display (tablet+) |
|-----------|--------|------------|---------------------|-----------------------|
| landscape | 4:3    | 533×400    | ~300×225            | ~400×300              |
| portrait  | 3:4    | 300×400    | ~169×225            | ~225×300              |
| square    | 1:1    | 400×400    | ~225×225            | ~300×300              |

Saving at 400px height gives headroom for larger displays without visible quality loss. The CSS constrains display size.

If display sizes change later, thumbnails can be regenerated from the source files (2560px) which are always kept.

### Square variant (blurred cover)

Square product cards (grid tiles) need a 1:1 image for every product, regardless of its declared format. `{file_id}_square.webp` is a **512×512** WebP (quality 75) built with the "blurred cover" technique:

1. **Background**: a copy of the cropped image is cover-cropped to 512×512 (`ThumbnailWithSize(..., InterestingCentre, SizeBoth)`), blurred (Gaussian σ≈18), then slightly darkened and desaturated (`Modulate(0.85, 0.9, 0)`).
2. **Foreground**: another copy is contained within 512×512 without cropping or upscaling (`ThumbnailWithSize(..., InterestingNone, SizeDown)`).
3. The foreground is centered over the background with `Composite(..., BlendModeOver)` and encoded as WebP quality 75.

This fills the square canvas with colours from the image itself instead of visible letterbox bars.

**Square-format images skip the variant entirely.** A square upload already has a 1:1 `_thumb.webp` (400×400), so no `_square.webp` file is written. Requests for `{file_id}_square.webp` on a square image serve `{file_id}_thumb.webp` instead.

**Lazy generation for existing images**: when `{file_id}_square.webp` is missing at request time, the API:

1. Looks up the product image format by `file_id`. If it is `square`, serves `{file_id}_thumb.webp` directly.
2. Otherwise (or when no product metadata exists, e.g. issue images) decodes `{file_id}.webp`. If it is already 1:1, serves the thumbnail; otherwise generates the square variant and caches it to disk.
3. Writes to a temp file in the same directory, then renames it into place. Concurrent requests can generate in parallel; each rename is atomic, so the final file is always complete and a later request serves the winner.

New uploads generate the square variant immediately in the processing pipeline (`ProcessResult.Square`).

## Client-side crop (cropperjs)

Product image uploads use [cropperjs](https://github.com/fengyuanchen/cropperjs) for client-side cropping before upload:

1. User selects a file
2. Crop UI appears with a single format switcher: **Liggande** (landscape 4:3), **Stående** (portrait 3:4), **Kvadrat** (square 1:1)
3. User adjusts the crop area
4. On confirm, the cropped image is sent to the server as a blob
5. Server validates the ratio (within tolerance) and processes normally

The format switcher determines both aspect ratio and orientation in one choice - no separate toggles. This ensures consistent layouts across the app and gives users control over framing. The server still does the final resize/encode - cropperjs just handles the crop selection.

For issue report images, no crop UI - images upload as-is.

## Upload UX

### Product image upload

On the article edit page, images are shown in a horizontal scrollable row with titles. Two buttons:
- **Ladda upp** - opens file picker → cropperjs crop UI → upload
- **Bläddra** - opens shared image browser (see below)

On upload:
- **Title**: auto-set to `{commercial_name} {index}` (e.g. "Sibley 3" for the third image). Editable.
- **Description**: empty by default. Editable.
- **Share checkbox**: unchecked by default. Checking it reveals:
  - Conditions text: "Du behöver ha tagit bilden själv eller ha tillåtelse. Alla identifierbara personer måste ha gett sitt godkännande. Bilder delas enbart bakom scoutinloggning."
  - **Attribution** radio buttons: "Förnamn, kårnamn" (default), "Fullständigt namn, kårnamn", "Egen text" (reveals free text input)
  - Preview box showing how the attribution will appear
- **Note**: "Bilder komprimeras för webben. Originalet sparas inte."

### Upload permission

Who can upload product images is controlled by a group setting: `image_upload_role` on `group_settings`.

| Setting value | Who can upload | Swedish label |
|---|---|---|
| `any` | Everyone including view-only | Alla inloggade |
| `leader` | Leaders + project leaders + managers | Alla som kan boka |
| `project_leader` | Project leaders + managers | Projektledare och utrustningsansvariga |
| `equipment_manager` | Managers only | Bara utrustningsansvariga |

Default: `leader` - any user who can book can also upload images. View-only users (authenticated but no leader role) can browse images but not upload.

The column is `image_upload_role` on `group_settings` (not `_level` - this is a role threshold, not an approval level). This avoids conflating with the article `approval_level` system (`none`/`low`/`high`) which describes how much approval an article requires, not who can perform an action.

The setting appears on the group settings page ("Gruppinställningar") as a select: "Vem kan ladda upp bilder?" with options matching the Swedish labels above.

The upload endpoint checks this setting and returns 403 if the user's role doesn't meet the threshold. Equipment managers always have upload access regardless of the setting.

### Shared image browser

A modal/page where users can browse available images:
- Shows images from own group + images shared by other groups
- Each image shows: thumbnail, title, description preview, uploader name/group (per toggles)
- Search/filter by title/description
- **Potential match indicator**: if a shared image's title or description contains the current article's commercial name, highlight it (e.g. badge or sort to top)
- Selecting an image:
  - Title is set to match the current article's commercial name + next index
  - Description is pre-populated from the original image's description
  - Both are editable before confirming
  - Creates a new `product_images` row in the current group referencing the same file_id

### Issue image upload

Simple file picker, no crop, no metadata. Returns UUID for attachment to article event.

## Display contexts

### Browse page (all users)

When expanding an article group, images show immediately (no button press needed). Thumbnails at 225px height (phones) / 300px height (tablets+). Description shown below each thumbnail, **2 lines max** via CSS `line-clamp-2` - consistent across screen sizes regardless of text length. Tap thumbnail → fullscreen (PhotoSwipe) showing title + full description.

**Not shown in manage mode** - managers see the edit controls instead.

### Article detail page

Thumbnails shown at same size as browse. Horizontal scroll if multiple. Title shown below each. Tap → fullscreen with title + description.

Users with upload permission see an upload button here (not just on the edit page). They can add images but **cannot delete other users' images or reorder** - only their own images can be deleted. Managers can delete any image and reorder.

### Article edit page (manager)

Images in a horizontal scrollable row. Each shows thumbnail + title. Delete button (×) on each - removes from this article group, does not delete the `product_images` row or files (other groups may reference it). Two action buttons: "Ladda upp" and "Bläddra".

### Booking detail / pickup / return

Images show when pressing on an article card (expanding it). Thumbnail + description (2 lines, `line-clamp-2`). Tap → fullscreen.

### Fullscreen (PhotoSwipe)

Shows source image (2560px, 2048px for square). Title displayed as caption. Full description below title.

## API endpoints

### Upload product image

```
POST /api/v0/images/product
Content-Type: multipart/form-data

Fields:
  file: <cropped image file>
  commercial_name: "Sibley"
  location_id: "uuid"
  title: "Sibley 3"
  description: "Insida med extra markis"
  format: "landscape"
  shared: "false"
  attribution: "Anna, Mälarscouterna"

Response: 200
{
  "image": {
    "id": "a1b2c3d4-...",
    "file_id": "a1b2c3d4-...",
    "title": "Sibley 3",
    "description": "Insida med extra markis",
    "format": "landscape",
    "shared": false
  },
  "image_ids": ["uuid1", "uuid2", "a1b2c3d4-..."]
}
```

Requires upload permission (see "Upload permission" above). Creates `product_images` row, appends to `image_ids` on all articles matching `commercial_name + location_id + group_id`.

### Add shared image to article group

```
POST /api/v0/images/product/from-shared
Content-Type: application/json

{
  "source_image_id": "uuid-of-shared-image",
  "commercial_name": "Sibley",
  "location_id": "uuid",
  "title": "Sibley 3",
  "description": "Insida med extra markis"
}

Response: 200
{
  "image": { ... },
  "image_ids": [...]
}
```

Creates a new `product_images` row in the current group with the same `file_id`. Does not copy files.

### Browse shared images

```
GET /api/v0/images/shared?search=sibley

Response: 200
[
  {
    "id": "uuid",
    "file_id": "uuid",
    "title": "Sibley tält",
    "description": "Utsida i solljus",
    "format": "landscape",
    "attribution": "Anna, Mälarscouterna",
    "created_at": "2025-01-15T10:00:00Z"
  }
]
```

Returns images where `shared = true` (all groups) plus all images from the current group (regardless of shared flag).

### Get image metadata

```
GET /api/v0/images/product/{imageId}

Response: 200
{
  "id": "uuid",
  "file_id": "uuid",
  "title": "Sibley 3",
  "description": "Insida med extra markis",
  "format": "landscape",
  "shared": false,
  "attribution": "Anna Svensson, Mälarscouterna",
  "ref_count": 2,
  "created_at": "2025-01-15T10:00:00Z"
}
```

### List image metadata for article group

```
GET /api/v0/images/product?commercial_name=Sibley&location_id=uuid

Response: 200
[
  { "id": "uuid1", "title": "Sibley 1", "description": "...", ... },
  { "id": "uuid2", "title": "Sibley 2", "description": "...", ... }
]
```

Returns metadata for all images in the article group's `image_ids` array, in order.

### Upload issue image

```
POST /api/v0/images/issue
Content-Type: multipart/form-data

Fields:
  file: <image file>

Response: 200
{
  "image_id": "a1b2c3d4-..."
}
```

Any authenticated user. No crop, no metadata table entry.

### Serve image

```
GET /api/v0/images/{uuid}.webp        → source (2560px)
GET /api/v0/images/{uuid}_thumb.webp  → thumbnail (400px height)
GET /api/v0/images/{uuid}_square.webp → square (512×512, blurred cover)
```

Returns `image/webp` with `Cache-Control: public, max-age=31536000, immutable` (images are content-addressed by UUID - new upload = new UUID).

`_square.webp` is generated on first request for images uploaded before the variant existed, then cached to disk. For square-format product images (and any source that is already 1:1) the request is served from `{uuid}_thumb.webp` without creating a duplicate file.

Optional `?format=jpeg` converts on the fly to JPEG (quality 85) for download. The UI offers a "Ladda ner" link using this.

### Delete product image

```
DELETE /api/v0/images/product/{imageId}?commercial_name=Sibley&location_id=uuid
```

Requires ownership (uploader) or `equipment_manager` role. Non-uploaders who aren't managers get 403. Removes from `image_ids` on matching articles. Deletes the `product_images` row. Deletes files from disk **only if no other `product_images` rows reference the same `file_id`**.

### Reorder product images

```
PUT /api/v0/images/product/reorder
Content-Type: application/json

{
  "commercial_name": "Sibley",
  "location_id": "uuid",
  "image_ids": ["uuid2", "uuid1", "uuid3"]
}
```

Validates same set of IDs, updates order in `image_ids` array.

## Cache control

Images use **immutable caching**: `Cache-Control: public, max-age=31536000, immutable`. Since each image has a unique UUID and UUIDs never change (new upload = new UUID, edit = new row), browsers cache forever and never re-validate. This is optimal for both performance and bandwidth.

The SvelteKit proxy passes through these headers. No additional cache layer needed.

For broken references (shared image deleted by original group), the serve endpoint returns 404. The frontend shows a placeholder and the broken reference can be cleaned up by the manager.

## Testing

Image processing requires libvips. Install on the dev machine:

```bash
sudo apt install libvips-dev   # Ubuntu/Debian
```

Integration tests for images:
- Upload a product image (JPEG) with metadata, verify files on disk, verify `product_images` row, verify `image_ids` on articles, serve back as WebP, serve as JPEG via `?format=jpeg`, delete and verify cleanup
- Upload with sharing enabled, browse shared from another group, verify attribution resolved correctly
- Add shared image to different article group, verify new row created, same files referenced
- Delete shared image, verify files deleted only when no other rows reference same file_id
- Format variants (landscape, portrait, square)
- Access control: upload permission based on `image_upload_role` setting
- Browse shared: own group images always visible, other groups' shared images visible, non-shared hidden

## Docker changes

### API Dockerfile

```dockerfile
# Dev stage
FROM golang:1.26-alpine AS dev
RUN apk add --no-cache gcc musl-dev vips-dev
RUN go install github.com/air-verse/air@latest
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
ENV MIGRATIONS_DIR=/src/migrations
EXPOSE 8080
CMD ["air"]

# Build stage
FROM golang:1.26-alpine AS build
RUN apk add --no-cache gcc musl-dev vips-dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o /bin/server ./cmd/server

# Production stage
FROM alpine:3.22 AS production
RUN apk add --no-cache ca-certificates tzdata vips
COPY --from=build /bin/server /bin/server
COPY --from=build /src/migrations /migrations
ENV MIGRATIONS_DIR=/migrations
EXPOSE 8080
ENTRYPOINT ["/bin/server"]
```

### docker-compose.yml

```yaml
services:
  api:
    volumes:
      - ./role-mapping.json:/config/role-mapping.json:ro
      - ./dev-personas.json:/config/dev-personas.json:ro
      - images:/data/images
    environment:
      IMAGE_DIR: /data/images

volumes:
  pgdata:
  images:
```

Dev override mounts a local directory:

```yaml
# docker-compose.override.yml
services:
  api:
    volumes:
      - ./data/images:/data/images
```

## File size estimates

| Variant | Dimensions | Quality | Typical size |
|---|---|---|---|
| Source (landscape) | 2560×1920 | WebP q85 | 400KB–1MB |
| Source (portrait) | 1920×2560 | WebP q85 | 400KB–1MB |
| Source (square) | 2048×2048 | WebP q85 | 400KB–1MB |
| Thumbnail | 400px height | WebP q75 | 25–50KB |
| Square variant | 512×512 | WebP q75 | 30–60KB |

Issue images (Step 7, not yet implemented) will use smaller dimensions for error reporting:
- Source: 1920px longest edge, WebP quality 80
- JPEG download: quality 80
- A "Ladda ner som JPEG" button will be shown for issue images only (not product images)

At ~200 unique product types per group: ~200MB source + ~6MB thumbnails per group. Well within Docker volume limits.

## Security considerations

- File type validated server-side (govips rejects non-image input)
- Max upload size enforced (25MB raw, `http.MaxBytesReader`)
- EXIF stripped completely (no GPS, device info, or PII leaks)
- Images served with immutable cache headers (UUID-based, no guessing)
- Auth required for all image endpoints (via existing middleware)
- Product upload restricted by `image_upload_role` group setting
- No directory traversal - UUID is validated, path is constructed server-side

## Decisions and trade-offs

| Decision | Rationale |
|---|---|
| govips (CGO) over pure Go | Only option for HEIC + WebP. Adds ~45MB to Docker image, ~1s to rebuilds. Acceptable. |
| WebP output | ~3x smaller than JPEG at similar quality. All modern browsers support it. |
| UUID-based filenames | Content-addressed, cache-friendly, no conflicts, no path traversal risk. |
| `product_images` table | Metadata (title, description, sharing, attribution) needs structured queryable storage with FK integrity. `image_ids` jsonb on articles stays as lightweight reference. |
| `file_id` separate from row `id` | Shared images create new rows pointing to the same files on disk. Row ID is unique per group reference, file ID identifies the physical files. |
| Single `format` field | Combines aspect ratio and orientation into one choice (landscape/portrait/square). Simpler than separate fields, maps 1:1 to the crop UI switcher. |
| Source + thumbnail + square variant | Source covers fullscreen, thumbnail covers lists, and a 512×512 blurred-cover square covers product grid tiles. Square-format uploads reuse their 1:1 thumbnail instead of storing a duplicate. Add more sizes if needed later. |
| Orphan cleanup deferred | Uploaded-but-unreferenced issue images are rare and small. Background cleanup can be added later. |
| WebP storage + JPEG download | Store WebP (3x smaller), serve WebP by default, offer JPEG on-demand for download. Conversion is fast and downloads are infrequent. |
| Shared images referenced, not copied | Simpler than reference counting. If original is deleted, dependents get 404 - acceptable trade-off for a convenience feature. |

## Implementation steps

### Completed: Infrastructure + basic display + multi-image

- [x] govips dependency, API Dockerfile with libvips, `images` Docker volume
- [x] `api/internal/images/` package: process.go (JPEG/PNG/WebP/HEIC → WebP, EXIF strip, auto-rotate, 4:3 center crop, source + thumbnail variants), handler.go (upload, serve, delete)
- [x] Byte-level MIME detection including HEIC ftyp box and WebP RIFF header sniffing
- [x] On-demand JPEG conversion for download (`?format=jpeg`)
- [x] Product image upload (manager-only), issue image upload (any user), serve with immutable caching
- [x] Migration 00013: `image_ids` jsonb array on articles (replacing single `image_path`)
- [x] Multi-image support: upload appends, reorder endpoint, delete single image
- [x] Frontend: thumbnails in browse page expanded info section and article detail page
- [x] Frontend: PhotoSwipe lightbox viewer (tap to view full size, download as JPEG)
- [x] Frontend: `ImageUpload.svelte` component (manager, article edit page)
- [x] Frontend: `ImageViewer.svelte` component (browse + article detail)
- [x] Seed script uploads images from `docs/seed-images/` directory
- [x] Integration tests: 8 subtests covering upload, serve, replace, delete, access control, JPEG download

### Step 1: `product_images` table + metadata + sharing + upload permission ✅

- [x] Migration 00014: create `product_images` table with `file_id`, add `image_upload_role` to `group_settings` (default `'leader'`), migrate existing `image_ids` UUIDs into rows
- [x] sqlc queries: insert, get by ID, list by IDs, list shared, delete, count by file_id, get upload role, list by uploader, list articles using image, remove image from all articles
- [x] Update image handler to create `product_images` rows on upload (accept title, description, format, shared, attribution)
- [x] Upload permission check: read `image_upload_role` from group settings, compare against user's roles, 403 if insufficient
- [x] Update delete handler to check for other rows referencing same file_id before deleting files
- [x] New endpoints: `GET /images/shared`, `POST /images/product/from-shared`, `GET /images/product`, `GET /images/product/{id}`, `GET /images/my`, `GET /images/my/{id}/articles`, `DELETE /images/my/{id}`
- [x] Update group settings endpoint + frontend to include `image_upload_role`
- [x] Integration tests updated

### Step 2: Format support (landscape / portrait / square) ✅

- [x] `ProcessProductImage` accepts format parameter, crops to matching aspect ratio
- [x] Thumbnail generation: 400px height, width varies by format
- [x] Server-side validation: verify uploaded image roughly matches declared format

### Step 3: Client-side crop UI (cropperjs) ✅

- [x] cropperjs dependency added to web
- [x] `ImageCropDialog` component: file input → crop preview with format switcher (Liggande / Stående / Kvadrat) → crop → return blob
- [x] `ImageUploadDialog` component: wraps crop dialog + metadata fields (title, description, share checkbox with conditions + attribution radio buttons) + upload button
- [x] Note in dialog: "Bilder komprimeras för webben. Originalet sparas inte."
- [x] `ImageUpload.svelte` uses the dialog flow

### Step 3.5: Attribution model ✅

- [x] Migration 00015: replace `name_display` with single `attribution` text column (resolved display string)
- [x] Client builds attribution string from three UI modes (first name + group, full name + group, custom free text)
- [x] Upload dialog: three radio buttons with preview, sends resolved string to API
- [x] "Mina bilder" section on profile page with per-image details, article links, delete

### Step 4: Shared image browser ✅

- [x] Create `SharedImageBrowser` component: modal with search, grid of thumbnails with metadata, potential match indicator
- [x] On select: pre-populate title (article name + index) and description (from original), editable before confirming
- [x] Wire into article edit page as "Bläddra" button
- [x] Deduplicate shared images by `file_id` (DISTINCT ON in SQL)

### Step 5: Display in browse + booking flows ✅

- [x] PhotoSwipe fullscreen: title + description + attribution as caption overlay
- [x] Correct PhotoSwipe dimensions via `data-pswp-width`/`data-pswp-height` from format metadata
- [x] Booking detail / pickup / return: images in expanded article card with description + instructions
- [x] Availability picker: expandable info block with images, description, instructions per product group
- [x] API: `AvailableArticles` and `ListBookingItems` queries return `image_ids`, `description`, `instructions`
- [x] Handle broken references (404 from deleted shared images) with placeholder
- [x] Image description preview (2 lines, `line-clamp-2`) below thumbnails everywhere - tap to expand fully
- [x] Removed `showDescription` prop - description always shown when metadata exists

### Step 6: Article edit page image management ✅

- [x] Horizontal scrollable row of thumbnails on edit page (ImageViewer with showMeta)
- [x] "Ladda upp" button → ImageUploadDialog
- [x] "Bläddra" button → SharedImageBrowser with potential match indicator
- [x] Edit image metadata (title, description, attribution, shared) - full-width inline form, permission-aware (manager: any, user: own)
- [x] Edit from article detail page and profile "Mina bilder"
- [x] Delete button per image (removes from article group, checks file reference count)
- [x] Reorder via move buttons (chevron ‹ › buttons per image)

### Bugs / improvements

- [x] "Mina bilder" on profile page shows "Inte kopplad till någon artikel" for all images despite being linked - fixed: `ListArticlesUsingImage` query needed `::text` cast on `jsonb_build_array` parameter
- [x] Profile page: move "Mina inställningar" above "Mina bilder" since the images section can grow large
- [x] Shared image browser and "Mina bilder" showed duplicate rows for images added via "Bläddra" - fixed: added `is_reference` column to `product_images` (migration 00016), filter references out of browse/my-images queries
- [x] Browse page: description/instructions shown immediately on expansion (line-clamp-2, tap to expand) instead of behind a toggle
- [x] Edit article page: upload/browse buttons moved next to images for clarity
- [x] Shared image browser: fullscreen support on thumbnails (PhotoSwipe), larger preview on confirm phase
- [x] Profile "Mina bilder": fullscreen support on thumbnails
- [x] Shared image browser: already-added images shown dimmed with "Redan tillagd" label

### Future improvements

- [ ] Shared image browser: filter by category

### Step 7: Image attachment on article events ✅

Any action that creates an article event supports optional image attachment. Compact UI: small thumbnail row with inline SVG `add_a_photo` icon (Material Symbols, no font dependency) next to the text input. Users can attach multiple images or ignore entirely.

**Upload flow**: tap icon → file picker → `POST /images/issue` (existing, no crop) → UUID returned → thumbnail appears in row → repeat for more. Collected UUIDs sent as `image_ids` array with the event request.

**UI contexts** (all get the same compact attachment row):
- `ReportIssueForm` on article detail page
- Pickup report flow in `PickupChecklist` ("Rapportera" action)
- Return status form in `ReturnChecklist` (reported_usable/reported_unusable/lost)
- Manager status changes on issues page
- Article comment/note input (article detail page)

**API changes**:
- `POST /articles/{id}/status` - add optional `image_ids` string array, store in event `metadata` jsonb
- `POST /articles/{id}/events` - add optional `image_ids` string array, store in event `metadata` jsonb
- Pickup/return handlers that create article events (reported_usable/reported_unusable/lost) - add optional `image_ids` to request body, pass through to `LogArticleEvent` metadata

**Display**:
- `ArticleEventHistory` component: events with `image_ids` in metadata show inline thumbnails (small, horizontal row). Tap thumbnail → PhotoSwipe fullscreen.
- Issues page: show small thumbnail indicator on events that have images.

**Implementation details**:
- Inline SVG for `add_a_photo` icon (Material Symbols path data, no font/CDN dependency)
- Extract a shared `ImageAttachInput.svelte` component: `+` icon button, file input (hidden), upload on select, thumbnail row with `×` remove per image, exposes `imageIds` bindable
- No crop dialog - issue/comment images upload as-is via existing `POST /images/issue`
- Multiple images per event: `metadata.image_ids` is a JSON array of UUID strings
- No new database table - images are standalone files on disk, referenced by UUID in event metadata

**Steps**:
- [x] Create `ImageAttachInput.svelte` component (icon button + upload + thumbnail row with PhotoSwipe)
- [x] Wire into `ReportIssueForm`, pickup report, return status form, manager status change, article comment input
- [x] Update `POST /articles/{id}/events` handler to accept and store `image_ids`
- [x] Update `PUT /articles/{id}/status` handler to accept and store `image_ids`
- [x] Update pickup/return handlers to pass `image_ids` through to article event metadata
- [x] Update `ArticleEventHistory` to display inline thumbnails for events with `image_ids`
- [x] Update issues page to show inline thumbnails in event history
- [x] Seed script uploads issue images and attaches to Sibley 2, Tältlampa LED, and Stormkök reports
- [x] Integration test: report issue with images, verify event metadata, verify images served

**file path**
All images (product and issue) are stored in a single flat directory (`/data/images`). UUIDs ensure no collisions. Subdirectory separation by group/type was considered but deferred - the per-serve directory scan cost wasn't worth the organizational benefit. Can revisit if there's an operational need (backup, cleanup).

### Step 8: Square image variants ✅

- [x] `ProcessProductImage` generates a 512×512 blurred-cover `Square` variant for landscape/portrait uploads; square uploads skip it
- [x] `ProcessSquareThumbnail` helper for lazy generation from an existing source, returning `ErrAlreadySquare` for 1:1 sources
- [x] `saveFiles` writes `{id}_square.webp` when present and cleans up all variants on failure; `deleteFiles` removes it
- [x] Serve accepts `_square.webp`, serves `_thumb.webp` for square-format images, and lazily generates + atomically caches the variant for older non-square images
- [x] sqlc query `GetProductImageFormatByFileID` to look up the declared format without a schema change
- [x] Unit tests for landscape, portrait, square, and already-square inputs
- [x] No DB migration or backfill - existing non-square images generate on first request
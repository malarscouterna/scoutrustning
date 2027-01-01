#!/bin/bash
# Seed the development database with inventory and teams.
# Usage: ./dev-seed.sh [path-to-csv]
#
# Requires the API to be running (docker compose up).
#
# Seeds the local Docker Compose stack by default. To seed another dev/demo
# deployment, set all three of these:
#   API       URL of the Go API, e.g. through a port-forward
#   API_EXEC  command prefix that runs a command in the API container
#   DB_PSQL   psql command connected to the same database as that API
# The commands are split on spaces, so they cannot contain quoted arguments.

set -e

if [ -n "$API_EXEC$DB_PSQL" ]; then
  if [ -z "$API" ] || [ -z "$API_EXEC" ] || [ -z "$DB_PSQL" ]; then
    echo "ERROR: set all of API, API_EXEC and DB_PSQL, or neither of the last two."
    exit 1
  fi
  # .env describes the local stack. Its DEV_GCHAT_* would link the other
  # deployment to a developer's Google Chat space.
  echo "Seeding $API (not loading .env)"
# Load .env so DEV_GCHAT_* and other vars are available when running from a plain shell.
elif [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

# The API reads "today" in Sweden and refuses leaders a start date before it.
export TZ=Europe/Stockholm

API="${API:-http://localhost:8080}"
API_EXEC="${API_EXEC:-docker compose exec -T api}"
DB_PSQL="${DB_PSQL:-docker compose exec -T db psql -U utrustning -d utrustning}"
HEADER="X-Dev-Role-Override: manager-equipment"
LEADER="X-Dev-Role-Override: leader-yggdrasil"
CSV="${1:-docs/import-example.csv}"

# Group IDs (Scoutnet org IDs, e.g. 766 for Mälarscouterna)
GROUP_ID="766"
GROUP_NAME="Mälarscouterna"
TEST_GROUP_ID="999"
TEST_GROUP_NAME="Testkåren"

# Leaders cannot book backwards in time, so bookings that should lie in the past
# are created from today and moved afterwards.
backdate_booking() {
  $DB_PSQL -q -c \
    "UPDATE bookings SET start_date = '$2', end_date = '$3' WHERE id = '$1';"
}

echo "Waiting for API..."
until curl -sf "$API/api/health" > /dev/null 2>&1; do
  sleep 1
done
echo "API ready."

# Everything below deletes data, so first make sure this is a dev or demo
# deployment and that both commands point at the same one.
MODES=$($API_EXEC sh -c 'echo "$DEV_MODE/$DEMO_MODE"') || { echo "ERROR: cannot run commands in the API container."; exit 1; }
case "$MODES" in
  true/*|*/true) ;;
  *) echo "ERROR: the API runs in neither DEV_MODE nor DEMO_MODE. Refusing to delete its data."; exit 1 ;;
esac
API_DB=$($API_EXEC sh -c 'u="${DATABASE_URL%%\?*}"; echo "${u##*/}"')
PSQL_DB=$($DB_PSQL -tA -c "SELECT current_database()") || { echo "ERROR: cannot connect to the database."; exit 1; }
if [ "$API_DB" != "$PSQL_DB" ]; then
  echo "ERROR: the API uses database '$API_DB' but DB_PSQL connects to '$PSQL_DB'. Refusing to delete data."
  exit 1
fi

echo "Clearing existing seed data..."
$DB_PSQL -c "
  DELETE FROM notification_log;
  DELETE FROM issue_events;
  DELETE FROM issue_assignees;
  DELETE FROM issue_articles;
  DELETE FROM issue_reports;
  DELETE FROM article_events;
  DELETE FROM booking_events;
  DELETE FROM booking_items;
  DELETE FROM bookings;
  DELETE FROM package_items;
  DELETE FROM packages;
  DELETE FROM product_images;
  DELETE FROM article_links;
  DELETE FROM articles;
  DELETE FROM team_claim_mappings;
  DELETE FROM teams;
  DELETE FROM group_settings;
  DELETE FROM categories;
  DELETE FROM locations;
  DELETE FROM users;
  DELETE FROM groups;
" || echo "Warning: cleanup had errors, continuing..."
# Clear image files, including legacy ones directly in the image folder.
$API_EXEC sh -c 'cd "${IMAGE_DIR:-/data/images}" && rm -f -- */articles/*.webp */issues/*.webp *.webp' \
  || echo "Warning: could not clear image files, continuing..."
echo "Cleared."

echo "Bootstrapping groups..."
# In dev mode (air), binary is at ./tmp/server; in production, /bin/server
SERVER_BIN=$($API_EXEC sh -c 'test -f ./tmp/server && echo ./tmp/server || echo /bin/server')
$API_EXEC $SERVER_BIN init-group \
  --group-id $GROUP_ID --group-name "$GROUP_NAME" \
  --role-key "material_responsible" --team-name "Utrustningsgruppen" \
  --seed-locations

$API_EXEC $SERVER_BIN init-group \
  --group-id $TEST_GROUP_ID --group-name "$TEST_GROUP_NAME" \
  --role-key "admin" --team-name "Admin"

# A district tenant, to exercise non-group organisations in dev.
$API_EXEC $SERVER_BIN init-group \
  --org-type district --org-id "111" --group-name "Mälardalens distrikt" \
  --role-key "distriktsstyrelsen" --team-name "Distriktsstyrelsen"

# Check that the API is in dev mode (X-Dev-Role-Override must work)
HTTP_CODE=$(curl -s -o /dev/null -w '%{http_code}' "$API/api/v1/locations" -H "$HEADER")
if [ "$HTTP_CODE" != "200" ]; then
  echo "ERROR: API rejected dev persona header (HTTP $HTTP_CODE)."
  echo "       The seed script requires DEV_MODE=true on the API."
  echo "       Run with: docker compose up --build"
  exit 1
fi

echo "Importing articles from: $CSV"
PREVIEW=$(curl -sf -X POST "$API/api/v1/articles/import/preview" \
  -H "$HEADER" \
  -F "file=@$CSV")
SKIPPED=$(echo "$PREVIEW" | python3 -c 'import sys,json; print(sum(1 for r in json.load(sys.stdin)["rows"] if r["status"] == "error"))')
CONFIRM_BODY=$(echo "$PREVIEW" | python3 -c '
import sys, json
rows = [
    {"row_number": r["row_number"], "action": "create", "fields": r["fields"]}
    for r in json.load(sys.stdin)["rows"]
    if r["status"] != "error"
]
print(json.dumps({"rows": rows}))
')
RESULT=$(curl -sf -X POST "$API/api/v1/articles/import/confirm" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d "$CONFIRM_BODY")
echo "$RESULT" | python3 -c "import sys,json; d=json.load(sys.stdin); print(f'Imported: {d[\"created\"]}, skipped rows: $SKIPPED')"

echo "Creating teams..."
# Troops (book level)
for entry in "Yggdrasil:troop:17443:book" "Spindlarna:troop:9109:book" "Valarna:troop:19260:book" "Flaskpostorné:troop:20956:book"; do
  IFS=: read NAME TYPE CLAIM_ID ACCESS <<< "$entry"
  curl -sf -X POST "$API/api/v1/teams" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d "{\"name\":\"$NAME\",\"type\":\"$TYPE\",\"access_level\":\"$ACCESS\",\"claim_scope\":\"troop\",\"claim_id\":\"$CLAIM_ID\"}" > /dev/null && echo "  Created: $NAME ($ACCESS)" || echo "  Exists: $NAME"
done
# Roles with specific access levels (Utrustningsgruppen already created by init-group)
for entry in "IT-gruppen:role:it_manager:manager" "Valborgskommittén:role:walpurgis_committee:trusted" "Läger:role:group_camp_committee:trusted"; do
  IFS=: read NAME TYPE CLAIM_ID ACCESS <<< "$entry"
  curl -sf -X POST "$API/api/v1/teams" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d "{\"name\":\"$NAME\",\"type\":\"$TYPE\",\"access_level\":\"$ACCESS\",\"claim_scope\":\"group\",\"claim_id\":\"$CLAIM_ID\"}" > /dev/null && echo "  Created: $NAME ($ACCESS)" || echo "  Exists: $NAME"
done
# Test group team
curl -sf -X POST "$API/api/v1/teams" \
  -H "X-Dev-Role-Override: other-kar-leader" -H "Content-Type: application/json" \
  -d '{"name":"Avdelning 1","type":"troop","access_level":"book","claim_scope":"troop","claim_id":"99901"}' > /dev/null && echo "  Created: Avdelning 1 (book, test group)" || echo "  Exists: Avdelning 1"

echo "Configuring team notification emails..."
# Fetch all team IDs by name in one call
TEAMS_JSON=$(curl -s "$API/api/v1/teams" -H "$HEADER")
get_team_id() { echo "$TEAMS_JSON" | python3 -c "import json,sys; ts=[t for t in json.load(sys.stdin) if t['name']=='$1']; print(ts[0]['id'] if ts else '')" ; }

YGGDRASIL_ID=$(get_team_id "Yggdrasil")
FLASKPOST_ID=$(get_team_id "Flaskpostorné")
VALBORG_ID_SEED=$(get_team_id "Valborgskommittén")

# Yggdrasil: broadcast email, opts email into Gruppkanal
if [ -n "$YGGDRASIL_ID" ]; then
  curl -sf -X PUT "$API/api/v1/teams/$YGGDRASIL_ID/notification-settings" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d '{"notification_email":"yggdrasil@malarscouterna.example.com","gruppkanal_channels":["email"]}' > /dev/null \
    && echo "  Yggdrasil: notification_email + gruppkanal set" || echo "  Yggdrasil: FAILED"
fi

# Flaskpostorné: broadcast email, opts email into Gruppkanal
if [ -n "$FLASKPOST_ID" ]; then
  curl -sf -X PUT "$API/api/v1/teams/$FLASKPOST_ID/notification-settings" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d '{"notification_email":"flaskpost@malarscouterna.example.com","gruppkanal_channels":["email"]}' > /dev/null \
    && echo "  Flaskpostorné: notification_email + gruppkanal set" || echo "  Flaskpostorné: FAILED"
fi

# Valborgskommittén: broadcast email, opts email into Gruppkanal
if [ -n "$VALBORG_ID_SEED" ]; then
  curl -sf -X PUT "$API/api/v1/teams/$VALBORG_ID_SEED/notification-settings" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d '{"notification_email":"valborg@malarscouterna.example.com","gruppkanal_channels":["email"]}' > /dev/null \
    && echo "  Valborgskommittén: notification_email + gruppkanal set" || echo "  Valborgskommittén: FAILED"
fi

# Utrustningsgruppen (manager team): always set broadcast email so issue/booking-approval events reach Mailpit
UTRUSTNING_ID=$(get_team_id "Utrustningsgruppen")
if [ -n "$UTRUSTNING_ID" ]; then
  curl -sf -X PUT "$API/api/v1/teams/$UTRUSTNING_ID/notification-settings" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d '{"notification_email":"utrustning@malarscouterna.example.com","gruppkanal_channels":["email"]}' > /dev/null \
    && echo "  Utrustningsgruppen: notification_email + gruppkanal set" || echo "  Utrustningsgruppen: FAILED"
fi

# Group default: email is in the default Gruppkanal for teams that have it configured
curl -sf -X PUT "$API/api/v1/group-settings/notification-defaults" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"defaults":{},"default_gruppkanal_channels":["email"]}' > /dev/null \
  && echo "  Group: default_gruppkanal_channels set to [email]" || echo "  Group: notification-defaults FAILED"

# Optional: link a dev GChat space for testing GChat notifications.
# Set DEV_GCHAT_KEY_PATH, DEV_GCHAT_SPACE_ID, and DEV_GCHAT_ADMIN_EMAIL in .env to enable.
# The key file must be placed in dev-secrets/ and will be read from the host path.
if [ -n "$DEV_GCHAT_KEY_PATH" ] && [ -n "$DEV_GCHAT_SPACE_ID" ] && [ -n "$DEV_GCHAT_ADMIN_EMAIL" ]; then
  echo "Configuring dev GChat integration (space: $DEV_GCHAT_SPACE_ID)..."
  if [ ! -f "$DEV_GCHAT_KEY_PATH" ]; then
    echo "  WARNING: DEV_GCHAT_KEY_PATH set but file not found: $DEV_GCHAT_KEY_PATH — skipping GChat setup"
  else
    KEY_JSON=$(cat "$DEV_GCHAT_KEY_PATH")
    # Upload the service account key (validates against Google API and adds gchat to enabled_channels)
    GCHAT_RESULT=$(curl -sf -X POST "$API/api/v1/group-settings/gchat-key" \
      -H "$HEADER" -H "Content-Type: application/json" \
      -d "{\"key_json\":$KEY_JSON,\"admin_email\":\"$DEV_GCHAT_ADMIN_EMAIL\"}" 2>&1) \
      && echo "  GChat key uploaded and validated" \
      || { echo "  GChat key upload FAILED: $GCHAT_RESULT"; echo "  Skipping space linking"; GCHAT_RESULT=""; }

    if [ -n "$GCHAT_RESULT" ]; then
      # Fetch fresh team list (IDs are stable but re-fetch for clarity)
      TEAMS_JSON=$(curl -s "$API/api/v1/teams" -H "$HEADER")
      get_team_id() { echo "$TEAMS_JSON" | python3 -c "import json,sys; ts=[t for t in json.load(sys.stdin) if t['name']=='$1']; print(ts[0]['id'] if ts else '')" ; }
      YGGDRASIL_ID=$(get_team_id "Yggdrasil")
      UTRUSTNING_ID=$(get_team_id "Utrustningsgruppen")

      # Yggdrasil (unit-level): link space + email+gchat in Gruppkanal
      if [ -n "$YGGDRASIL_ID" ]; then
        curl -sf -X PUT "$API/api/v1/teams/$YGGDRASIL_ID/gchat-space" \
          -H "$HEADER" -H "Content-Type: application/json" \
          -d "{\"gchat_space_id\":\"$DEV_GCHAT_SPACE_ID\"}" > /dev/null \
          && echo "  Yggdrasil: gchat_space_id set" || echo "  Yggdrasil: gchat-space FAILED"
        curl -sf -X PUT "$API/api/v1/teams/$YGGDRASIL_ID/notification-settings" \
          -H "$HEADER" -H "Content-Type: application/json" \
          -d '{"gruppkanal_channels":["email","gchat"]}' > /dev/null \
          && echo "  Yggdrasil: gruppkanal updated to [email, gchat]" || echo "  Yggdrasil: gruppkanal update FAILED"
      fi

      # Utrustningsgruppen (manager team): link space, email+gchat in Gruppkanal
      if [ -n "$UTRUSTNING_ID" ]; then
        curl -sf -X PUT "$API/api/v1/teams/$UTRUSTNING_ID/gchat-space" \
          -H "$HEADER" -H "Content-Type: application/json" \
          -d "{\"gchat_space_id\":\"$DEV_GCHAT_SPACE_ID\"}" > /dev/null \
          && echo "  Utrustningsgruppen: gchat_space_id set" || echo "  Utrustningsgruppen: gchat-space FAILED"
        curl -sf -X PUT "$API/api/v1/teams/$UTRUSTNING_ID/notification-settings" \
          -H "$HEADER" -H "Content-Type: application/json" \
          -d '{"gruppkanal_channels":["email","gchat"]}' > /dev/null \
          && echo "  Utrustningsgruppen: gruppkanal updated to [email, gchat]" || echo "  Utrustningsgruppen: gruppkanal update FAILED"
      fi
    fi
  fi
else
  echo "  (DEV_GCHAT_KEY_PATH/SPACE_ID/ADMIN_EMAIL not set — skipping GChat setup)"
fi

# Report issues on some quantity-tracked articles to demo status mix
echo ""
echo "Uploading product images..."
SEED_IMG_DIR="docs/seed-images"
if [ -d "$SEED_IMG_DIR" ]; then
  # Get all article groups and compute upload plan in one Python pass
  ARTICLES_JSON=$(curl -s "$API/api/v1/articles" -H "$HEADER")
  UPLOAD_PLAN=$(ARTICLES_JSON="$ARTICLES_JSON" SEED_IMG_DIR="$SEED_IMG_DIR" python3 << 'PYEOF'
import json, os, re, unicodedata, glob, sys

def simplify(s):
    s = unicodedata.normalize("NFD", s.lower())
    return "".join(c for c in s if unicodedata.category(c) != "Mn")

articles = json.loads(os.environ["ARTICLES_JSON"])
img_dir = os.environ["SEED_IMG_DIR"]

# Build article groups: simplified_name -> [{name, location_id, location_name}]
groups = {}
for a in articles:
    key = (a["commercial_name"], a["location_id"])
    if key not in groups:
        groups[key] = {"name": a["commercial_name"], "location_id": a["location_id"], "location_name": a["location_name"]}
by_name = {}
for g in groups.values():
    by_name.setdefault(simplify(g["name"]), []).append(g)
for v in by_name.values():
    v.sort(key=lambda x: x["location_name"])

descriptions = ["{name} ute i verkligheten", "{name} i skogen"]
group_idx = {}

files = sorted(glob.glob(os.path.join(img_dir, "*")))
for f in files:
    ext = os.path.splitext(f)[1].lower()
    if ext not in (".jpg", ".jpeg", ".png", ".webp", ".heic"):
        continue
    base = os.path.splitext(os.path.basename(f))[0]
    m = re.match(r"^(.+?)(?:-(\d+))?$", base.lower())
    file_key, file_num = m.group(1), int(m.group(2) or 1)
    if file_key not in by_name:
        continue
    locations = by_name[file_key]
    # Multi-location split: first half of numbered images → first location, rest → second
    if len(locations) > 1:
        target = locations[0 if file_num <= 2 else min(1, len(locations) - 1)]
    else:
        target = locations[0]
    gkey = (target["name"], target["location_id"])
    idx = group_idx.get(gkey, 0)
    group_idx[gkey] = idx + 1
    desc = descriptions[idx % 2].format(name=target["name"])
    print(json.dumps({"file": f, "name": target["name"], "location_id": target["location_id"], "title": target["name"], "description": desc}))
PYEOF
  )

  ATTRIBUTION="Teo, Mälarscouterna"
  TEO="X-Dev-Role-Override: leader-team-it"
  echo "$UPLOAD_PLAN" | while IFS= read -r LINE; do
    [ -z "$LINE" ] && continue
    file=$(echo "$LINE" | python3 -c "import json,sys; print(json.load(sys.stdin)['file'])")
    name=$(echo "$LINE" | python3 -c "import json,sys; print(json.load(sys.stdin)['name'])")
    location_id=$(echo "$LINE" | python3 -c "import json,sys; print(json.load(sys.stdin)['location_id'])")
    title=$(echo "$LINE" | python3 -c "import json,sys; print(json.load(sys.stdin)['title'])")
    description=$(echo "$LINE" | python3 -c "import json,sys; print(json.load(sys.stdin)['description'])")
    BASENAME=$(basename "$file")
    curl -sf -X POST "$API/api/v1/images/product" \
      -H "$TEO" \
      -F "file=@$file" \
      -F "commercial_name=$name" \
      -F "location_id=$location_id" \
      -F "title=$title" \
      -F "description=$description" \
      -F "attribution=$ATTRIBUTION" > /dev/null && echo "  $name → $BASENAME" || echo "  FAILED: $name → $BASENAME"
  done
else
  echo "  Skipped (no images in $SEED_IMG_DIR)"
fi

echo ""
echo "Reporting issues and setting article statuses..."

# Helper: upload an issue image and return the image_id
upload_issue_image() {
  local FILE=$1 PERSONA=$2
  curl -sf -X POST "$API/api/v1/images/issue" \
    -H "X-Dev-Role-Override: $PERSONA" \
    -F "file=@$FILE" | python3 -c "import json,sys; print(json.load(sys.stdin)['image_id'])"
}

# Helper: create an issue and return the issue_id (empty string on failure)
# Usage: create_issue ARTICLE_ID SEVERITY DESCRIPTION PERSONA [IMAGE_IDS_JSON] [BOOKING_ID]
create_issue() {
  local ARTICLE_ID=$1 SEVERITY=$2 DESCRIPTION=$3 PERSONA=$4
  local IMAGE_IDS="${5:-}" BOOKING_ID="${6:-}"
  [ -z "$ARTICLE_ID" ] && echo "" && return 0
  local BODY="{\"article_id\":\"$ARTICLE_ID\",\"severity\":\"$SEVERITY\",\"description\":\"$DESCRIPTION\""
  if [ -n "$IMAGE_IDS" ]; then BODY="$BODY,\"image_ids\":$IMAGE_IDS"; fi
  if [ -n "$BOOKING_ID" ]; then BODY="$BODY,\"booking_id\":\"$BOOKING_ID\""; fi
  BODY="$BODY}"
  curl -sf -X POST "$API/api/v1/issues" \
    -H "X-Dev-Role-Override: $PERSONA" -H "Content-Type: application/json" \
    -d "$BODY" 2>/dev/null | python3 -c "import json,sys; print(json.load(sys.stdin).get('id',''))" 2>/dev/null || echo ""
}

# Helper: resolve an issue (no-op if empty ID)
resolve_issue() {
  local ISSUE_ID=$1 PERSONA=$2
  [ -z "$ISSUE_ID" ] && return 0
  curl -sf -X PUT "$API/api/v1/issues/$ISSUE_ID" \
    -H "X-Dev-Role-Override: $PERSONA" -H "Content-Type: application/json" \
    -d '{"status":"resolved"}' > /dev/null || true
}

# Helper: set issue in_progress and add a comment (no-op if empty ID)
progress_issue() {
  local ISSUE_ID=$1 COMMENT=$2 PERSONA=$3 IMAGE_IDS="${4:-}"
  [ -z "$ISSUE_ID" ] && return 0
  curl -sf -X PUT "$API/api/v1/issues/$ISSUE_ID" \
    -H "X-Dev-Role-Override: $PERSONA" -H "Content-Type: application/json" \
    -d '{"status":"in_progress"}' > /dev/null || true
  local CBODY="{\"description\":\"$COMMENT\""
  if [ -n "$IMAGE_IDS" ]; then CBODY="$CBODY,\"image_ids\":$IMAGE_IDS"; fi
  CBODY="$CBODY}"
  curl -sf -X POST "$API/api/v1/issues/$ISSUE_ID/comments" \
    -H "X-Dev-Role-Override: $PERSONA" -H "Content-Type: application/json" \
    -d "$CBODY" > /dev/null || true
}

# Tältlampa LED: report 2 with issues
LAMP_IDS=$(curl -s "$API/api/v1/articles?search=T%C3%A4ltlampa%20LED" -H "$HEADER" | python3 -c "
import json,sys
ids = [a['id'] for a in json.load(sys.stdin)]
for i in ids: print(i)
")
LAMP1=$(echo "$LAMP_IDS" | sed -n '1p')
LAMP2=$(echo "$LAMP_IDS" | sed -n '2p')
LAMP3=$(echo "$LAMP_IDS" | sed -n '3p')

# LAMP1: open issue (usable), stays open
LAMP_IMG=$(upload_issue_image "$SEED_IMG_DIR/lykta.webp" "leader-yggdrasil")
create_issue "$LAMP1" "usable" "Blinkar ibland, verkar vara ett kontaktfel" "leader-yggdrasil" "[\"$LAMP_IMG\"]" > /dev/null
echo "  Tältlampa LED 1: open issue (usable, blinkar) + image"

# LAMP2: unusable issue → manager progresses → resolves → new unusable issue (open, in_progress)
LAMP_IMG2=$(upload_issue_image "$SEED_IMG_DIR/lykta.webp" "leader-yggdrasil")
LAMP_IMG3=$(upload_issue_image "$SEED_IMG_DIR/eldstad.webp" "leader-yggdrasil")
LAMP2_ISSUE1=$(create_issue "$LAMP2" "unusable" "Helt trasig, lyser inte alls" "leader-yggdrasil" "[\"$LAMP_IMG2\",\"$LAMP_IMG3\"]")
curl -sf -X PUT "$API/api/v1/articles/$LAMP2/status" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"status":"under_repair","comment":"Skickat för reparation"}' > /dev/null
resolve_issue "$LAMP2_ISSUE1" "manager-equipment"
# After resolve, article re-derives to ok. Now manager sets under_repair again (in progress).
curl -sf -X PUT "$API/api/v1/articles/$LAMP2/status" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"status":"ok","comment":"Reparerad, fungerar igen"}' > /dev/null
# Breaks again - new issue, now in_progress
LAMP2_ISSUE2=$(create_issue "$LAMP2" "unusable" "Trasig igen, samma problem som innan" "leader-yggdrasil")
LAMP_NOTE_IMG=$(upload_issue_image "$SEED_IMG_DIR/lykta.webp" "manager-equipment")
progress_issue "$LAMP2_ISSUE2" "Ser ut som att kontakten är oxiderad, behöver bytas" "manager-equipment" "[\"$LAMP_NOTE_IMG\"]"
echo "  Tältlampa LED 2: resolved issue + new in_progress issue + manager comment with image"

# LAMP3: under_repair directly (manager decision, no issue entity)
curl -sf -X PUT "$API/api/v1/articles/$LAMP3/status" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"status":"under_repair","comment":"Skickad för batteribyte","expected_available_date":"2026-07-10"}' > /dev/null
echo "  Tältlampa LED 3: under repair (beräknas klar 10 jul)"

# Lykta: archive one (manager decision, no issue entity)
LYKTA_IDS=$(curl -s "$API/api/v1/articles?search=Lykta" -H "$HEADER" | python3 -c "
import json,sys
ids = [a['id'] for a in json.load(sys.stdin)]
for i in ids: print(i)
")
LYKTA1=$(echo "$LYKTA_IDS" | sed -n '1p')
curl -sf -X PUT "$API/api/v1/articles/$LYKTA1/status" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"status":"archived","comment":"Uttjänt, ersätts inte"}' > /dev/null
echo "  Lykta: 1 archived"

# Stormkök: open issues on a couple
STORM_IDS=$(curl -s "$API/api/v1/articles?search=Stormk%C3%B6k" -H "$HEADER" | python3 -c "
import json,sys
ids = [a['id'] for a in json.load(sys.stdin) if a['individually_tracked']]
for i in ids: print(i)
")
STORM4=$(echo "$STORM_IDS" | sed -n '4p')
STORM5=$(echo "$STORM_IDS" | sed -n '5p')

STORM_IMG=$(upload_issue_image "$SEED_IMG_DIR/stormkok.webp" "leader-yggdrasil")
create_issue "$STORM4" "usable" "Brännaren flämtar lite" "leader-yggdrasil" "[\"$STORM_IMG\"]" > /dev/null
echo "  Stormkök 4: open issue (usable, flämtar) + image"

STORM_IMG2=$(upload_issue_image "$SEED_IMG_DIR/stormkok-2.webp" "leader-yggdrasil")
create_issue "$STORM5" "unusable" "Läcker bränsle, farligt att använda" "leader-yggdrasil" "[\"$STORM_IMG2\"]" > /dev/null
echo "  Stormkök 5: open issue (unusable, läcker) + image"

# Stormkök 7 (Östergården): incoming with expected date (manager decision, no issue entity)
STORM_OG_IDS=$(curl -s "$API/api/v1/articles?search=Stormk%C3%B6k" -H "$HEADER" | python3 -c "
import json,sys
for a in json.load(sys.stdin):
    if a['common_name'] == 'Stormkök 7': print(a['id']); break
")
if [ -n "$STORM_OG_IDS" ]; then
  curl -sf -X PUT "$API/api/v1/articles/$STORM_OG_IDS/status" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d '{"status":"incoming","comment":"Beställd, leverans väntas","expected_available_date":"2026-08-01"}' > /dev/null
  echo "  Stormkök 7 (Östergården): incoming (beräknas 1 aug)"
fi

# Helper: find booking item ID by article common_name
find_item() {
  local BOOKING=$1 NAME=$2 PERSONA=$3
  curl -s "$API/api/v1/bookings/$BOOKING" -H "X-Dev-Role-Override: $PERSONA" | python3 -c "
import json,sys
d = json.load(sys.stdin)
for i in d['items']:
    if i['common_name'] == '$NAME':
        print(i['id'])
        break
"
}

# Helper: find article ID by common_name
find_article() {
  local NAME=$1
  curl -s "$API/api/v1/articles?search=$(python3 -c "import urllib.parse; print(urllib.parse.quote('$NAME'))")" -H "$HEADER" | python3 -c "
import json,sys
for a in json.load(sys.stdin):
    if a['common_name'] == '$NAME':
        print(a['id'])
        break
"
}

TEAM_ID=$(curl -s "$API/api/v1/teams" -H "$LEADER" | python3 -c "import json,sys; print([u['id'] for u in json.load(sys.stdin) if u['name']=='Yggdrasil'][0])")

# ─── Article links (user guides, repair manuals) ───
# Links are scoped to the product type, so one copy carries the set for the whole group.
seed_link() {
  local NAME=$1 LABEL=$2 URL=$3 VISIBILITY=$4 ARTICLE_ID
  ARTICLE_ID=$(find_article "$NAME")
  if [ -z "$ARTICLE_ID" ]; then
    echo "  (article not found: $NAME)"
    return 0
  fi
  curl -sf -X POST "$API/api/v1/articles/$ARTICLE_ID/links" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d "{\"label\":\"$LABEL\",\"url\":\"$URL\",\"visibility\":\"$VISIBILITY\"}" > /dev/null
}

echo ""
echo "Adding article links..."
seed_link "Stormkök 1" "Användarinstruktion" "https://example.com/" "public"
seed_link "Stormkök 1" "Reparationsmanual" "https://example.org/" "trusted"
seed_link "Sibley 1" "Användarinstruktion" "https://example.net/" "public"
# Deliberately unreachable so the broken-links section in Kårinställningar has something to show.
seed_link "Tältlampa LED" "Reparationsmanual" "https://example.invalid/taltlampa-reparation" "public"
echo "Article links added."

# ─── Equipment packages ───
# Covers reuse the article images uploaded above. The last package has none, to
# show the placeholder. Arguments: name, description, tags (JSON), cover image
# title (may be empty), then one "product|location|quantity" per line.
seed_package() {
  local NAME=$1 DESCRIPTION=$2 TAGS=$3 COVER=$4 BODY PACKAGE_ID IMAGE_ID
  shift 4
  BODY=$(curl -sf "$API/api/v1/packages/catalog" -H "$HEADER" | python3 -c "
import json, sys
catalog = {(c['commercial_name'], c['location_name']): c['location_id'] for c in json.load(sys.stdin)}
name, description, tags, *lines = sys.argv[1:]
items = []
for line in lines:
    product, location, quantity = line.split('|')
    if (product, location) not in catalog:
        print(f'  (not in inventory: {product}, {location})', file=sys.stderr)
        continue
    items.append({'commercial_name': product, 'location_id': catalog[(product, location)], 'quantity': int(quantity)})
print(json.dumps({'name': name, 'description': description, 'tags': json.loads(tags), 'items': items}))
" "$NAME" "$DESCRIPTION" "$TAGS" "$@")
  PACKAGE_ID=$(curl -sf -X POST "$API/api/v1/packages" \
    -H "$HEADER" -H "Content-Type: application/json" \
    -d "$BODY" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")
  if [ -n "$COVER" ]; then
    IMAGE_ID=$(curl -sf "$API/api/v1/images/shared" -H "$HEADER" | python3 -c "import json,sys; print(next((i['id'] for i in json.load(sys.stdin) if i['title']==sys.argv[1]), ''))" "$COVER")
    if [ -n "$IMAGE_ID" ]; then
      curl -sf -X POST "$API/api/v1/packages/$PACKAGE_ID/image/from-shared" \
        -H "$HEADER" -H "Content-Type: application/json" \
        -d "{\"source_image_id\":\"$IMAGE_ID\",\"title\":\"$NAME\"}" > /dev/null
    else
      echo "  (no image titled $COVER)"
    fi
  fi
  echo "  $NAME"
}

echo ""
echo "Creating equipment packages..."
seed_package "Spårarhajk" "Tält, kök och ljus för en patrull över en natt." '["Spårare","Hajk"]' "Sibley" \
  "Sibley|Hajkförrådet|2" "Stormkök|Hajkförrådet|3" "Tältlampa LED|Hajkförrådet|4" "Brandfilt|Hajkförrådet|1"
seed_package "Kanottur" "För en dag på vattnet med lunch i land." '["Äventyrare","Paddling"]' "Kanot" \
  "Kanot|Hajkförrådet|2" "Tarp|Hajkförrådet|1" "Matkåsa|Hajkförrådet|4"
seed_package "Lägerkök" "Matlagning för hela avdelningen på läger." '["Äventyrare","Läger","Matlagning"]' "" \
  "Primus|Hajkförrådet|2" "Jägarpanna|Hajkförrådet|2" "Stormkök|Karsvik|2" "Brandfilt|Hajkförrådet|2"

# ─── Booking 1: Active booking in picked_up state (checked out right now) ───
echo ""
TODAY=$(date +%Y-%m-%d)
END_5D=$(date -d "+5 days" +%Y-%m-%d 2>/dev/null || date -v+5d +%Y-%m-%d)
echo "Creating booking 1 (active, picked_up, $TODAY to $END_5D)..."
BOOKING_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$TODAY\",\"end_date\":\"$END_5D\",\"used_by_team_id\":\"$TEAM_ID\",\"title\":\"Hajk med Yggdrasil\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")
echo "  Booking: $BOOKING_ID"

curl -sf -X POST "$API/api/v1/bookings/$BOOKING_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Sibley","quantity":2}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Stormk\u00f6k","quantity":2}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"T\u00e4ltlampa LED","quantity":3}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Brandfilt","quantity":2}' > /dev/null
echo "  Added: 2x Sibley, 2x Stormkök, 3x Tältlampa LED, 2x Brandfilt"

curl -sf -X POST "$API/api/v1/bookings/$BOOKING_ID/submit" -H "$LEADER" > /dev/null
# Sibley is low-approval, so manager needs to approve before pickup
curl -sf -X POST "$API/api/v1/bookings/$BOOKING_ID/approve" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"message":"Godkänt, ha en bra hajk!"}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING_ID/pickup" -H "$LEADER" > /dev/null
echo "  Status: picked_up"

# Pick up everything
ITEMS_JSON=$(curl -s "$API/api/v1/bookings/$BOOKING_ID" -H "$LEADER")
echo "$ITEMS_JSON" | python3 -c "
import json,sys
d = json.load(sys.stdin)
for i in d['items']:
    print(i['id'], i['common_name'])
" | while read ID NAME; do
  curl -sf -X PUT "$API/api/v1/bookings/$BOOKING_ID/items/$ID/pickup" \
    -H "$LEADER" -H "Content-Type: application/json" \
    -d '{"pickup_status":"picked_up"}' > /dev/null
done
echo "  Picked up all items"

# Return Sibley 1 as OK
SIBLEY1_ITEM=$(find_item "$BOOKING_ID" "Sibley 1" "leader-yggdrasil")
curl -sf -X PUT "$API/api/v1/bookings/$BOOKING_ID/items/$SIBLEY1_ITEM/return" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"return_status":"returned_ok"}' > /dev/null
echo "  Sibley 1: returned OK"

# Return Sibley 2 as reported_usable, then create issue linked to booking
SIBLEY2_ITEM=$(find_item "$BOOKING_ID" "Sibley 2" "leader-yggdrasil")
SIBLEY2_ART=$(find_article "Sibley 2")
SIBLEY_ISSUE_IMG1=$(upload_issue_image "$SEED_IMG_DIR/sibley.webp" "leader-yggdrasil")
curl -sf -X PUT "$API/api/v1/bookings/$BOOKING_ID/items/$SIBLEY2_ITEM/return" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"return_status":"reported_usable"}' > /dev/null
SIBLEY_ISSUE1=$(create_issue "$SIBLEY2_ART" "usable" "Liten reva i duken" "leader-yggdrasil" "[\"$SIBLEY_ISSUE_IMG1\"]" "$BOOKING_ID")
echo "  Sibley 2: returned reported_usable + issue created (booking-linked) + image"

# Manager acknowledges: set in_progress, adds comment, sets under_repair on article
progress_issue "$SIBLEY_ISSUE1" "Skickat till lagning" "manager-equipment"
curl -sf -X PUT "$API/api/v1/articles/$SIBLEY2_ART/status" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"status":"under_repair","comment":"Skickat till lagning"}' > /dev/null
# Resolves - article re-derives to ok
resolve_issue "$SIBLEY_ISSUE1" "manager-equipment"
curl -sf -X PUT "$API/api/v1/articles/$SIBLEY2_ART/status" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"status":"ok"}' > /dev/null
echo "  Sibley 2: issue resolved → ok"

# Leader reports again (unusable) - new open issue
SIBLEY_ISSUE_IMG2=$(upload_issue_image "$SEED_IMG_DIR/sibley-2.webp" "leader-yggdrasil")
SIBLEY_ISSUE2=$(create_issue "$SIBLEY2_ART" "unusable" "Revan har öppnat sig igen, går inte att använda" "leader-yggdrasil" "[\"$SIBLEY_ISSUE_IMG2\"]")
echo "  Sibley 2: new open issue (unusable, reva öppnat sig) + image"

# Manager sets in_progress and under_repair
progress_issue "$SIBLEY_ISSUE2" "Ny lagning behövs, skickar iväg igen" "manager-equipment"
curl -sf -X PUT "$API/api/v1/articles/$SIBLEY2_ART/status" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"status":"under_repair","comment":"Ny lagning behövs"}' > /dev/null
echo "  Sibley 2: issue in_progress, article under_repair"

# ─── Standalone issue reports (not from bookings) ───
echo ""
echo "Creating standalone issue reports..."

# Jägarpanna: open issue (usable)
JAGAR_ID=$(curl -s "$API/api/v1/articles?search=J%C3%A4garpanna" -H "$HEADER" | python3 -c "import json,sys; arts=json.load(sys.stdin); print(arts[0]['id'] if arts else '')")
if [ -n "$JAGAR_ID" ]; then
  create_issue "$JAGAR_ID" "usable" "Rostfläckar på pannan, bör rengöras" "leader-yggdrasil" > /dev/null
  echo "  Jägarpanna: open issue (usable, rostfläckar)"
fi

# ─── Booking 2: Confirmed, reserved for next week (not yet picked up) ───
echo ""
START_7D=$(date -d "+7 days" +%Y-%m-%d 2>/dev/null || date -v+7d +%Y-%m-%d)
END_12D=$(date -d "+12 days" +%Y-%m-%d 2>/dev/null || date -v+12d +%Y-%m-%d)
echo "Creating booking 2 (confirmed, $START_7D to $END_12D)..."
BOOKING2_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$START_7D\",\"end_date\":\"$END_12D\",\"used_by_team_id\":\"$TEAM_ID\",\"title\":\"Sommarläger vid Karsvik, 12 utmanare + 3 ledare\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")

curl -sf -X POST "$API/api/v1/bookings/$BOOKING2_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Brandfilt","quantity":2}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING2_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Primus","quantity":1}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING2_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Matk\u00e5sa","quantity":2}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING2_ID/submit" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"message":"Behöver hämta på fredag kväll, går det bra?"}' > /dev/null
echo "  Booking 2 (confirmed): 2x Brandfilt, 1x Primus, 2x Matkåsa"

# ─── Booking 3: Submitted, waiting for approval (leader booked Sibley = low) ───
echo ""
FLASKPOST="X-Dev-Role-Override: leader-flaskpost"
FLASK_TEAM_ID=$(curl -s "$API/api/v1/teams" -H "$FLASKPOST" | python3 -c "import json,sys; print([u['id'] for u in json.load(sys.stdin) if u['name']=='Flaskpostorné'][0])")
START_14D=$(date -d "+14 days" +%Y-%m-%d 2>/dev/null || date -v+14d +%Y-%m-%d)
END_16D=$(date -d "+16 days" +%Y-%m-%d 2>/dev/null || date -v+16d +%Y-%m-%d)
echo "Creating booking 3 (submitted, awaiting approval, $START_14D to $END_16D)..."
BOOKING3_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$FLASKPOST" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$START_14D\",\"end_date\":\"$END_16D\",\"used_by_team_id\":\"$FLASK_TEAM_ID\",\"title\":\"Helgutflykt med Flaskpostorné, övernattning vid sjön\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")

curl -sf -X POST "$API/api/v1/bookings/$BOOKING3_ID/items" \
  -H "$FLASKPOST" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Sibley","quantity":1}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING3_ID/items" \
  -H "$FLASKPOST" -H "Content-Type: application/json" \
  -d "{\"commercial_name\":\"Stormkök\",\"quantity\":2}" > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING3_ID/submit" \
  -H "$FLASKPOST" -H "Content-Type: application/json" \
  -d '{"message":"Vi är 8 scouter och 2 ledare, behöver ett stort tält för samling"}' > /dev/null
echo "  Booking 3 (submitted): 1x Sibley (low), 2x Stormkök — waiting for approval"

# ─── Booking 4: Trusted team booking (auto-confirmed despite low approval) ───
echo ""
PROJECT_LEADER="X-Dev-Role-Override: project-unit-leader"
VALBORG_ID=$(curl -s "$API/api/v1/teams" -H "$PROJECT_LEADER" | python3 -c "import json,sys; print([u['id'] for u in json.load(sys.stdin) if u['name']=='Valborgskommittén'][0])")
START_21D=$(date -d "+21 days" +%Y-%m-%d 2>/dev/null || date -v+21d +%Y-%m-%d)
END_22D=$(date -d "+22 days" +%Y-%m-%d 2>/dev/null || date -v+22d +%Y-%m-%d)
echo "Creating booking 4 (trusted team, auto-confirmed, $START_21D to $END_22D)..."
BOOKING4_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$PROJECT_LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$START_21D\",\"end_date\":\"$END_22D\",\"used_by_team_id\":\"$VALBORG_ID\",\"title\":\"Valborg 2026 — uppställning och fest\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")

curl -sf -X POST "$API/api/v1/bookings/$BOOKING4_ID/items" \
  -H "$PROJECT_LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Sibley","quantity":1}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING4_ID/items" \
  -H "$PROJECT_LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Brandfilt","quantity":3}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING4_ID/submit" -H "$PROJECT_LEADER" > /dev/null
echo "  Booking 4 (confirmed): 1x Sibley (low, auto-approved via trusted team), 3x Brandfilt"

# ─── Booking 5: Returned booking from two weeks ago ───
echo ""
START_PAST=$(date -d "-14 days" +%Y-%m-%d 2>/dev/null || date -v-14d +%Y-%m-%d)
END_PAST=$(date -d "-10 days" +%Y-%m-%d 2>/dev/null || date -v-10d +%Y-%m-%d)
echo "Creating booking 5 (returned, $START_PAST to $END_PAST)..."
BOOKING5_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$TODAY\",\"end_date\":\"$TODAY\",\"used_by_team_id\":\"$TEAM_ID\",\"title\":\"Helgövning i skogen\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")
backdate_booking "$BOOKING5_ID" "$START_PAST" "$END_PAST"

curl -sf -X POST "$API/api/v1/bookings/$BOOKING5_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Vindskydd","quantity":2}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING5_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Presenning","quantity":1}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING5_ID/submit" -H "$LEADER" > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING5_ID/pickup" -H "$LEADER" > /dev/null

ITEMS5_JSON=$(curl -s "$API/api/v1/bookings/$BOOKING5_ID" -H "$LEADER")
echo "$ITEMS5_JSON" | python3 -c "
import json,sys
d = json.load(sys.stdin)
for i in d['items']:
    print(i['id'])
" | while read ID; do
  curl -sf -X PUT "$API/api/v1/bookings/$BOOKING5_ID/items/$ID/pickup" \
    -H "$LEADER" -H "Content-Type: application/json" \
    -d '{"pickup_status":"picked_up"}' > /dev/null
  curl -sf -X PUT "$API/api/v1/bookings/$BOOKING5_ID/items/$ID/return" \
    -H "$LEADER" -H "Content-Type: application/json" \
    -d '{"return_status":"returned_ok"}' > /dev/null
done
curl -sf -X POST "$API/api/v1/bookings/$BOOKING5_ID/return" -H "$LEADER" > /dev/null
echo "  Booking 5 (returned): 2x Vindskydd, 1x Presenning"

# ─── Booking 6: Manager's own booking (confirmed) ───
echo ""
MANAGER="X-Dev-Role-Override: manager-equipment"
START_10D=$(date -d "+10 days" +%Y-%m-%d 2>/dev/null || date -v+10d +%Y-%m-%d)
END_11D=$(date -d "+11 days" +%Y-%m-%d 2>/dev/null || date -v+11d +%Y-%m-%d)
echo "Creating booking 6 (manager's own, confirmed, $START_10D to $END_11D)..."
BOOKING6_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$MANAGER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$START_10D\",\"end_date\":\"$END_11D\",\"title\":\"Inventering av Hajkförrådet\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")

curl -sf -X POST "$API/api/v1/bookings/$BOOKING6_ID/items" \
  -H "$MANAGER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Lykta","quantity":2}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING6_ID/submit" -H "$MANAGER" > /dev/null
echo "  Booking 6 (confirmed): 2x Lykta (manager's personal booking)"

# ─── Booking 7: Rejected → edited → resubmitted (approval conversation) ───
echo ""
START_25D=$(date -d "+25 days" +%Y-%m-%d 2>/dev/null || date -v+25d +%Y-%m-%d)
END_27D=$(date -d "+27 days" +%Y-%m-%d 2>/dev/null || date -v+27d +%Y-%m-%d)
echo "Creating booking 7 (rejected then resubmitted, $START_25D to $END_27D)..."
BOOKING7_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$START_25D\",\"end_date\":\"$END_27D\",\"used_by_team_id\":\"$TEAM_ID\",\"title\":\"Hajk med Yggdrasil — behöver tält och tarp\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")

curl -sf -X POST "$API/api/v1/bookings/$BOOKING7_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Sibley","quantity":2}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING7_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Tarp","quantity":2}' > /dev/null

# Leader submits with explanation
curl -sf -X POST "$API/api/v1/bookings/$BOOKING7_ID/submit" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"message":"Vi ska på hajk med 15 utmanare, behöver 2 Sibley för att alla ska få plats. Tarparna behövs som regnskydd."}' > /dev/null
echo "  Submitted with message"

# Manager rejects
curl -sf -X POST "$API/api/v1/bookings/$BOOKING7_ID/reject" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"message":"Sibley 2 är under reparation just nu, boka bara 1 Sibley + 1 Vindskydd istället. Tarparna är ok."}' > /dev/null
echo "  Manager rejected with feedback"

# Leader removes one Sibley, adds a Vindskydd
curl -sf -X POST "$API/api/v1/bookings/$BOOKING7_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Vindskydd","quantity":1}' > /dev/null

SIBLEY_ITEM=$(curl -s "$API/api/v1/bookings/$BOOKING7_ID" -H "$LEADER" | python3 -c "
import json,sys
d = json.load(sys.stdin)
for i in d['items']:
    if i['commercial_name'] == 'Sibley':
        print(i['id'])
        break
")
curl -sf -X DELETE "$API/api/v1/bookings/$BOOKING7_ID/items/$SIBLEY_ITEM" -H "$LEADER" > /dev/null

# Leader resubmits with response
curl -sf -X POST "$API/api/v1/bookings/$BOOKING7_ID/submit" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"message":"Ändrat till 1x Sibley + 1x Vindskydd som du föreslog, tack!"}' > /dev/null
echo "  Leader edited and resubmitted"
echo "  Booking 7 (submitted): 1x Sibley, 2x Tarp, 1x Vindskydd — approval conversation with 3 events"

# ─── Booking 8: Force-approval on freely bookable items ───
echo ""
START_30D=$(date -d "+30 days" +%Y-%m-%d 2>/dev/null || date -v+30d +%Y-%m-%d)
END_32D=$(date -d "+32 days" +%Y-%m-%d 2>/dev/null || date -v+32d +%Y-%m-%d)
echo "Creating booking 8 (force-approval, $START_30D to $END_32D)..."
BOOKING8_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$START_30D\",\"end_date\":\"$END_32D\",\"used_by_team_id\":\"$TEAM_ID\",\"title\":\"Prova-på-dag för nya scouter\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")

curl -sf -X POST "$API/api/v1/bookings/$BOOKING8_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"commercial_name\":\"Stormkök\",\"quantity\":3}" > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING8_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Brandfilt","quantity":2}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING8_ID/submit" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"message":"Första gången vi gör detta, vill gärna att ni kollar att vi bokar rätt grejer?","force_approval":true}' > /dev/null
echo "  Booking 8 (submitted, force-approval): 3x Stormkök, 2x Brandfilt — leader asked for review"

# ─── Booking 9: Draft with items, backdated to trigger the auto-archive warning ───
# Group defaults (see docs/implementation/pre-release.md "Booking auto-archive setting"): a draft (with
# or without items - the deadline runs from created_at) is archived after 3 days.
# Backdating created_at puts the deadline ~23.5h out, inside the hourly job's 23-24h
# warning window - so a reseed reliably produces a booking_archive_warning email/GChat
# notification on the next check (every minute in dev).
echo ""
START_40D=$(date -d "+40 days" +%Y-%m-%d 2>/dev/null || date -v+40d +%Y-%m-%d)
END_42D=$(date -d "+42 days" +%Y-%m-%d 2>/dev/null || date -v+42d +%Y-%m-%d)
echo "Creating booking 9 (draft with items, backdated for auto-archive warning)..."
BOOKING9_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$START_40D\",\"end_date\":\"$END_42D\",\"used_by_team_id\":\"$TEAM_ID\",\"title\":\"Höstläger — planering pågår\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")

curl -sf -X POST "$API/api/v1/bookings/$BOOKING9_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Stormkök","quantity":1}' > /dev/null

$DB_PSQL -c "
  UPDATE bookings SET created_at = (now() - interval '3 days') + interval '23 hours 30 minutes'
  WHERE id = '$BOOKING9_ID';
" > /dev/null
echo "  Booking 9 (draft, left unsubmitted): 1x Stormkök — backdated to trigger the archive-warning notification"

# ─── Booking 10: Rejected and never resubmitted, backdated to trigger the auto-archive warning ───
# Default: a rejected booking awaiting resubmission is archived after 7 days.
echo ""
START_45D=$(date -d "+45 days" +%Y-%m-%d 2>/dev/null || date -v+45d +%Y-%m-%d)
END_47D=$(date -d "+47 days" +%Y-%m-%d 2>/dev/null || date -v+47d +%Y-%m-%d)
echo "Creating booking 10 (rejected, not resubmitted, backdated for auto-archive warning)..."
BOOKING10_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$START_45D\",\"end_date\":\"$END_47D\",\"used_by_team_id\":\"$TEAM_ID\",\"title\":\"Vinterhajk — väntar på svar\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")

curl -sf -X POST "$API/api/v1/bookings/$BOOKING10_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Vindskydd","quantity":1}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING10_ID/submit" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"force_approval":true}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING10_ID/reject" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"message":"Kolla lagerstatus för Vindskydd innan ni skickar in igen."}' > /dev/null

$DB_PSQL -c "
  UPDATE bookings SET updated_at = (now() - interval '7 days') + interval '23 hours 30 minutes'
  WHERE id = '$BOOKING10_ID';
" > /dev/null
echo "  Booking 10 (rejected, not resubmitted): 1x Vindskydd — backdated to trigger the archive-warning notification"

# ─── Booking 11 & 12: Overdue item blocking a waiting booking (docs/implementation/delayed-return-swap.md) ───
# Fana is a singleton (exactly 1 unit in the seed CSV, approval_level=high), so no
# equivalent unit ever exists to auto-swap into - the block persists indefinitely for
# demo purposes, instead of the nightly job silently resolving it within a minute (dev
# interval) the way it would for any product with a spare unit. Booking 11's dates are
# backdated well past both its own end_date and the nightly job's 48h grace period, so
# it shows up as overdue immediately. Booking 12's dates already started but don't
# overlap booking 11's original window, so it can still be assigned the same physical
# Fana - reproducing exactly the scenario blocked_items/delay-preview are built for.
echo ""
echo "Creating booking 11 (overdue, holding the only Fana, never returned)..."
START_BLOCK_PAST=$(date -d "-10 days" +%Y-%m-%d 2>/dev/null || date -v-10d +%Y-%m-%d)
END_BLOCK_PAST=$(date -d "-5 days" +%Y-%m-%d 2>/dev/null || date -v-5d +%Y-%m-%d)
BOOKING11_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$TODAY\",\"end_date\":\"$TODAY\",\"used_by_team_id\":\"$TEAM_ID\",\"title\":\"Nationaldagsfirande — Yggdrasil\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")
backdate_booking "$BOOKING11_ID" "$START_BLOCK_PAST" "$END_BLOCK_PAST"

curl -sf -X POST "$API/api/v1/bookings/$BOOKING11_ID/items" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Fana","quantity":1}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING11_ID/submit" -H "$LEADER" > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING11_ID/approve" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"message":"Godkänt."}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING11_ID/pickup" -H "$LEADER" > /dev/null

FANA_ITEM11=$(find_item "$BOOKING11_ID" "Fana" "leader-yggdrasil")
curl -sf -X PUT "$API/api/v1/bookings/$BOOKING11_ID/items/$FANA_ITEM11/pickup" \
  -H "$LEADER" -H "Content-Type: application/json" \
  -d '{"pickup_status":"picked_up"}' > /dev/null
# Left un-returned on purpose - never marked delayed, never returned. Once the nightly
# job's grace period has passed it becomes "overdue with no return status at all",
# exactly like a leader who simply forgot.
echo "  Booking 11 (picked_up, overdue): 1x Fana — never returned, will show as blocking booking 12"

echo ""
echo "Creating booking 12 (confirmed, waiting on the same Fana)..."
START_BLOCK_NOW=$(date -d "-2 days" +%Y-%m-%d 2>/dev/null || date -v-2d +%Y-%m-%d)
END_BLOCK_NOW=$(date -d "+3 days" +%Y-%m-%d 2>/dev/null || date -v+3d +%Y-%m-%d)
BOOKING12_ID=$(curl -s -X POST "$API/api/v1/bookings" \
  -H "$FLASKPOST" -H "Content-Type: application/json" \
  -d "{\"start_date\":\"$TODAY\",\"end_date\":\"$TODAY\",\"used_by_team_id\":\"$FLASK_TEAM_ID\",\"title\":\"Flaggceremoni — Flaskpostorné\"}" | python3 -c "import json,sys; print(json.load(sys.stdin)['id'])")
backdate_booking "$BOOKING12_ID" "$START_BLOCK_NOW" "$END_BLOCK_NOW"

curl -sf -X POST "$API/api/v1/bookings/$BOOKING12_ID/items" \
  -H "$FLASKPOST" -H "Content-Type: application/json" \
  -d '{"commercial_name":"Fana","quantity":1}' > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING12_ID/submit" -H "$FLASKPOST" > /dev/null
curl -sf -X POST "$API/api/v1/bookings/$BOOKING12_ID/approve" \
  -H "$HEADER" -H "Content-Type: application/json" \
  -d '{"message":"Godkänt."}' > /dev/null
echo "  Booking 12 (confirmed, blocked): 1x Fana — same physical flag as booking 11, shows blocked_items warning on the booking detail page"

echo ""
echo "Upserting personas into users table..."
for PERSONA in manager-equipment project-unit-leader project-leader leader-team-it leader-yggdrasil leader-flaskpost view-only; do
  curl -sf "$API/api/v1/me" -H "X-Dev-Role-Override: $PERSONA" > /dev/null && echo "  Upserted: $PERSONA" || echo "  Skipped: $PERSONA"
done

echo ""
echo "Done."

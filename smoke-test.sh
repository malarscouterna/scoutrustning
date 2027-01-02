#!/bin/bash
# SSR smoke test - verifies every page renders without 500 errors.
# Requires docker compose to be running and seeded (./dev-seed.sh).
#
# Usage: ./smoke-test.sh
#
# Detects dev vs demo mode from .env and tests expected behavior for each:
# - Dev: persona cookies work without OIDC, auto-fallback to default persona
# - Demo: persona cookies require OIDC, unauthenticated users redirected to login

set -e

# Load mode from .env
if [ -f .env ]; then
  eval "$(grep -E '^(DEV_MODE|DEMO_MODE)=' .env)"
fi
DEV_MODE="${DEV_MODE:-true}"
DEMO_MODE="${DEMO_MODE:-false}"

WEB="${WEB:-http://localhost:3000}"
API="${API:-http://localhost:8080}"
LEADER_COOKIE="Cookie: dev-persona=leader-yggdrasil"
MANAGER_COOKIE="Cookie: dev-persona=manager-equipment"

PASS=0
FAIL=0
FAILURES=""

check() {
  local label="$1" url="$2" cookie="$3" expect="${4:-200}"
  local code
  code=$(curl -s -o /dev/null -w '%{http_code}' "$url" -H "$cookie" --max-time 10 2>/dev/null)
  if [ "$code" = "$expect" ]; then
    PASS=$((PASS + 1))
  else
    FAIL=$((FAIL + 1))
    FAILURES="${FAILURES}\n  FAIL: ${label} - expected ${expect}, got ${code}"
  fi
}

# Check that a URL returns one of the allowed HTTP codes
check_one_of() {
  local label="$1" url="$2" cookie="$3" allowed="$4"
  local code
  code=$(curl -s -o /dev/null -w '%{http_code}' "$url" -H "$cookie" --max-time 10 2>/dev/null)
  for want in $allowed; do
    if [ "$code" = "$want" ]; then
      PASS=$((PASS + 1))
      return
    fi
  done
  FAIL=$((FAIL + 1))
  FAILURES="${FAILURES}\n  FAIL: ${label} - expected one of [${allowed}], got ${code}"
}

# Check that a page body does NOT contain a string
check_not_contains() {
  local label="$1" url="$2" cookie="$3" forbidden="$4"
  local body
  body=$(curl -s "$url" -H "$cookie" --max-time 10 2>/dev/null)
  if echo "$body" | grep -q "$forbidden"; then
    FAIL=$((FAIL + 1))
    FAILURES="${FAILURES}\n  FAIL: ${label} - page contains '${forbidden}'"
  else
    PASS=$((PASS + 1))
  fi
}

# Check that a URL body contains a string
check_contains() {
  local label="$1" url="$2" needle="$3"
  local body
  body=$(curl -s "$url" --max-time 10 2>/dev/null)
  if echo "$body" | grep -q "$needle"; then
    PASS=$((PASS + 1))
  else
    FAIL=$((FAIL + 1))
    FAILURES="${FAILURES}\n  FAIL: ${label} - body does not contain '${needle}'"
  fi
}

echo "Mode: DEV_MODE=$DEV_MODE, DEMO_MODE=$DEMO_MODE"
echo "Waiting for web server..."
if [ "$DEMO_MODE" = "true" ]; then
  # In demo mode, unauthenticated requests redirect - wait for welcome page
  until curl -sf "$WEB/welcome" -o /dev/null 2>/dev/null; do sleep 1; done
else
  until curl -sf "$WEB" -H "$LEADER_COOKIE" -o /dev/null 2>/dev/null; do sleep 1; done
fi
echo "Web server ready."

# Fetch real IDs for dynamic routes
BOOKING_ID=$(curl -s "$API/api/v1/bookings" -H "X-Dev-Role-Override: leader-yggdrasil" \
  | python3 -c "import json,sys; bs=json.load(sys.stdin); print(bs[0]['id'] if bs else '')" 2>/dev/null)
ARTICLE_ID=$(curl -s "$API/api/v1/articles" -H "X-Dev-Role-Override: manager-equipment" \
  | python3 -c "import json,sys; arts=json.load(sys.stdin); print(arts[0]['id'] if arts else '')" 2>/dev/null)
TEAM_ID=$(curl -s "$API/api/v1/teams" -H "X-Dev-Role-Override: manager-equipment" \
  | python3 -c "import json,sys; teams=json.load(sys.stdin); print(teams[0]['id'] if teams else '')" 2>/dev/null)
ISSUE_ID=$(curl -s "$API/api/v1/issues" -H "X-Dev-Role-Override: manager-equipment" \
  | python3 -c "import json,sys; issues=json.load(sys.stdin); print(issues[0]['id'] if issues else '')" 2>/dev/null)

echo "Using booking_id=${BOOKING_ID:-<none>}, article_id=${ARTICLE_ID:-<none>}, issue_id=${ISSUE_ID:-<none>}"
echo ""

# Public API paths must reach the Go API without a session in every mode.
echo "Testing health and public API through the web origin..."
check_contains "Web health (public)" "$WEB/healthz" '^ok$'
check "Metrics not public" "$WEB/metrics" "$LEADER_COOKIE" "$([ "$DEMO_MODE" = "true" ] && echo 302 || echo 404)"
check "Health (public)" "$WEB/api/health" "" 200
check_contains "Health status" "$WEB/api/health" '"status":"ok"'
check_contains "Health instance marker" "$WEB/api/health" '"instance_id"'
check_one_of "Public logo (public)" "$WEB/api/v1/public/groups/766/logo" "" "200 404"

if [ "$DEMO_MODE" = "true" ]; then
  # ============================================================
  # DEMO MODE: unauthenticated users must be redirected to login
  # Persona cookies without OIDC session must not grant access
  # ============================================================

  echo "Testing demo mode: unauthenticated access blocked..."
  NO_COOKIE="Cookie: "
  check "Home (no auth->welcome)"     "$WEB/"        "$NO_COOKIE"  "302"
  check "Browse (no auth->welcome)"   "$WEB/browse"  "$NO_COOKIE"  "302"
  check "Book (no auth->welcome)"     "$WEB/book"    "$NO_COOKIE"  "302"
  check "Welcome page (public)"       "$WEB/welcome" "$NO_COOKIE"  "200"

  echo "Testing demo mode: persona cookie without OIDC blocked..."
  check "Home (persona no OIDC->welcome)"    "$WEB/"        "$LEADER_COOKIE"   "302"
  check "Browse (persona no OIDC->welcome)"  "$WEB/browse"  "$MANAGER_COOKIE"  "302"

  echo "Testing demo mode: welcome page has no persona switcher..."
  check_not_contains "Welcome (no switcher)" "$WEB/welcome" "$NO_COOKIE" "Dev persona"

else
  # ============================================================
  # DEV MODE: persona cookies work, auto-fallback to default
  # ============================================================

  # --- Static pages (leader) ---
  echo "Testing static pages (leader)..."
  check "Home"       "$WEB/"          "$LEADER_COOKIE"
  check "Browse"     "$WEB/browse"    "$LEADER_COOKIE"
  check "Book"       "$WEB/book"      "$LEADER_COOKIE"
  check "Bookings"   "$WEB/bookings"  "$LEADER_COOKIE"
  check "Issues"     "$WEB/issues"    "$LEADER_COOKIE"
  check "Issues new" "$WEB/issues/new" "$LEADER_COOKIE"
  check "Guide"      "$WEB/guide"     "$LEADER_COOKIE"
  check "GDPR"       "$WEB/gdpr"      "$LEADER_COOKIE"
  check "Settings profile" "$WEB/settings/profile" "$LEADER_COOKIE"
  check "Settings team"    "$WEB/settings/team"    "$LEADER_COOKIE"
  check "Welcome"    "$WEB/welcome"   "$LEADER_COOKIE"
  check "Join"       "$WEB/join"      "$LEADER_COOKIE"

  # --- Static pages (manager) ---
  echo "Testing static pages (manager)..."
  check "Browse (mgr)"     "$WEB/browse"        "$MANAGER_COOKIE"
  check "Issues (mgr)"     "$WEB/issues"        "$MANAGER_COOKIE"
  check "Issues new (mgr)" "$WEB/issues/new"    "$MANAGER_COOKIE"
  check "Settings profile (mgr)"       "$WEB/settings/profile"             "$MANAGER_COOKIE"
  check "Settings team (mgr)"          "$WEB/settings/team"                "$MANAGER_COOKIE"
  check "Settings group (mgr)"         "$WEB/settings/group"               "$MANAGER_COOKIE"
  check "Settings group teams"         "$WEB/settings/group/teams"         "$MANAGER_COOKIE"
  if [ -n "$TEAM_ID" ]; then
    check "Settings group team dialog"   "$WEB/settings/group/teams?team=$TEAM_ID" "$MANAGER_COOKIE"
  fi
  check "Settings group equipment"     "$WEB/settings/group/equipment"     "$MANAGER_COOKIE"
  check "Settings group notifications" "$WEB/settings/group/notifications" "$MANAGER_COOKIE"
  check "Settings kit (mgr)"           "$WEB/settings/kit"                 "$MANAGER_COOKIE"
  check "New article"      "$WEB/articles/new"   "$MANAGER_COOKIE"

  # --- Dynamic pages ---
  if [ -n "$BOOKING_ID" ]; then
    echo "Testing booking detail..."
    check "Booking detail (leader)"  "$WEB/bookings/$BOOKING_ID"  "$LEADER_COOKIE"
    check "Booking detail (mgr)"    "$WEB/bookings/$BOOKING_ID"  "$MANAGER_COOKIE"
  fi

  if [ -n "$ARTICLE_ID" ]; then
    echo "Testing article pages..."
    check "Article detail (leader)"  "$WEB/articles/$ARTICLE_ID"       "$LEADER_COOKIE"
    check "Article detail (mgr)"    "$WEB/articles/$ARTICLE_ID"       "$MANAGER_COOKIE"
    check "Article edit (mgr)"      "$WEB/articles/$ARTICLE_ID/edit"  "$MANAGER_COOKIE"
  fi

  if [ -n "$ISSUE_ID" ]; then
    echo "Testing issue detail..."
    check "Issue detail (leader)"  "$WEB/issues/$ISSUE_ID"  "$LEADER_COOKIE"
    check "Issue detail (mgr)"    "$WEB/issues/$ISSUE_ID"  "$MANAGER_COOKIE"
  fi

  # --- Access control: manager-only pages redirect for leaders ---
  echo "Testing access control redirects..."
  check "New article (leader->redirect)"     "$WEB/articles/new"  "$LEADER_COOKIE"  "302"
  if [ -n "$ARTICLE_ID" ]; then
    check "Article edit (leader->redirect)"  "$WEB/articles/$ARTICLE_ID/edit"  "$LEADER_COOKIE"  "302"
  fi

  # /settings is linked from emails, so it redirects to the profile page.
  check "Settings (redirect)"  "$WEB/settings"  "$LEADER_COOKIE"  "307"
  for page in group group/teams group/equipment group/notifications; do
    check "Settings $page (leader->redirect)" "$WEB/settings/$page" "$LEADER_COOKIE" "302"
  done

  # --- View-only persona ---
  echo "Testing view-only persona..."
  VIEW_COOKIE="Cookie: dev-persona=view-only"
  check "Browse (view-only)"   "$WEB/browse"    "$VIEW_COOKIE"
  check "Issues (view-only)"   "$WEB/issues"    "$VIEW_COOKIE"
  check "Settings (view-only)" "$WEB/settings/profile"  "$VIEW_COOKIE"
  check "Settings kit (view-only->redirect)" "$WEB/settings/kit" "$VIEW_COOKIE" "302"

  # --- Invalid persona cookie should not crash ---
  echo "Testing invalid persona..."
  check "Home (bad persona)"  "$WEB/"  "Cookie: dev-persona=nonexistent"
fi

# --- Results ---
echo ""
echo "Results: $PASS passed, $FAIL failed"
if [ $FAIL -gt 0 ]; then
  echo -e "$FAILURES"
  exit 1
fi

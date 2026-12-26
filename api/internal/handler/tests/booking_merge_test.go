package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

type mergeEnv struct {
	env                  *testutil.TestEnv
	manager, leader      *testutil.TestClient
	teamID, locID, catID string
}

func setupMergeEnv(t *testing.T) mergeEnv {
	t.Helper()
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)
	e := mergeEnv{env: env, manager: env.ClientAs("manager-equipment"), leader: env.ClientAs("leader-yggdrasil")}
	e.locID, e.catID = seedIDs(t, e.manager)
	e.teamID = getTeamID(t, e.leader, "Yggdrasil")
	return e
}

// booking creates a draft for the dates holding one unit of each product.
func (e mergeEnv) booking(t *testing.T, start, end string, products ...string) string {
	t.Helper()
	id := createBookingWithDates(t, e.leader, e.teamID, start, end)
	for _, p := range products {
		postBooking(t, e.leader, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": p, "quantity": 1}, http.StatusCreated)
	}
	return id
}

func (e mergeEnv) submit(t *testing.T, id string) {
	t.Helper()
	postBooking(t, e.leader, "/api/v1/bookings/"+id+"/submit", nil, http.StatusOK)
}

// pickUp starts the pickup and ticks every item.
func (e mergeEnv) pickUp(t *testing.T, id string) {
	t.Helper()
	postBooking(t, e.leader, "/api/v1/bookings/"+id+"/pickup", nil, http.StatusOK)
	for _, item := range getBookingItems(t, e.leader, id) {
		setItemPickup(t, e.leader, id, item["id"].(string), "picked_up")
	}
}

func (e mergeEnv) status(t *testing.T, id string) string {
	t.Helper()
	return bookingDetail(t, e.leader, id)["booking"].(map[string]any)["status"].(string)
}

func merge(t *testing.T, client *testutil.TestClient, target, source string, want int) map[string]any {
	t.Helper()
	code, body := doJSON(t, client, "POST", "/api/v1/bookings/"+target+"/merge", map[string]any{"source_booking_id": source})
	wantStatus(t, code, want, body)
	return decodeMap(t, body)
}

func candidateIDs(t *testing.T, client *testutil.TestClient, bookingID string) []string {
	t.Helper()
	code, body := doJSON(t, client, "GET", "/api/v1/bookings/"+bookingID+"/merge-candidates", nil)
	wantStatus(t, code, http.StatusOK, body)
	ids := []string{}
	for _, c := range decodeList(t, body) {
		ids = append(ids, c["id"].(string))
	}
	return ids
}

// wantUntouched asserts that a refused merge changed neither booking.
func (e mergeEnv) wantUntouched(t *testing.T, id, status string, items int) {
	t.Helper()
	if got := e.status(t, id); got != status {
		t.Errorf("expected status %s, got %s", status, got)
	}
	if got := len(getBookingItems(t, e.leader, id)); got != items {
		t.Errorf("expected %d items, got %d", items, got)
	}
	if events := eventsOfType(t, e.leader, id, "merged"); len(events) != 0 {
		t.Errorf("a refused merge was logged: %+v", events)
	}
}

func TestBookingMerge_MovesItemsAndCancelsSource(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)

	target := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
	source := e.booking(t, nextYear+"-06-03", nextYear+"-06-08", "Kök")
	e.submit(t, target)
	e.submit(t, source)
	postBooking(t, e.leader, "/api/v1/bookings/"+source+"/events", map[string]any{"message": "Glöm inte"}, http.StatusCreated)

	if got := candidateIDs(t, e.leader, target); len(got) != 1 || got[0] != source {
		t.Fatalf("unexpected candidates: %v", got)
	}
	result := merge(t, e.leader, target, source, http.StatusOK)
	if result["items_moved"] != float64(1) {
		t.Errorf("unexpected result: %v", result)
	}

	booking := bookingDetail(t, e.leader, target)["booking"].(map[string]any)
	if booking["status"] != "confirmed" || booking["end_date"] != nextYear+"-06-05" {
		t.Errorf("unexpected target: %v", booking)
	}
	if n := len(getBookingItems(t, e.leader, target)); n != 2 {
		t.Errorf("expected 2 items on the target, got %d", n)
	}
	if e.status(t, source) != "cancelled" || len(getBookingItems(t, e.leader, source)) != 0 {
		t.Error("expected an empty, cancelled source")
	}
	if got := oneEvent(t, e.leader, target, "merged")["metadata"].(map[string]any)["from"]; got != source {
		t.Errorf("target note links %v", got)
	}
	if got := oneEvent(t, e.leader, source, "merged")["metadata"].(map[string]any)["to"]; got != target {
		t.Errorf("source note links %v", got)
	}
	oneEvent(t, e.leader, source, "note")
	if events := eventsOfType(t, e.leader, target, "note"); len(events) != 0 {
		t.Errorf("comments must stay on the source: %+v", events)
	}
	if got := candidateIDs(t, e.leader, target); len(got) != 0 {
		t.Errorf("a cancelled booking is still a candidate: %v", got)
	}
	merge(t, e.leader, target, source, http.StatusBadRequest)
}

func TestBookingMerge_ItemsMustBeFree(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Yxa", "none", e.catID, e.locID)

	target := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
	source := e.booking(t, nextYear+"-07-01", nextYear+"-07-05", "Kök", "Yxa")
	// Another booking holds the source's stove during the target's dates.
	e.booking(t, nextYear+"-06-02", nextYear+"-06-03", "Kök")

	body := merge(t, e.leader, target, source, http.StatusConflict)
	if body["error"] != "merge_items_not_available" || body["params"].(map[string]any)["names"] != "Kök 1" {
		t.Errorf("unexpected error: %v", body)
	}
	e.wantUntouched(t, target, "draft", 1)
	e.wantUntouched(t, source, "draft", 2)

	// The same unit on both bookings cannot be held twice.
	twin := e.booking(t, nextYear+"-08-01", nextYear+"-08-05", "Tält")
	body = merge(t, e.leader, target, twin, http.StatusConflict)
	if body["error"] != "merge_items_on_both" {
		t.Errorf("unexpected error: %v", body)
	}
	e.wantUntouched(t, twin, "draft", 1)
}

func TestBookingMerge_ApprovalIsRechecked(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kniv", "high", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Yxa", "high", e.catID, e.locID)

	// An unapproved item sends a confirmed booking back for approval.
	target := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
	e.submit(t, target)
	source := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Kniv")
	merge(t, e.leader, target, source, http.StatusOK)
	if got := e.status(t, target); got != "submitted" {
		t.Errorf("expected submitted, got %s", got)
	}
	if event := eventsOfType(t, e.leader, target, "submitted"); event[len(event)-1]["typed_message"] != false {
		t.Error("the server's own submit text is not a typed message")
	}

	// An approval covering the target's dates carries over.
	covered := e.booking(t, nextYear+"-07-02", nextYear+"-07-04", "Tält")
	e.submit(t, covered)
	approved := e.booking(t, nextYear+"-07-01", nextYear+"-07-05", "Yxa")
	e.submit(t, approved)
	postBooking(t, e.manager, "/api/v1/bookings/"+approved+"/approve", nil, http.StatusOK)
	merge(t, e.leader, covered, approved, http.StatusOK)
	if got := e.status(t, covered); got != "confirmed" {
		t.Errorf("expected confirmed, got %s", got)
	}

	// A rejected booking is reopened as a draft, as for any other edit.
	postBooking(t, e.manager, "/api/v1/bookings/"+target+"/reject", map[string]any{"message": "Nej"}, http.StatusOK)
	extra := e.booking(t, nextYear+"-09-01", nextYear+"-09-05")
	createApprovalArticle(t, e.manager, "Spade", "none", e.catID, e.locID)
	postBooking(t, e.leader, "/api/v1/bookings/"+extra+"/items", map[string]any{"commercial_name": "Spade", "quantity": 1}, http.StatusCreated)
	merge(t, e.leader, target, extra, http.StatusOK)
	if got := e.status(t, target); got != "draft" {
		t.Errorf("expected draft, got %s", got)
	}
}

func TestBookingMerge_PickedUp(t *testing.T) {
	e := setupMergeEnv(t)
	for _, name := range []string{"Tält", "Kök", "Spade"} {
		createApprovalArticle(t, e.manager, name, "none", e.catID, e.locID)
	}
	createApprovalArticle(t, e.manager, "Kniv", "high", e.catID, e.locID)

	target := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
	e.submit(t, target)
	source := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Kök")
	e.submit(t, source)
	e.pickUp(t, source)

	// Items in hand cannot move into a booking that is not confirmed.
	draft := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Spade")
	if got := candidateIDs(t, e.leader, draft); len(got) != 1 || got[0] != target {
		t.Errorf("unexpected candidates for the draft: %v", got)
	}
	merge(t, e.leader, draft, source, http.StatusBadRequest)

	// A confirmed booking becomes picked up and the items stay picked up.
	merge(t, e.leader, target, source, http.StatusOK)
	if got := e.status(t, target); got != "picked_up" {
		t.Fatalf("expected picked_up, got %s", got)
	}
	picked := 0
	for _, item := range getBookingItems(t, e.leader, target) {
		if item["pickup_status"] == "picked_up" {
			picked++
		}
	}
	if picked != 1 {
		t.Errorf("expected 1 picked-up item, got %d", picked)
	}
	oneEvent(t, e.leader, target, "pickup_started")

	// A picked-up booking takes no unapproved items.
	knife := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Kniv")
	body := merge(t, e.leader, target, knife, http.StatusConflict)
	if body["error"] != "merge_items_need_approval" {
		t.Errorf("unexpected error: %v", body)
	}
	e.wantUntouched(t, knife, "draft", 1)
	if got := e.status(t, target); got != "picked_up" {
		t.Errorf("target changed to %s", got)
	}

	// Once a return has started neither side can be merged.
	for _, item := range getBookingItems(t, e.leader, target) {
		if item["pickup_status"] == "picked_up" {
			setItemReturn(t, e.leader, target, item["id"].(string), "returned_ok", http.StatusOK)
		}
	}
	if got := candidateIDs(t, e.leader, target); len(got) != 0 {
		t.Errorf("unexpected candidates: %v", got)
	}
	if got := candidateIDs(t, e.leader, draft); len(got) != 1 || got[0] != knife {
		t.Errorf("unexpected candidates for the draft: %v", got)
	}
	body = merge(t, e.leader, target, draft, http.StatusBadRequest)
	if body["error"] != "merge_return_started" {
		t.Errorf("unexpected error: %v", body)
	}
}

func TestBookingMerge_ReleasedItems(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)

	target := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
	source := e.booking(t, nextYear+"-07-01", nextYear+"-07-05", "Tält", "Kök")
	e.submit(t, source)
	postBooking(t, e.leader, "/api/v1/bookings/"+source+"/pickup", nil, http.StatusOK)
	for _, item := range getBookingItems(t, e.leader, source) {
		if item["commercial_name"] == "Kök" {
			setItemPickup(t, e.leader, source, item["id"].(string), "picked_up")
		}
	}
	finishPickup(t, e.leader, source, http.StatusOK)
	e.submit(t, target)

	// The item that was never collected is not moved.
	result := merge(t, e.leader, target, source, http.StatusOK)
	if result["items_moved"] != float64(1) || len(getBookingItems(t, e.leader, source)) != 1 {
		t.Errorf("unexpected result: %v", result)
	}
}

func TestBookingMerge_OwnerAccessAndGroup(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)
	target := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
	source := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Kök")

	// Sharing with edit permission does not allow merging.
	editor := e.env.ClientAs("leader-flaskpost")
	ensureUser(t, editor)
	addShare(t, e.leader, target, map[string]any{"user_id": "3000006", "permission": "edit"})
	addShare(t, e.leader, source, map[string]any{"user_id": "3000006", "permission": "edit"})
	merge(t, editor, target, source, http.StatusForbidden)
	code, body := doJSON(t, editor, "GET", "/api/v1/bookings/"+target+"/merge-candidates", nil)
	wantStatus(t, code, http.StatusForbidden, body)

	// Manage rights on only one of the two are not enough.
	own := createBookingWithDates(t, editor, getTeamID(t, editor, "Flaskpostorné"), nextYear+"-06-01", nextYear+"-06-05")
	merge(t, editor, own, source, http.StatusForbidden)

	// Nothing shared: another creator and another team. Two missing external
	// borrowers are not a match.
	other := createBookingWithDates(t, e.manager, getTeamID(t, editor, "Flaskpostorné"), nextYear+"-06-01", nextYear+"-06-05")
	if got := merge(t, e.manager, target, other, http.StatusBadRequest)["error"]; got != "merge_different_owner" {
		t.Errorf("unexpected error: %v", got)
	}
	if got := candidateIDs(t, e.manager, target); len(got) != 1 || got[0] != source {
		t.Errorf("unexpected candidates: %v", got)
	}

	merge(t, e.leader, target, target, http.StatusBadRequest)
	merge(t, e.leader, target, "00000000-0000-0000-0000-000000000000", http.StatusNotFound)

	// A booking in another group does not exist for this one.
	otherGroup := e.env.ClientAs("other-kar-leader")
	otherTeam := getTeamID(t, otherGroup, "Avdelning 1")
	foreign := createBookingWithDates(t, otherGroup, otherTeam, nextYear+"-06-01", nextYear+"-06-05")
	merge(t, e.leader, target, foreign, http.StatusNotFound)
	merge(t, e.manager, foreign, target, http.StatusNotFound)
}

func TestBookingMerge_AnySharedOwnerMatches(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Yxa", "none", e.catID, e.locID)
	other := e.env.ClientAs("leader-flaskpost")
	ensureUser(t, other)
	otherTeam := getTeamID(t, other, "Flaskpostorné")

	book := func(client *testutil.TestClient, teamID, product, external string) string {
		t.Helper()
		id := createBookingWithDates(t, client, teamID, nextYear+"-06-01", nextYear+"-06-05")
		if external != "" {
			code, body := doJSON(t, client, "PUT", "/api/v1/bookings/"+id, map[string]any{"used_by_external": external})
			wantStatus(t, code, http.StatusOK, body)
		}
		postBooking(t, client, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": product, "quantity": 1}, http.StatusCreated)
		return id
	}

	target := book(e.leader, e.teamID, "Tält", "Grannkåren")
	sameTeam := book(e.manager, e.teamID, "Kök", "")
	sameBorrower := book(other, otherTeam, "Yxa", "Grannkåren")

	// The leader cannot manage the other team's booking, so it is not offered.
	if got := candidateIDs(t, e.leader, target); len(got) != 1 || got[0] != sameTeam {
		t.Errorf("unexpected candidates for the leader: %v", got)
	}
	merge(t, e.leader, target, sameBorrower, http.StatusForbidden)
	if got := candidateIDs(t, e.manager, target); len(got) != 2 {
		t.Errorf("unexpected candidates for the manager: %v", got)
	}
	merge(t, e.manager, target, sameTeam, http.StatusOK)
	merge(t, e.manager, target, sameBorrower, http.StatusOK)

	// The kept booking's owner applies.
	booking := bookingDetail(t, e.leader, target)["booking"].(map[string]any)
	if booking["used_by_team_id"] != e.teamID || booking["created_by"] == bookingDetail(t, e.manager, sameTeam)["booking"].(map[string]any)["created_by"] {
		t.Errorf("unexpected owner: %v", booking)
	}
}

func TestBookingMerge_ApprovalCarriesOverForAboutTheSameDates(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kniv", "high", e.catID, e.locID)

	for _, tc := range []struct {
		name, start, end string
		want             string
	}{
		{"inside", "02", "04", "confirmed"},
		{"two days later", "03", "09", "confirmed"},
		{"one day on each side", "02", "08", "confirmed"},
		{"three days outside", "02", "09", "submitted"},
		{"separate", "08", "09", "submitted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			month := map[string]string{"inside": "01", "two days later": "02", "one day on each side": "03", "three days outside": "04", "separate": "05"}[tc.name]
			date := func(day string) string { return nextYear + "-" + month + "-" + day }
			sourceStart, sourceEnd := date("03"), date("07")

			source := e.booking(t, sourceStart, sourceEnd, "Kniv")
			e.submit(t, source)
			postBooking(t, e.manager, "/api/v1/bookings/"+source+"/approve", nil, http.StatusOK)
			target := e.booking(t, date(tc.start), date(tc.end), "Tält")
			e.submit(t, target)

			merge(t, e.leader, target, source, http.StatusOK)
			if got := e.status(t, target); got != tc.want {
				t.Errorf("expected %s, got %s", tc.want, got)
			}
		})
	}
}

// Another team's auto-confirmation must not count as approval.
func TestBookingMerge_OtherTeamsAutoConfirmationDoesNotCarryOver(t *testing.T) {
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kniv", "low", e.catID, e.locID)
	trusted := getTeamID(t, e.manager, "Flaskpostorné")
	if _, err := e.env.Pool.Exec(context.Background(), "UPDATE teams SET access_level = 'trusted' WHERE id = $1", trusted); err != nil {
		t.Fatal(err)
	}
	if _, err := e.env.Pool.Exec(context.Background(), "UPDATE teams SET access_level = 'book' WHERE id = $1", e.teamID); err != nil {
		t.Fatal(err)
	}

	target := createBookingWithDates(t, e.manager, e.teamID, nextYear+"-06-01", nextYear+"-06-05")
	postBooking(t, e.manager, "/api/v1/bookings/"+target+"/items", map[string]any{"commercial_name": "Tält", "quantity": 1}, http.StatusCreated)
	postBooking(t, e.manager, "/api/v1/bookings/"+target+"/submit", nil, http.StatusOK)
	source := createBookingWithDates(t, e.manager, trusted, nextYear+"-06-01", nextYear+"-06-05")
	postBooking(t, e.manager, "/api/v1/bookings/"+source+"/items", map[string]any{"commercial_name": "Kniv", "quantity": 1}, http.StatusCreated)
	postBooking(t, e.manager, "/api/v1/bookings/"+source+"/submit", nil, http.StatusOK)

	merge(t, e.manager, target, source, http.StatusOK)
	if got := bookingDetail(t, e.manager, target)["booking"].(map[string]any)["status"]; got != "submitted" {
		t.Errorf("expected submitted, got %v", got)
	}
}

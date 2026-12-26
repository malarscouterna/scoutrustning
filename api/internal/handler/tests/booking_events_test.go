package tests

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

// eventsOfType returns the booking's thread entries of one type, oldest first.
func eventsOfType(t *testing.T, client *testutil.TestClient, bookingID, eventType string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, e := range bookingEvents(t, client, bookingID) {
		if e["event_type"] == eventType {
			out = append(out, e)
		}
	}
	return out
}

// oneEvent asserts that exactly one entry of the type exists and returns it.
func oneEvent(t *testing.T, client *testutil.TestClient, bookingID, eventType string) map[string]any {
	t.Helper()
	events := eventsOfType(t, client, bookingID, eventType)
	if len(events) != 1 {
		t.Fatalf("expected 1 %s event, got %d: %+v", eventType, len(events), events)
	}
	return events[0]
}

func assertMessageContains(t *testing.T, event map[string]any, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(event["message"].(string), part) {
			t.Errorf("expected %q in message %q", part, event["message"])
		}
	}
}

func setItemReturn(t *testing.T, client *testutil.TestClient, bookingID, itemID, status string, wantCode int) {
	t.Helper()
	payload := map[string]any{"return_status": status}
	if status == "delayed" {
		payload["expected_return_date"] = nextYear + "-01-02"
	}
	code, body := doJSON(t, client, "PUT", "/api/v1/bookings/"+bookingID+"/items/"+itemID+"/return", payload)
	wantStatus(t, code, wantCode, body)
}

func postBooking(t *testing.T, client *testutil.TestClient, path string, payload any, want int) {
	t.Helper()
	code, body := doJSON(t, client, "POST", path, payload)
	wantStatus(t, code, want, body)
}

func TestBookingEvents_CreateEditAndCancel(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)
	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")
	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "Tält", "none", catID, locID)
	teamID := getTeamID(t, leader, "Yggdrasil")

	id := createBookingWithDates(t, leader, teamID, nextYear+"-06-01", nextYear+"-06-05")
	started := oneEvent(t, leader, id, "items_changed")
	assertMessageContains(t, started, "Påbörjade bokning")

	// Adding items later than the merge window does not repeat "started".
	if _, err := env.Pool.Exec(context.Background(),
		"UPDATE booking_events SET created_at = created_at - interval '1 hour' WHERE booking_id = $1", id); err != nil {
		t.Fatal(err)
	}
	postBooking(t, leader, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Tält", "quantity": 1}, http.StatusCreated)
	oneEvent(t, leader, id, "items_changed")

	update := func(payload map[string]any) {
		t.Helper()
		code, body := doJSON(t, leader, "PUT", "/api/v1/bookings/"+id, payload)
		wantStatus(t, code, http.StatusOK, body)
	}

	before := len(bookingEvents(t, leader, id))
	update(map[string]any{"start_date": nextYear + "-06-01", "end_date": nextYear + "-06-05", "used_by_team_id": teamID})
	if got := len(bookingEvents(t, leader, id)); got != before {
		t.Errorf("an edit without changes logged %d events", got-before)
	}

	update(map[string]any{"start_date": nextYear + "-06-02", "end_date": nextYear + "-06-06"})
	assertMessageContains(t, oneEvent(t, leader, id, "dates_changed"), nextYear+"-06-01 - "+nextYear+"-06-05", nextYear+"-06-02 - "+nextYear+"-06-06")
	if events := eventsOfType(t, leader, id, "details_changed"); len(events) != 0 {
		t.Errorf("a date change logged a details change: %+v", events)
	}

	update(map[string]any{"title": "Ny titel", "used_by_external": "Grannkåren", "used_by_external_contact": "070-1234567"})
	details := oneEvent(t, leader, id, "details_changed")
	assertMessageContains(t, details, "Ny titel", "Grannkåren")
	if strings.Contains(details["message"].(string), "070-1234567") {
		t.Error("contact details must not be repeated in the thread")
	}

	code, body := doJSON(t, manager, "PUT", "/api/v1/bookings/"+id, map[string]any{"used_by_team_id": ""})
	wantStatus(t, code, http.StatusOK, body)
	events := eventsOfType(t, leader, id, "details_changed")
	assertMessageContains(t, events[len(events)-1], "Yggdrasil → -")
	code, body = doJSON(t, manager, "PUT", "/api/v1/bookings/"+id, map[string]any{"used_by_team_id": teamID})
	wantStatus(t, code, http.StatusOK, body)

	// Cancelling a submitted booking is logged.
	postBooking(t, leader, "/api/v1/bookings/"+id+"/submit", map[string]any{"force_approval": true}, http.StatusOK)
	postBooking(t, leader, "/api/v1/bookings/"+id+"/cancel", nil, http.StatusOK)
	oneEvent(t, leader, id, "cancelled")
}

func TestBookingEvents_RejectedEditIsNotReopened(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)
	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")

	id := createBookingWithDates(t, leader, teamID, nextYear+"-06-01", nextYear+"-06-05")
	postBooking(t, leader, "/api/v1/bookings/"+id+"/submit", map[string]any{"force_approval": true}, http.StatusOK)
	postBooking(t, manager, "/api/v1/bookings/"+id+"/reject", map[string]any{"message": "Nej"}, http.StatusOK)

	code, body := doJSON(t, leader, "PUT", "/api/v1/bookings/"+id, map[string]any{"end_date": nextYear + "-06-04"})
	wantStatus(t, code, http.StatusOK, body)
	oneEvent(t, leader, id, "dates_changed")
	if events := eventsOfType(t, leader, id, "reopened"); len(events) != 0 {
		t.Errorf("reopening a rejected booking must stay unlogged: %+v", events)
	}
}

func TestBookingEvents_PickupAndSwap(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)
	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")
	locID, catID := seedIDs(t, manager)
	articleIDs := map[string]string{}
	for _, name := range []string{"Kök 1", "Kök 2", "Kök 3"} {
		code, body := doJSON(t, manager, "POST", "/api/v1/articles", map[string]any{
			"commercial_name": "Kök", "common_name": name, "category_id": catID,
			"location_id": locID, "individually_tracked": true,
		})
		wantStatus(t, code, http.StatusCreated, body)
		articleIDs[name] = decodeMap(t, body)["id"].(string)
	}
	teamID := getTeamID(t, leader, "Yggdrasil")
	today := time.Now().Format("2006-01-02")
	id := createBookingWithDates(t, leader, teamID, today, today)
	postBooking(t, leader, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Kök", "quantity": 2}, http.StatusCreated)
	postBooking(t, leader, "/api/v1/bookings/"+id+"/submit", nil, http.StatusOK)
	items := getBookingItems(t, leader, id)
	setItemPickup(t, leader, id, items[0]["id"].(string), "picked_up")
	oneEvent(t, leader, id, "pickup_started")

	before := len(bookingEvents(t, leader, id))
	setItemPickup(t, leader, id, items[0]["id"].(string), "picked_up")
	if got := len(bookingEvents(t, leader, id)); got != before {
		t.Errorf("ticking an item logged %d events", got-before)
	}

	code, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+id+"/items/"+items[1]["id"].(string)+"/swap",
		map[string]any{"new_article_id": articleIDs["Kök 3"]})
	wantStatus(t, code, http.StatusOK, body)
	swap := oneEvent(t, leader, id, "swap")
	assertMessageContains(t, swap, "Kök 2", "Kök 3")
	if swap["metadata"].(map[string]any)["system"] == true {
		t.Error("a manual swap is not a system action")
	}

	// Nothing left to release: finishing is still logged, but only once.
	finishPickup(t, leader, id, http.StatusOK)
	finishPickup(t, leader, id, http.StatusOK)
	finished := oneEvent(t, leader, id, "pickup_finished")
	if finished["metadata"].(map[string]any)["not_picked_up"] != float64(0) {
		t.Errorf("unexpected metadata: %v", finished["metadata"])
	}
}

func TestBookingEvents_ReturnAndReopen(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)
	leader := env.ClientAs("leader-yggdrasil")
	id, items, _ := setupReturnEnv(t, env, 4, 4)

	setItemReturn(t, leader, id, items[0], "delayed", http.StatusOK)
	assertMessageContains(t, oneEvent(t, leader, id, "return_marked"), "Försenat: ReturnTest 1 (beräknas "+nextYear+"-01-02)")

	setItemReturn(t, leader, id, items[1], "missing", http.StatusOK)
	setItemReturn(t, leader, id, items[2], "reported_usable", http.StatusOK)
	// A new mark on an item replaces its earlier one.
	setItemReturn(t, leader, id, items[0], "reported_unusable", http.StatusOK)
	merged := oneEvent(t, leader, id, "return_marked")
	assertMessageContains(t, merged, "Saknas: ReturnTest 2", "Trasigt men användbart: ReturnTest 3", "Obrukbart: ReturnTest 1")
	if strings.Contains(merged["message"].(string), "Försenat") {
		t.Errorf("replaced mark still listed: %v", merged["message"])
	}

	// Outside the window a new entry is started.
	if _, err := env.Pool.Exec(context.Background(),
		"UPDATE booking_events SET created_at = created_at - interval '11 minutes' WHERE booking_id = $1", id); err != nil {
		t.Fatal(err)
	}
	setItemReturn(t, leader, id, items[3], "missing", http.StatusOK)
	if events := eventsOfType(t, leader, id, "return_marked"); len(events) != 2 {
		t.Fatalf("expected 2 return_marked events, got %+v", events)
	}

	before := len(bookingEvents(t, leader, id))
	for _, item := range items {
		setItemReturn(t, leader, id, item, "returned_ok", http.StatusOK)
	}
	if got := len(bookingEvents(t, leader, id)); got != before {
		t.Errorf("returning items OK logged %d events", got-before)
	}
	postBooking(t, leader, "/api/v1/bookings/"+id+"/return", nil, http.StatusOK)
	oneEvent(t, leader, id, "return_finished")

	// A refused change neither reopens the booking nor logs anything.
	setItemReturn(t, leader, id, items[0], "nonsense", http.StatusBadRequest)
	if got := bookingDetail(t, leader, id)["booking"].(map[string]any)["status"]; got != "returned" {
		t.Errorf("expected the booking to stay returned, got %v", got)
	}

	setItemReturn(t, leader, id, items[0], "", http.StatusOK)
	reopened := oneEvent(t, leader, id, "reopened")
	if reopened["metadata"].(map[string]any)["from"] != "returned" {
		t.Errorf("unexpected metadata: %v", reopened["metadata"])
	}
}

func TestBookingEvents_Copy(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)
	leader := env.ClientAs("leader-yggdrasil")
	teamID := getTeamID(t, leader, "Yggdrasil")
	source := createBookingWithDates(t, leader, teamID, nextYear+"-06-01", nextYear+"-06-05")

	code, body := doJSON(t, leader, "POST", "/api/v1/bookings/"+source+"/copy",
		map[string]any{"start_date": nextYear + "-07-01", "end_date": nextYear + "-07-02"})
	wantStatus(t, code, http.StatusCreated, body)
	copyID := decodeMap(t, body)["booking"].(map[string]any)["id"].(string)

	to := oneEvent(t, leader, source, "copied")
	if to["metadata"].(map[string]any)["to"] != copyID {
		t.Errorf("unexpected metadata: %v", to["metadata"])
	}
	from := oneEvent(t, leader, copyID, "copied")
	assertMessageContains(t, from, nextYear+"-06-01 - "+nextYear+"-06-05")
	if from["metadata"].(map[string]any)["from"] != source {
		t.Errorf("unexpected metadata: %v", from["metadata"])
	}
}

// The UI never hides an entry that carries text a person typed, so the API has
// to tell those apart from the texts it writes itself.
func TestBookingEvents_TypedMessages(t *testing.T) {
	env := testutil.SetupTestEnv(t)
	mountReturnRoutes(env)
	manager := env.ClientAs("manager-equipment")
	leader := env.ClientAs("leader-yggdrasil")
	locID, catID := seedIDs(t, manager)
	createApprovalArticle(t, manager, "Kniv", "high", catID, locID)
	teamID := getTeamID(t, leader, "Yggdrasil")

	id := createBookingWithDates(t, leader, teamID, nextYear+"-07-01", nextYear+"-07-05")
	bookingPath := "/api/v1/bookings/" + id
	postBooking(t, leader, bookingPath+"/items", map[string]any{"commercial_name": "Kniv", "quantity": 1}, http.StatusCreated)
	postBooking(t, leader, bookingPath+"/submit", map[string]any{}, http.StatusOK)
	postBooking(t, manager, bookingPath+"/reject", map[string]any{}, http.StatusOK)
	postBooking(t, leader, bookingPath+"/submit", map[string]any{"message": "Till hajken"}, http.StatusOK)
	postBooking(t, manager, bookingPath+"/approve", map[string]any{"message": "Hämta på torsdag"}, http.StatusOK)
	postBooking(t, leader, bookingPath+"/events", map[string]any{"message": "Tack"}, http.StatusCreated)

	var typed []string
	for _, e := range bookingEvents(t, leader, id) {
		if e["typed_message"].(bool) {
			typed = append(typed, e["event_type"].(string))
		}
	}
	if got, want := strings.Join(typed, ","), "submitted,approved,note"; got != want {
		t.Errorf("typed messages: got %q, want %q", got, want)
	}
}

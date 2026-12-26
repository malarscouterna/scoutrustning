package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/malarscouterna/scoutrustning/api/internal/handler"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

// oldBooking makes a booking holding one tent, created long ago, in status.
func oldBooking(t *testing.T, status string) (mergeEnv, string) {
	t.Helper()
	e := setupMergeEnv(t)
	createApprovalArticle(t, e.manager, "Tält", "none", e.catID, e.locID)
	createApprovalArticle(t, e.manager, "Kök", "none", e.catID, e.locID)
	e.exec(t, `UPDATE group_settings SET draft_archive_days = 3, rejected_archive_days = 7 WHERE group_id = '766'`)
	id := e.booking(t, nextYear+"-06-01", nextYear+"-06-05", "Tält")
	e.exec(t, `UPDATE bookings SET status = $1, created_at = now() - interval '30 days' WHERE id = $2`, status, id)
	e.exec(t, `UPDATE booking_events SET created_at = now() - interval '30 days' WHERE booking_id = $1`, id)
	return e, id
}

func (e mergeEnv) archiveExpired(t *testing.T) {
	t.Helper()
	if _, err := handler.ArchiveExpiredBookings(context.Background(), e.env.Pool, e.env.Queries); err != nil {
		t.Fatal(err)
	}
}

func TestDraftDeadline_RestartsOnReopen(t *testing.T) {
	reopen := func(t *testing.T, e mergeEnv, id string) {
		postBooking(t, e.leader, "/api/v1/bookings/"+id+"/reopen", nil, http.StatusOK)
	}
	edit := func(t *testing.T, e mergeEnv, id string) {
		code, body := doJSON(t, e.leader, "PUT", "/api/v1/bookings/"+id, map[string]any{"title": "Nytt namn"})
		wantStatus(t, code, http.StatusOK, body)
	}
	add := func(t *testing.T, e mergeEnv, id string) {
		postBooking(t, e.leader, "/api/v1/bookings/"+id+"/items", map[string]any{"commercial_name": "Kök", "quantity": 1}, http.StatusCreated)
	}
	remove := func(t *testing.T, e mergeEnv, id string) {
		item := getBookingItems(t, e.leader, id)[0]["id"].(string)
		code, body := doJSON(t, e.leader, "DELETE", "/api/v1/bookings/"+id+"/items/"+item, nil)
		wantStatus(t, code, http.StatusNoContent, body)
	}

	cases := []struct {
		name, from string
		action     func(t *testing.T, e mergeEnv, id string)
	}{
		{"reopen submitted", "submitted", reopen},
		{"reopen approved", "approved", reopen},
		{"reopen confirmed", "confirmed", reopen},
		{"reopen rejected", "rejected", reopen},
		{"edit confirmed", "confirmed", edit},
		{"add item to rejected", "rejected", add},
		{"remove item from submitted", "submitted", remove},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, id := oldBooking(t, c.from)
			c.action(t, e, id)

			e.archiveExpired(t)
			if got := e.status(t, id); got != "draft" {
				t.Fatalf("expected the reopened booking to stay a draft, got %s", got)
			}
			deadline, err := time.Parse(time.RFC3339, bookingDetail(t, e.leader, id)["archive_deadline"].(string))
			if err != nil || time.Until(deadline) < 71*time.Hour {
				t.Errorf("expected a deadline three days ahead, got %v (%v)", deadline, err)
			}
			// Reopening a rejected booking is not shown in the thread.
			want := 1
			if c.from == "rejected" {
				want = 0
			}
			if got := eventsOfType(t, e.leader, id, "reopened"); len(got) != want {
				t.Errorf("expected %d reopened events, got %+v", want, got)
			}

			// The fresh deadline runs out like any other.
			e.exec(t, `UPDATE booking_events SET created_at = created_at - interval '4 days' WHERE booking_id = $1`, id)
			e.archiveExpired(t)
			if got := e.status(t, id); got != "cancelled" {
				t.Errorf("expected cancelled, got %s", got)
			}
		})
	}
}

func TestDraftDeadline_WarnsAgainForANewDeadline(t *testing.T) {
	for _, from := range []string{"confirmed", "rejected"} {
		t.Run(from, func(t *testing.T) {
			e, id := oldBooking(t, "draft")
			warn := func() int {
				n := &notifications.CapturingNotifier{}
				notifications.SendArchiveWarnings(context.Background(), e.env.Queries, n, notifications.NoopNotifier{}, "http://test.example")
				return len(n.Messages())
			}
			// 23.5 hours before the three day deadline.
			e.exec(t, `UPDATE bookings SET created_at = now() - interval '48 hours 30 minutes' WHERE id = $1`, id)
			if warn() == 0 {
				t.Fatal("expected a warning")
			}
			if got := warn(); got != 0 {
				t.Fatalf("expected no repeated warning, got %d", got)
			}

			e.exec(t, `UPDATE notification_log SET created_at = now() - interval '10 days' WHERE entity_id = $1`, id)
			e.exec(t, `UPDATE bookings SET status = $1 WHERE id = $2`, from, id)
			postBooking(t, e.leader, "/api/v1/bookings/"+id+"/reopen", nil, http.StatusOK)
			if got := warn(); got != 0 {
				t.Fatalf("expected no warning right after reopening, got %d", got)
			}
			e.exec(t, `UPDATE booking_events SET created_at = now() - interval '48 hours 30 minutes' WHERE booking_id = $1 AND event_type = 'reopened'`, id)
			if warn() == 0 {
				t.Fatal("expected a warning for the new deadline")
			}
			if got := warn(); got != 0 {
				t.Fatalf("expected no repeated warning, got %d", got)
			}
		})
	}
}

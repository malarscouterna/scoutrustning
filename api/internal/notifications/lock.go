package notifications

import (
	"sync"

	"github.com/jackc/pgx/v5/pgtype"
)

// Booking actions are notified from their own goroutines. Taking them one at a
// time per booking keeps thread messages in order, and lets an approval that
// follows seconds after a submit see what the submit sent. In-process only,
// which matches the single API instance.
var bookingLocks = struct {
	sync.Mutex
	m map[[16]byte]*bookingLock
}{m: map[[16]byte]*bookingLock{}}

type bookingLock struct {
	sync.Mutex
	users int
}

// lockBooking blocks until no other notification for the booking is being sent.
func lockBooking(id pgtype.UUID) (unlock func()) {
	bookingLocks.Lock()
	l := bookingLocks.m[id.Bytes]
	if l == nil {
		l = &bookingLock{}
		bookingLocks.m[id.Bytes] = l
	}
	l.users++
	bookingLocks.Unlock()

	l.Lock()
	return func() {
		l.Unlock()
		bookingLocks.Lock()
		defer bookingLocks.Unlock()
		if l.users--; l.users == 0 {
			delete(bookingLocks.m, id.Bytes)
		}
	}
}

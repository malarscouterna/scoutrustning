package handler

import (
	"net/http"
	"strconv"
	"time"
)

// maxBookingYears is how far from today, in either direction, a booking date
// may be set. It catches mistyped years; managers are bound by it too.
const maxBookingYears = 3

// bookingToday is today's date in Sweden, at UTC midnight like a parsed date.
func bookingToday(now time.Time) time.Time {
	year, month, day := now.In(stockholm).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// checkNewBookingDates validates the dates a request is setting and writes the
// error response when one is refused. A nil date is one that is not being
// changed, so bookings keep working once their dates have passed. Only
// managers may set a start date in the past.
func checkNewBookingDates(w http.ResponseWriter, start, end *time.Time, isManager bool) bool {
	today := bookingToday(time.Now())
	earliest, latest := today.AddDate(-maxBookingYears, 0, 0), today.AddDate(maxBookingYears, 0, 0)
	for _, date := range []*time.Time{start, end} {
		if date != nil && (date.Before(earliest) || date.After(latest)) {
			WriteErrorWithParams(w, http.StatusBadRequest, "date_too_distant",
				map[string]string{"years": strconv.Itoa(maxBookingYears)})
			return false
		}
	}
	if start != nil && !isManager && start.Before(today) {
		WriteError(w, http.StatusBadRequest, "start_date_in_past")
		return false
	}
	return true
}

package tests

import (
	"strconv"
	"time"
)

// The API refuses booking dates that are past or far ahead, so fixtures are
// placed in years that stay within the allowed window.
var (
	nextYear  = strconv.Itoa(time.Now().Year() + 1)
	yearAfter = strconv.Itoa(time.Now().Year() + 2)
)

// stockholmNow is the current time where the API reads "today", for bookings
// that start today.
func stockholmNow() time.Time {
	loc, err := time.LoadLocation("Europe/Stockholm")
	if err != nil {
		panic(err)
	}
	return time.Now().In(loc)
}

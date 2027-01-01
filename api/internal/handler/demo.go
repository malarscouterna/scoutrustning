package handler

import "net/http"

// refuseInDemo blocks a route in demo mode, where all visitors share the same
// group: nobody should store real credentials or contact details there, or
// change what every other visitor sees in a way that needs a reseed.
func refuseInDemo(demoMode bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if !demoMode {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, http.StatusForbidden, "not_allowed_in_demo")
		})
	}
}

package metrics_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/malarscouterna/scoutrustning/api/internal/metrics"
)

func TestMetrics(t *testing.T) {
	// The pool connects lazily, so reading its stats needs no database.
	pool, err := pgxpool.New(context.Background(), "postgres://test@localhost:1/test")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	m := metrics.New(pool)
	r := chi.NewRouter()
	r.Use(m.Middleware)
	r.Use(middleware.Recoverer)
	r.Handle("/metrics", m.Handler())
	r.Route("/api/v1", func(r chi.Router) {
		sub := chi.NewRouter()
		sub.Get("/{id}", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
		sub.Get("/{id}/panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
		r.Mount("/bookings", sub)
	})

	do := func(method, path string) string {
		req := httptest.NewRequest(method, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Body.String()
	}
	do("GET", "/api/v1/bookings/secret-id")
	do("GET", "/api/v1/bookings/secret-id/panic")
	do("GET", "/secret-page")
	do("MADEUP", "/secret-page")

	body := do("GET", "/metrics")
	for _, want := range []string{
		`http_requests_total{method="GET",route="/api/v1/bookings/{id}",status="200"} 1`,
		`http_requests_total{method="GET",route="/api/v1/bookings/{id}/panic",status="500"} 1`,
		`http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		`http_requests_total{method="other",route="unmatched",status="405"} 1`,
		`http_request_duration_seconds_count{method="GET",route="/api/v1/bookings/{id}"} 1`,
		"db_pool_max_connections",
		"go_goroutines",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics do not contain %s", want)
		}
	}
	for _, leak := range []string{"secret", "MADEUP"} {
		if strings.Contains(body, leak) {
			t.Errorf("metrics leak %q from the request", leak)
		}
	}
}

package domains

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestNormalize(t *testing.T) {
	valid := map[string]string{
		"https://utrustning.example.se":     "https://utrustning.example.se",
		" https://Utrustning.Example.SE/ ":  "https://utrustning.example.se",
		"https://xn--m-larscouterna-8ib.se": "https://xn--m-larscouterna-8ib.se",
	}
	for raw, want := range valid {
		got, err := Normalize(raw)
		if err != nil {
			t.Errorf("Normalize(%q) returned error: %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("Normalize(%q) = %q, want %q", raw, got, want)
		}
	}

	invalid := []string{
		"http://utrustning.example.se",
		"https://utrustning.example.se/path",
		"https://utrustning.example.se?x=1",
		"https://utrustning.example.se#frag",
		"https://user:pass@utrustning.example.se",
		"https://utrustning.example.se:8443",
		"https://localhost",
		"https://127.0.0.1",
		"https://example",
		"https://utrustning.local",
		"ftp://utrustning.example.se",
	}
	for _, raw := range invalid {
		if got, err := Normalize(raw); err == nil {
			t.Errorf("Normalize(%q) = %q, want error", raw, got)
		}
	}

	if got, err := Normalize(""); err != nil || got != "" {
		t.Errorf("Normalize(\"\") = %q, %v; want empty and nil", got, err)
	}
}

func TestStatusAndEffective(t *testing.T) {
	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}

	tests := []struct {
		name       string
		cfg        Config
		wantStatus string
		wantEff    string
	}{
		{
			name:       "unset",
			cfg:        Config{},
			wantStatus: "unset",
			wantEff:    "https://canonical.example",
		},
		{
			name:       "pending",
			cfg:        Config{BaseURL: "https://custom.example"},
			wantStatus: "pending",
			wantEff:    "https://canonical.example",
		},
		{
			name:       "active",
			cfg:        Config{BaseURL: "https://custom.example", VerifiedAt: now},
			wantStatus: "active",
			wantEff:    "https://custom.example",
		},
		{
			name:       "failing",
			cfg:        Config{BaseURL: "https://custom.example", VerifiedAt: now, Failures: MaxFailures},
			wantStatus: "failing",
			wantEff:    "https://canonical.example",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.Status(); got != tt.wantStatus {
				t.Errorf("Status() = %q, want %q", got, tt.wantStatus)
			}
			if got := tt.cfg.Effective("https://canonical.example"); got != tt.wantEff {
				t.Errorf("Effective() = %q, want %q", got, tt.wantEff)
			}
		})
	}
}

func TestIsPublicIP(t *testing.T) {
	nonPublic := []string{
		"127.0.0.1",
		"::1",
		"10.0.0.1",
		"172.16.0.1",
		"192.168.1.1",
		"100.64.0.1",
		"169.254.1.1",
		"224.0.0.1",
		"0.0.0.0",
	}
	for _, raw := range nonPublic {
		if isPublicIP(netip.MustParseAddr(raw)) {
			t.Errorf("isPublicIP(%s) = true, want false", raw)
		}
	}
	if !isPublicIP(netip.MustParseAddr("8.8.8.8")) {
		t.Errorf("isPublicIP(8.8.8.8) = false, want true")
	}
}

func TestSameHostRedirectGuard(t *testing.T) {
	guard := sameHostRedirectGuard("custom.example")
	sameHost := &http.Request{URL: &url.URL{Scheme: "https", Host: "custom.example"}}
	otherHost := &http.Request{URL: &url.URL{Scheme: "https", Host: "other.example"}}

	if err := guard(sameHost, []*http.Request{{}}); err != nil {
		t.Errorf("first same-host redirect rejected: %v", err)
	}
	if err := guard(sameHost, []*http.Request{{}, {}}); err != nil {
		t.Errorf("second same-host redirect rejected: %v", err)
	}
	if err := guard(sameHost, []*http.Request{{}, {}, {}}); err == nil {
		t.Error("third redirect accepted, want error")
	}
	if err := guard(otherHost, []*http.Request{{}}); err == nil {
		t.Error("cross-host redirect accepted, want error")
	}
	httpURL := &http.Request{URL: &url.URL{Scheme: "http", Host: "custom.example"}}
	if err := guard(httpURL, []*http.Request{{}}); err == nil {
		t.Error("HTTP redirect accepted, want error")
	}
	otherPort := &http.Request{URL: &url.URL{Scheme: "https", Host: "custom.example:8443"}}
	if err := guard(otherPort, []*http.Request{{}}); err == nil {
		t.Error("non-443 redirect accepted, want error")
	}
}

func TestSafeDialContextRejectsLoopback(t *testing.T) {
	dial := safeDialContext("localhost")
	if _, err := dial(context.Background(), "tcp", "localhost:443"); err == nil {
		t.Fatal("loopback dial accepted, want error")
	}
}

func TestSendAlertCooldown(t *testing.T) {
	var sent []Alert
	last := make(map[string]time.Time)
	attempts := make(map[string]time.Time)
	send := func(ctx context.Context, a Alert) error {
		sent = append(sent, a)
		return nil
	}

	alert := Alert{Key: "https://a.example", BaseURL: "https://a.example"}
	sendAlert(context.Background(), send, last, attempts, alert)
	sendAlert(context.Background(), send, last, attempts, alert)
	if len(sent) != 1 {
		t.Fatalf("expected same URL to alert once within cooldown, got %d", len(sent))
	}

	sendAlert(context.Background(), send, last, attempts, Alert{Key: "https://b.example", BaseURL: "https://b.example"})
	if len(sent) != 2 {
		t.Fatalf("expected a different URL to alert immediately, got %d", len(sent))
	}

	last[alert.Key] = time.Now().UTC().Add(-AlertCooldown - time.Minute)
	attempts[alert.Key] = time.Now().UTC().Add(-AlertRetryCooldown - time.Minute)
	sendAlert(context.Background(), send, last, attempts, alert)
	if len(sent) != 3 {
		t.Fatalf("expected alert after cooldown, got %d", len(sent))
	}

	failed := make(map[string]time.Time)
	failedAttempts := make(map[string]time.Time)
	sendErr := func(ctx context.Context, a Alert) error { return errors.New("smtp down") }
	sendAlert(context.Background(), sendErr, failed, failedAttempts, Alert{Key: "https://c.example", BaseURL: "https://c.example"})
	if _, ok := failed["https://c.example"]; ok {
		t.Fatal("failed send must not start the success cooldown")
	}
	if _, ok := failedAttempts["https://c.example"]; !ok {
		t.Fatal("failed send should start the retry cooldown")
	}
}

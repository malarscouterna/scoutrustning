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
		"https://user:pass@utrustning.example.se",
		"https://utrustning.example.se:8443",
		"https://127.0.0.1",
		"https://utrustning.local",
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
	const canon, custom = "https://canonical.example", "https://custom.example"
	tests := []struct {
		name, wantStatus, wantEff string
		cfg                       Config
	}{
		{"unset", "unset", canon, Config{}},
		{"pending", "pending", canon, Config{BaseURL: custom}},
		{"active", "active", custom, Config{BaseURL: custom, VerifiedAt: now}},
		{"failing", "failing", canon, Config{BaseURL: custom, VerifiedAt: now, Failures: MaxFailures}},
	}
	for _, tt := range tests {
		if got := tt.cfg.Status(); got != tt.wantStatus {
			t.Errorf("%s: Status() = %q, want %q", tt.name, got, tt.wantStatus)
		}
		if got := tt.cfg.Effective(canon); got != tt.wantEff {
			t.Errorf("%s: Effective() = %q, want %q", tt.name, got, tt.wantEff)
		}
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
	same := &http.Request{URL: &url.URL{Scheme: "https", Host: "custom.example"}}
	other := &http.Request{URL: &url.URL{Scheme: "https", Host: "other.example"}}

	if err := guard(same, []*http.Request{{}}); err != nil {
		t.Errorf("same-host redirect rejected: %v", err)
	}
	if err := guard(other, []*http.Request{{}}); err == nil {
		t.Error("cross-host redirect accepted, want error")
	}
	if err := guard(same, []*http.Request{{}, {}, {}}); err == nil {
		t.Error("third redirect accepted, want error")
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

	alert := Alert{BaseURL: "https://a.example"}
	sendAlert(context.Background(), send, last, attempts, alert)
	sendAlert(context.Background(), send, last, attempts, alert)
	if len(sent) != 1 {
		t.Fatalf("expected same URL to alert once within cooldown, got %d", len(sent))
	}

	sendAlert(context.Background(), send, last, attempts, Alert{BaseURL: "https://b.example"})
	if len(sent) != 2 {
		t.Fatalf("expected a different URL to alert immediately, got %d", len(sent))
	}

	last[alert.BaseURL] = time.Now().UTC().Add(-AlertCooldown - time.Minute)
	attempts[alert.BaseURL] = time.Now().UTC().Add(-AlertRetryCooldown - time.Minute)
	sendAlert(context.Background(), send, last, attempts, alert)
	if len(sent) != 3 {
		t.Fatalf("expected alert after cooldown, got %d", len(sent))
	}

	failed := make(map[string]time.Time)
	failedAttempts := make(map[string]time.Time)
	sendErr := func(ctx context.Context, a Alert) error { return errors.New("smtp down") }
	sendAlert(context.Background(), sendErr, failed, failedAttempts, Alert{BaseURL: "https://c.example"})
	if _, ok := failed["https://c.example"]; ok {
		t.Fatal("failed send must not start the success cooldown")
	}
	if _, ok := failedAttempts["https://c.example"]; !ok {
		t.Fatal("failed send should start the retry cooldown")
	}
}

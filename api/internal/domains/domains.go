// Package domains manages optional per-group custom domains and verifies that
// they serve this deployment before notification links start using them.
package domains

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

const (
	// MaxFailures is the number of consecutive failed checks before a verified
	// custom domain is ignored again. Keeps a transient outage from flapping
	// every notification back to the canonical URL on the first failure.
	MaxFailures = 3

	// verifyTimeout bounds a single reachability probe.
	verifyTimeout = 10 * time.Second

	// maxProbeBody caps how much of the marker response is read.
	maxProbeBody = 4 << 10

	// AlertCooldown limits failure emails to at most one per domain per day,
	// even when the dev verifier runs every 10 minutes.
	AlertCooldown = 24 * time.Hour

	// AlertRetryCooldown spaces retries after a failed send (for example SMTP
	// temporarily unavailable) without waiting a full day.
	AlertRetryCooldown = time.Hour
)

var (
	ErrNoBaseURL          = errors.New("no base URL configured")
	ErrInstanceIDNotSet   = errors.New("instance_id_not_configured")
	ErrUnreachable        = errors.New("custom domain did not reach this instance")
	ErrChangedDuringProbe = errors.New("base URL changed during verification")
	ErrGroupNotFound      = errors.New("organisation not found")
)

// ProbeError marks a failure that came from the domain probe itself, as opposed
// to a database/persistence error or a concurrent configuration change.
type ProbeError struct {
	Err error
}

func (e *ProbeError) Error() string { return e.Err.Error() }
func (e *ProbeError) Unwrap() error { return e.Err }

// Config is a group's custom-domain state.
type Config struct {
	GroupID    string
	BaseURL    string
	VerifiedAt pgtype.Timestamptz
	CheckedAt  pgtype.Timestamptz
	LastError  string
	Failures   int32
	UpdatedBy  string
	UpdatedAt  pgtype.Timestamptz
}

// Alert describes a failed domain check that should reach the platform admin.
type Alert struct {
	Key            string
	BaseURL        string
	GroupID        string
	GroupName      string
	OrgType        string
	OrgID          string
	Primary        bool
	Status         string
	Error          string
	CheckedAt      time.Time
	LastVerifiedAt time.Time
}

// AlertFunc sends one alert. Returning an error leaves the cooldown untouched
// so the next check can retry (for example when SMTP is temporarily down).
type AlertFunc func(ctx context.Context, alert Alert) error

// groupSettingsStore is the subset of db.Queries needed by the verification
// state machine, so it can be tested without a database.
type groupSettingsStore interface {
	GetGroupSettings(ctx context.Context, groupID string) (db.GroupSetting, error)
	UpdateGroupBaseURLVerification(ctx context.Context, arg db.UpdateGroupBaseURLVerificationParams) (int64, error)
}

type probeFunc func(ctx context.Context, baseURL, expectedInstanceID string) error

// FromGroupSetting converts the DB row to the smaller domain config.
func FromGroupSetting(s db.GroupSetting) Config {
	return Config{
		GroupID:    s.GroupID,
		BaseURL:    s.BaseUrl,
		VerifiedAt: s.BaseUrlVerifiedAt,
		CheckedAt:  s.BaseUrlCheckedAt,
		LastError:  s.BaseUrlLastError,
		Failures:   s.BaseUrlFailures,
		UpdatedBy:  s.BaseUrlUpdatedBy,
		UpdatedAt:  s.BaseUrlUpdatedAt,
	}
}

// Status is the read-only state shown to managers.
func (c Config) Status() string {
	switch {
	case c.BaseURL == "":
		return "unset"
	case !c.VerifiedAt.Valid:
		return "pending"
	case c.Failures >= MaxFailures:
		return "failing"
	default:
		return "active"
	}
}

// Active reports whether notification links should use the custom URL.
func (c Config) Active() bool {
	return c.Status() == "active"
}

// Effective returns the custom URL when active, otherwise the fallback.
func (c Config) Effective(fallback string) string {
	if c.Active() {
		return c.BaseURL
	}
	return fallback
}

// Normalize validates and canonicalizes a custom base URL. Only an HTTPS
// origin is accepted: no path, query, fragment, userinfo, port or IP literal.
func Normalize(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "https" {
		return "", errors.New("custom domain must use https")
	}
	if u.User != nil {
		return "", errors.New("custom domain must not contain credentials")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("custom domain must not contain a path")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("custom domain must not contain a query or fragment")
	}
	if u.Port() != "" {
		return "", errors.New("custom domain must not specify a port")
	}

	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return "", errors.New("custom domain is missing a host")
	}
	if len(host) > 253 {
		return "", errors.New("custom domain is too long")
	}
	if !strings.Contains(host, ".") {
		return "", errors.New("custom domain must contain a dot")
	}
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		return "", errors.New("custom domain must be a public hostname")
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.IsValid() {
		return "", errors.New("custom domain must be a hostname, not an IP address")
	}
	for _, r := range host {
		if r > 127 {
			return "", errors.New("custom domain must be an ASCII/punycode hostname")
		}
	}

	return "https://" + host, nil
}

// Set stores a group's custom URL and resets verification to pending. This is
// the single write path shared by the CLI today and a token API later.
func Set(ctx context.Context, q *db.Queries, groupID, rawURL, actor string) (Config, error) {
	normalized, err := Normalize(rawURL)
	if err != nil {
		return Config{}, err
	}
	// Re-running provisioning with the same URL must not reset an already
	// verified domain. Use --check to force a fresh verification.
	existing, err := Get(ctx, q, groupID)
	if err != nil {
		return Config{}, err
	}
	if existing.BaseURL == normalized {
		return existing, nil
	}
	row, err := q.SetGroupBaseURL(ctx, db.SetGroupBaseURLParams{
		BaseUrl:   normalized,
		UpdatedBy: actor,
		GroupID:   groupID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Config{}, ErrGroupNotFound
		}
		return Config{}, err
	}
	return FromGroupSetting(row), nil
}

// Clear removes a group's custom URL and resets verification state.
func Clear(ctx context.Context, q *db.Queries, groupID, actor string) error {
	rows, err := q.ClearGroupBaseURL(ctx, db.ClearGroupBaseURLParams{
		UpdatedBy: actor,
		GroupID:   groupID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// Get loads a group's custom-domain state.
func Get(ctx context.Context, q *db.Queries, groupID string) (Config, error) {
	return getConfig(ctx, q, groupID)
}

func getConfig(ctx context.Context, store groupSettingsStore, groupID string) (Config, error) {
	settings, err := store.GetGroupSettings(ctx, groupID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Config{}, ErrGroupNotFound
		}
		return Config{}, err
	}
	return FromGroupSetting(settings), nil
}

// Effective resolves the base URL for a group, falling back when no custom URL
// is active. Convenience wrapper for callers that only need the string.
func Effective(ctx context.Context, q *db.Queries, groupID, fallback string) string {
	cfg, err := Get(ctx, q, groupID)
	if err != nil {
		return fallback
	}
	return cfg.Effective(fallback)
}

// VerifyGroup probes the group's configured domain and records the result.
// The returned error is the probe failure; the state update is persisted even
// when probing fails so the UI can show why the domain is not active.
func VerifyGroup(ctx context.Context, q *db.Queries, groupID, expectedInstanceID string) (Config, error) {
	return verifyGroup(ctx, q, groupID, expectedInstanceID, probe)
}

func verifyGroup(
	ctx context.Context,
	store groupSettingsStore,
	groupID string,
	expectedInstanceID string,
	probeFn probeFunc,
) (Config, error) {
	cfg, err := getConfig(ctx, store, groupID)
	if err != nil {
		return Config{}, err
	}
	if cfg.BaseURL == "" {
		return cfg, ErrNoBaseURL
	}
	if expectedInstanceID == "" {
		// Configuration error, not a domain failure: do not count it towards
		// the fallback threshold.
		return cfg, ErrInstanceIDNotSet
	}

	verifyErr := probeFn(ctx, cfg.BaseURL, expectedInstanceID)

	checkedAt := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	verifiedAt := cfg.VerifiedAt
	if verifyErr == nil {
		verifiedAt = checkedAt
	}
	failures := cfg.Failures
	lastError := ""
	if verifyErr != nil {
		failures++
		if failures > MaxFailures {
			failures = MaxFailures
		}
		lastError = verifyErr.Error()
	} else {
		failures = 0
	}

	rows, err := store.UpdateGroupBaseURLVerification(ctx, db.UpdateGroupBaseURLVerificationParams{
		BaseUrlVerifiedAt: verifiedAt,
		BaseUrlCheckedAt:  checkedAt,
		BaseUrlLastError:  lastError,
		BaseUrlFailures:   failures,
		GroupID:           groupID,
		BaseUrl:           cfg.BaseURL,
	})
	if err != nil {
		return cfg, err
	}
	if rows == 0 {
		return cfg, ErrChangedDuringProbe
	}

	cfg.VerifiedAt = verifiedAt
	cfg.CheckedAt = checkedAt
	cfg.LastError = lastError
	cfg.Failures = failures
	if verifyErr != nil {
		return cfg, &ProbeError{Err: verifyErr}
	}
	return cfg, nil
}

// StartVerifier checks every group with a configured custom URL and, when
// checkPrimary is true, APP_BASE_URL itself. It never blocks notification
// sends: sends only read the cached state. A failed check on a domain that was
// previously active is reported through alert, at most once per day per URL.
func StartVerifier(
	ctx context.Context,
	q *db.Queries,
	fallbackBaseURL string,
	expectedInstanceID string,
	checkPrimary bool,
	interval time.Duration,
	alert AlertFunc,
) {
	primaryURL, err := Normalize(fallbackBaseURL)
	if checkPrimary && (err != nil || primaryURL == "") {
		slog.Warn("primary domain monitoring disabled: invalid APP_BASE_URL",
			"url", fallbackBaseURL, "error", err)
		checkPrimary = false
	}

	go func() {
		lastAlert := make(map[string]time.Time)
		lastAttempt := make(map[string]time.Time)

		run := func() {
			rows, err := q.ListGroupsWithBaseURL(ctx)
			if err != nil {
				slog.Error("custom domain verifier: list groups failed", "error", err)
				return
			}
			for _, row := range rows {
				cfg, verifyErr := VerifyGroup(ctx, q, row.GroupID, expectedInstanceID)
				if verifyErr != nil {
					var probeErr *ProbeError
					switch {
					case errors.As(verifyErr, &probeErr):
						slog.Warn("custom domain verification failed",
							"group", row.GroupID, "url", cfg.BaseURL, "error", probeErr.Err)
						// A pending domain is expected to fail until DNS/proxy work
						// is done; only alert for a domain that had been active.
						if cfg.VerifiedAt.Valid {
							group, _ := q.GetGroup(ctx, row.GroupID)
							status := cfg.Status()
							if status == "active" {
								// The check failed but the three-failure fallback
								// has not kicked in yet.
								status = "degraded"
							}
							a := Alert{
								Key:            cfg.BaseURL,
								BaseURL:        cfg.BaseURL,
								GroupID:        row.GroupID,
								GroupName:      group.Name,
								OrgType:        group.OrgType,
								OrgID:          group.ScoutnetID,
								Status:         status,
								Error:          probeErr.Err.Error(),
								CheckedAt:      cfg.CheckedAt.Time,
								LastVerifiedAt: cfg.VerifiedAt.Time,
							}
							sendAlert(ctx, alert, lastAlert, lastAttempt, a)
						}
					case errors.Is(verifyErr, ErrChangedDuringProbe):
						slog.Info("custom domain changed during verification; stale result ignored",
							"group", row.GroupID)
					case errors.Is(verifyErr, ErrNoBaseURL):
						// Cleared while the scheduler was running.
					default:
						slog.Error("custom domain verification state update failed",
							"group", row.GroupID, "url", cfg.BaseURL, "error", verifyErr)
					}
					continue
				}
				slog.Info("custom domain verified", "group", row.GroupID, "url", cfg.BaseURL)
			}

			if !checkPrimary {
				return
			}
			if verifyErr := probe(ctx, primaryURL, expectedInstanceID); verifyErr != nil {
				slog.Warn("primary domain verification failed",
					"url", primaryURL, "error", verifyErr)
				sendAlert(ctx, alert, lastAlert, lastAttempt, Alert{
					Key:       "primary:" + primaryURL,
					BaseURL:   primaryURL,
					Primary:   true,
					Status:    "failed",
					Error:     verifyErr.Error(),
					CheckedAt: time.Now().UTC(),
				})
				return
			}
			slog.Info("primary domain verified", "url", primaryURL)
		}

		// Give the web container and reverse proxy a moment to come up on a
		// deploy/restart before the first probe, so a normal restart does not
		// count as a domain failure.
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}

		run()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}

func sendAlert(
	ctx context.Context,
	alert AlertFunc,
	lastAlert map[string]time.Time,
	lastAttempt map[string]time.Time,
	a Alert,
) {
	if alert == nil {
		return
	}
	now := time.Now().UTC()
	if prev, ok := lastAlert[a.Key]; ok && now.Sub(prev) < AlertCooldown {
		return
	}
	if prev, ok := lastAttempt[a.Key]; ok && now.Sub(prev) < AlertRetryCooldown {
		return
	}
	lastAttempt[a.Key] = now
	if err := alert(ctx, a); err != nil {
		slog.Error("domain alert email failed", "url", a.BaseURL, "error", err)
		return
	}
	lastAlert[a.Key] = now
}

// probe fetches the public health marker over the custom domain and confirms
// that it belongs to this deployment.
func probe(ctx context.Context, baseURL, expectedInstanceID string) error {
	if expectedInstanceID == "" {
		return ErrInstanceIDNotSet
	}

	host := strings.TrimPrefix(baseURL, "https://")
	client := &http.Client{
		Timeout: verifyTimeout,
		Transport: &http.Transport{
			DialContext:           safeDialContext(host),
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 5 * time.Second,
			IdleConnTimeout:       10 * time.Second,
		},
		CheckRedirect: sameHostRedirectGuard(host),
	}

	ctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/health", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "scoutrustning-domain-verifier/1")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("health check returned %s", resp.Status)
	}

	var marker struct {
		Status     string `json:"status"`
		InstanceID string `json:"instance_id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxProbeBody)).Decode(&marker); err != nil {
		return fmt.Errorf("invalid health response: %w", err)
	}
	if marker.Status != "ok" {
		return fmt.Errorf("health status is %q", marker.Status)
	}
	if marker.InstanceID != expectedInstanceID {
		return ErrUnreachable
	}
	return nil
}

// sameHostRedirectGuard allows at most two redirects and only within the
// configured host, so the probe cannot be bounced to another origin.
func sameHostRedirectGuard(expectedHost string) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" {
			return fmt.Errorf("redirected to non-HTTPS URL: %s", req.URL)
		}
		if port := req.URL.Port(); port != "" && port != "443" {
			return fmt.Errorf("redirected to non-443 port: %s", port)
		}
		if !strings.EqualFold(req.URL.Hostname(), expectedHost) {
			return fmt.Errorf("redirected to another host: %s", req.URL.Hostname())
		}
		return nil
	}
}

// safeDialContext resolves the host and refuses private/loopback/link-local
// targets. It dials the first allowed IP directly, so a DNS answer cannot
// redirect the probe to an internal service between lookup and connect.
func safeDialContext(expectedHost string) func(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(host, expectedHost) {
			return nil, fmt.Errorf("unexpected dial host %q", host)
		}

		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		var publicCount int
		var lastErr error
		for _, ip := range ips {
			if !isPublicIP(ip) {
				continue
			}
			publicCount++
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		if publicCount == 0 {
			return nil, fmt.Errorf("no public addresses found for %s", host)
		}
		return nil, lastErr
	}
}

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

func isPublicIP(ip netip.Addr) bool {
	return ip.IsValid() &&
		!ip.IsLoopback() &&
		!ip.IsPrivate() &&
		!ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() &&
		!ip.IsMulticast() &&
		!ip.IsUnspecified() &&
		!cgnatPrefix.Contains(ip)
}

package domains

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

type fakeStore struct {
	settings     db.GroupSetting
	getErr       error
	updateErr    error
	updateRows   int64
	updateParams *db.UpdateGroupBaseURLVerificationParams
}

func newFakeStore() *fakeStore {
	return &fakeStore{updateRows: 1}
}

func (s *fakeStore) GetGroupSettings(_ context.Context, _ string) (db.GroupSetting, error) {
	return s.settings, s.getErr
}

func (s *fakeStore) UpdateGroupBaseURLVerification(_ context.Context, arg db.UpdateGroupBaseURLVerificationParams) (int64, error) {
	params := arg
	s.updateParams = &params
	return s.updateRows, s.updateErr
}

func noProbe(_ context.Context, _ string, _ string) error { return nil }

func TestVerifyGroup_Success(t *testing.T) {
	oldVerified := pgtype.Timestamptz{Time: time.Now().UTC().Add(-48 * time.Hour), Valid: true}
	store := newFakeStore()
	store.settings = db.GroupSetting{
		GroupID:           "766",
		BaseUrl:           "https://custom.example",
		BaseUrlVerifiedAt: oldVerified,
		BaseUrlFailures:   2,
		BaseUrlLastError:  "previous failure",
	}

	cfg, err := verifyGroup(context.Background(), store, "766", "instance-1", noProbe)
	if err != nil {
		t.Fatalf("verifyGroup returned error: %v", err)
	}
	if cfg.Status() != "active" {
		t.Errorf("status = %q, want active", cfg.Status())
	}
	if cfg.Failures != 0 {
		t.Errorf("failures = %d, want 0", cfg.Failures)
	}
	if cfg.LastError != "" {
		t.Errorf("last error = %q, want empty", cfg.LastError)
	}
	if !cfg.VerifiedAt.Valid || !cfg.VerifiedAt.Time.After(oldVerified.Time) {
		t.Errorf("verified_at was not refreshed: %v", cfg.VerifiedAt)
	}
	if !cfg.CheckedAt.Valid {
		t.Error("checked_at was not set")
	}
	if store.updateParams == nil {
		t.Fatal("expected verification state to be persisted")
	}
	if store.updateParams.BaseUrl != "https://custom.example" {
		t.Errorf("persisted base_url = %q", store.updateParams.BaseUrl)
	}
}

func TestVerifyGroup_ProbeFailure(t *testing.T) {
	oldVerified := pgtype.Timestamptz{Time: time.Now().UTC().Add(-time.Hour), Valid: true}
	store := newFakeStore()
	store.settings = db.GroupSetting{
		GroupID:           "766",
		BaseUrl:           "https://custom.example",
		BaseUrlVerifiedAt: oldVerified,
	}

	boom := errors.New("dial tcp: connection refused")
	cfg, err := verifyGroup(context.Background(), store, "766", "instance-1",
		func(_ context.Context, _ string, _ string) error { return boom })

	var probeErr *ProbeError
	if !errors.As(err, &probeErr) {
		t.Fatalf("expected *ProbeError, got %T: %v", err, err)
	}
	if !errors.Is(err, boom) {
		t.Errorf("ProbeError does not wrap the probe error")
	}
	if cfg.Failures != 1 {
		t.Errorf("failures = %d, want 1", cfg.Failures)
	}
	if cfg.LastError != boom.Error() {
		t.Errorf("last error = %q, want %q", cfg.LastError, boom.Error())
	}
	if !cfg.VerifiedAt.Valid || !cfg.VerifiedAt.Time.Equal(oldVerified.Time) {
		t.Errorf("verified_at should be preserved on failure, got %v", cfg.VerifiedAt)
	}
	// Still active for the first two failures.
	if cfg.Status() != "active" {
		t.Errorf("status = %q, want active during grace window", cfg.Status())
	}
	if got := cfg.Effective("https://canonical.example"); got != "https://custom.example" {
		t.Errorf("effective = %q, want custom during grace window", got)
	}
}

func TestVerifyGroup_FailureCapAndFallback(t *testing.T) {
	store := newFakeStore()
	store.settings = db.GroupSetting{
		GroupID:           "766",
		BaseUrl:           "https://custom.example",
		BaseUrlVerifiedAt: pgtype.Timestamptz{Time: time.Now().UTC().Add(-time.Hour), Valid: true},
		BaseUrlFailures:   MaxFailures - 1,
	}

	cfg, err := verifyGroup(context.Background(), store, "766", "instance-1",
		func(_ context.Context, _ string, _ string) error { return errors.New("boom") })
	if err == nil {
		t.Fatal("expected probe error")
	}
	if cfg.Failures != MaxFailures {
		t.Errorf("failures = %d, want %d", cfg.Failures, MaxFailures)
	}
	if cfg.Status() != "failing" {
		t.Errorf("status = %q, want failing", cfg.Status())
	}
	if got := cfg.Effective("https://canonical.example"); got != "https://canonical.example" {
		t.Errorf("effective = %q, want fallback", got)
	}
}

func TestVerifyGroup_RequiresInstanceID(t *testing.T) {
	store := newFakeStore()
	store.settings = db.GroupSetting{
		GroupID:         "766",
		BaseUrl:         "https://custom.example",
		BaseUrlFailures: 1,
	}
	probeCalled := false

	cfg, err := verifyGroup(context.Background(), store, "766", "",
		func(_ context.Context, _ string, _ string) error {
			probeCalled = true
			return nil
		})
	if !errors.Is(err, ErrInstanceIDNotSet) {
		t.Fatalf("expected ErrInstanceIDNotSet, got %v", err)
	}
	if probeCalled {
		t.Error("probe ran without an instance ID")
	}
	if store.updateParams != nil {
		t.Error("state was updated without an instance ID")
	}
	if cfg.Failures != 1 {
		t.Errorf("failures changed to %d", cfg.Failures)
	}
}

func TestVerifyGroup_NoBaseURL(t *testing.T) {
	store := newFakeStore()
	store.settings = db.GroupSetting{GroupID: "766"}

	if _, err := verifyGroup(context.Background(), store, "766", "instance-1", noProbe); !errors.Is(err, ErrNoBaseURL) {
		t.Fatalf("expected ErrNoBaseURL, got %v", err)
	}
	if store.updateParams != nil {
		t.Error("state was updated with no base URL")
	}
}

func TestVerifyGroup_ChangedDuringProbe(t *testing.T) {
	store := newFakeStore()
	store.updateRows = 0
	store.settings = db.GroupSetting{
		GroupID:           "766",
		BaseUrl:           "https://custom.example",
		BaseUrlVerifiedAt: pgtype.Timestamptz{Time: time.Now().UTC().Add(-time.Hour), Valid: true},
	}

	_, err := verifyGroup(context.Background(), store, "766", "instance-1", noProbe)
	if !errors.Is(err, ErrChangedDuringProbe) {
		t.Fatalf("expected ErrChangedDuringProbe, got %v", err)
	}
	var probeErr *ProbeError
	if errors.As(err, &probeErr) {
		t.Error("concurrent change must not be reported as a probe failure")
	}
}

func TestVerifyGroup_StateUpdateError(t *testing.T) {
	dbErr := errors.New("database unavailable")
	store := newFakeStore()
	store.updateErr = dbErr
	store.settings = db.GroupSetting{
		GroupID: "766",
		BaseUrl: "https://custom.example",
	}

	_, err := verifyGroup(context.Background(), store, "766", "instance-1", noProbe)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected state update error, got %v", err)
	}
	var probeErr *ProbeError
	if errors.As(err, &probeErr) {
		t.Error("state update error must not be reported as a probe failure")
	}
}

func TestVerifyGroup_GetError(t *testing.T) {
	dbErr := errors.New("database unavailable")
	store := newFakeStore()
	store.getErr = dbErr

	if _, err := verifyGroup(context.Background(), store, "766", "instance-1", noProbe); !errors.Is(err, dbErr) {
		t.Fatalf("expected get error, got %v", err)
	}
}

func TestVerifyGroup_GroupNotFound(t *testing.T) {
	store := newFakeStore()
	store.getErr = pgx.ErrNoRows

	if _, err := verifyGroup(context.Background(), store, "766", "instance-1", noProbe); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("expected ErrGroupNotFound, got %v", err)
	}
}

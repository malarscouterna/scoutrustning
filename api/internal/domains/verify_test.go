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

func TestVerifyGroup_ProbeFailureAndFallback(t *testing.T) {
	oldVerified := pgtype.Timestamptz{Time: time.Now().UTC().Add(-time.Hour), Valid: true}
	boom := errors.New("dial tcp: connection refused")
	failProbe := func(_ context.Context, _ string, _ string) error { return boom }
	const canon = "https://canonical.example"

	store := newFakeStore()
	store.settings = db.GroupSetting{GroupID: "766", BaseUrl: "https://custom.example", BaseUrlVerifiedAt: oldVerified}

	cfg, err := verifyGroup(context.Background(), store, "766", "instance-1", failProbe)
	var probeErr *ProbeError
	if !errors.As(err, &probeErr) || !errors.Is(err, boom) {
		t.Fatalf("expected *ProbeError wrapping probe error, got %T: %v", err, err)
	}
	if cfg.Failures != 1 || cfg.LastError != boom.Error() {
		t.Errorf("failures/last error = %d / %q", cfg.Failures, cfg.LastError)
	}
	if !cfg.VerifiedAt.Time.Equal(oldVerified.Time) {
		t.Errorf("verified_at should be preserved on failure, got %v", cfg.VerifiedAt)
	}
	if cfg.Status() != "active" || cfg.Effective(canon) != "https://custom.example" {
		t.Errorf("expected custom domain to stay active during grace window, status %q", cfg.Status())
	}

	store.settings.BaseUrlFailures = MaxFailures - 1
	cfg, err = verifyGroup(context.Background(), store, "766", "instance-1", failProbe)
	if err == nil {
		t.Fatal("expected probe error")
	}
	if cfg.Failures != MaxFailures || cfg.Status() != "failing" || cfg.Effective(canon) != canon {
		t.Errorf("failures %d, status %q, effective %q: want failing fallback", cfg.Failures, cfg.Status(), cfg.Effective(canon))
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

func TestVerifyGroup_ErrorsPassThrough(t *testing.T) {
	dbErr := errors.New("database unavailable")
	withURL := db.GroupSetting{GroupID: "766", BaseUrl: "https://custom.example"}
	tests := []struct {
		name    string
		setup   func(*fakeStore)
		want    error
		noWrite bool
		notWrap bool
	}{
		{"no base url", func(s *fakeStore) { s.settings = db.GroupSetting{GroupID: "766"} }, ErrNoBaseURL, true, false},
		{"get error", func(s *fakeStore) { s.getErr = dbErr }, dbErr, true, false},
		{"group not found", func(s *fakeStore) { s.getErr = pgx.ErrNoRows }, ErrGroupNotFound, true, false},
		{"state update error", func(s *fakeStore) { s.settings = withURL; s.updateErr = dbErr }, dbErr, false, true},
	}
	for _, tt := range tests {
		store := newFakeStore()
		tt.setup(store)
		_, err := verifyGroup(context.Background(), store, "766", "instance-1", noProbe)
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, err, tt.want)
		}
		if tt.noWrite && store.updateParams != nil {
			t.Errorf("%s: state was updated", tt.name)
		}
		var probeErr *ProbeError
		if tt.notWrap && errors.As(err, &probeErr) {
			t.Errorf("%s: must not be reported as a probe failure", tt.name)
		}
	}
}

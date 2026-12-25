package tests

import (
	"os"
	"testing"

	"github.com/malarscouterna/scoutrustning/api/internal/images"
	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func TestMain(m *testing.M) {
	// Fixed 32-byte hex key for tests — never used in production.
	os.Setenv("SETTINGS_ENCRYPTION_KEY", "0000000000000000000000000000000000000000000000000000000000000000")
	testutil.SetupShared()
	// libvips cannot be restarted once shut down, so it lives for the whole run.
	images.InitVips()
	code := m.Run()
	images.ShutdownVips()
	testutil.TeardownShared()
	os.Exit(code)
}

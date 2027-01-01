package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/malarscouterna/scoutrustning/api/internal/testutil"
)

func TestRunMigrations(t *testing.T) {
	ctx := context.Background()
	container, dbURL, err := testutil.StartPostgres(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer container.Terminate(ctx)

	t.Setenv("MIGRATIONS_DIR", "../../migrations")
	if err := runMigrations(dbURL); err != nil {
		t.Fatalf("migrating an empty database: %v", err)
	}
	if err := runMigrations(dbURL); err != nil {
		t.Fatalf("migrating an up-to-date database: %v", err)
	}

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "SELECT id FROM bookings"); err != nil {
		t.Errorf("schema is missing after migrating: %v", err)
	}

	// The check before a production deploy relies on a broken migration being
	// reported as an error.
	broken := t.TempDir()
	if err := os.CopyFS(broken, os.DirFS("../../migrations")); err != nil {
		t.Fatal(err)
	}
	sql := "-- +goose Up\nALTER TABLE does_not_exist ADD COLUMN x int;\n"
	if err := os.WriteFile(filepath.Join(broken, "99999999999999_broken.sql"), []byte(sql), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIGRATIONS_DIR", broken)
	if err := runMigrations(dbURL); err == nil {
		t.Error("a broken migration returned no error")
	}
}

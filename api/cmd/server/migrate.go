package main

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/pressly/goose/v3"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const defaultDatabaseURL = "postgres://utrustning:utrustning@localhost:5432/utrustning?sslmode=disable"

// runMigrate applies pending migrations and exits. It starts no server and no
// background jobs, so it is safe to run against a copy of production data:
// starting the whole API there would send real reminders.
func runMigrate() {
	if err := runMigrations(getenv("DATABASE_URL", defaultDatabaseURL)); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}
}

// runMigrations waits for the database and applies pending migrations.
// It uses database/sql because goose requires it.
func runMigrations(dbURL string) error {
	goose.SetBaseFS(os.DirFS(getenv("MIGRATIONS_DIR", "migrations")))

	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	if err := waitForDatabase(sqlDB); err != nil {
		return err
	}
	slog.Info("database connected")

	if err := goose.Up(sqlDB, "."); err != nil {
		return err
	}
	slog.Info("migrations applied")
	return nil
}

func waitForDatabase(sqlDB *sql.DB) error {
	const attempts = 30
	var err error
	for i := range attempts {
		if err = sqlDB.Ping(); err == nil {
			return nil
		}
		if i < attempts-1 {
			time.Sleep(time.Second)
		}
	}
	return fmt.Errorf("database not ready after %d attempts: %w", attempts, err)
}

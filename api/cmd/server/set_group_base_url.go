package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/domains"
)

// runSetGroupBaseURL is the platform-admin command for managing a group's
// optional custom notification domain. The same operations are reused by a
// future token-authenticated self-service API.
func runSetGroupBaseURL(args []string) {
	fs := flag.NewFlagSet("set-group-base-url", flag.ExitOnError)
	orgType := fs.String("org-type", auth.OrgTypeGroup, "Scoutnet organisation type")
	orgID := fs.String("org-id", "", "Scoutnet organisation ID (required)")
	groupID := fs.String("group-id", "", "Alias for --org-id")
	baseURL := fs.String("base-url", "", "Custom notification base URL, e.g. https://utrustning.example.se")
	clear := fs.Bool("clear", false, "Remove the custom base URL and fall back immediately")
	check := fs.Bool("check", false, "Run verification now and print the result")
	show := fs.Bool("show", false, "Print the current state (default when no action is given)")
	instanceID := fs.String("instance-id", os.Getenv("INSTANCE_ID"), "Expected instance ID (defaults to INSTANCE_ID)")
	fs.Parse(args)

	scoutnetID := *orgID
	if scoutnetID == "" {
		scoutnetID = *groupID
	}
	if scoutnetID == "" {
		fs.Usage()
		fmt.Fprintln(os.Stderr, "\n--org-id (or --group-id) is required")
		os.Exit(1)
	}
	if !auth.IsOrgType(*orgType) {
		fmt.Fprintf(os.Stderr, "Unknown --org-type %q\n", *orgType)
		os.Exit(1)
	}
	tenantID := auth.TenantKey(*orgType, scoutnetID)

	dbURL := getenv("DATABASE_URL", "postgres://utrustning:utrustning@localhost:5432/utrustning?sslmode=disable")
	if err := runMigrationsForInit(dbURL); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to run migrations: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	q := db.New(pool)

	actionTaken := false
	if *clear {
		if err := domains.Clear(ctx, q, tenantID, "cli:set-group-base-url"); err != nil {
			fatalDomainError("Failed to clear base URL", err)
		}
		fmt.Println("Cleared custom base URL - notifications use APP_BASE_URL.")
		actionTaken = true
	} else if *baseURL != "" {
		cfg, err := domains.Set(ctx, q, tenantID, *baseURL, "cli:set-group-base-url")
		if err != nil {
			fatalDomainError("Failed to set base URL", err)
		}
		fmt.Printf("Set custom base URL: %s (status: %s)\n", cfg.BaseURL, cfg.Status())
		actionTaken = true
	}

	if *check {
		cfg, err := domains.VerifyGroup(ctx, q, tenantID, *instanceID)
		if err != nil && errors.Is(err, domains.ErrGroupNotFound) {
			fatalDomainError("Verification failed", err)
		}
		printDomainState(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Verification failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Verification succeeded.")
		actionTaken = true
	}

	if *show || !actionTaken {
		cfg, err := domains.Get(ctx, q, tenantID)
		if err != nil {
			fatalDomainError("Failed to read base URL", err)
		}
		printDomainState(cfg)
	}
}

func fatalDomainError(action string, err error) {
	if errors.Is(err, domains.ErrGroupNotFound) {
		fmt.Fprintf(os.Stderr, "%s: organisation not found (run init-group first)\n", action)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "%s: %v\n", action, err)
	os.Exit(1)
}

func printDomainState(cfg domains.Config) {
	fmt.Printf("Organisation: %s\n", cfg.GroupID)
	fmt.Printf("Base URL:     %s\n", displayValue(cfg.BaseURL))
	fmt.Printf("Status:       %s\n", cfg.Status())
	if cfg.CheckedAt.Valid {
		fmt.Printf("Last checked: %s\n", cfg.CheckedAt.Time.UTC().Format("2006-01-02T15:04:05Z"))
	}
	if cfg.VerifiedAt.Valid {
		fmt.Printf("Verified at:  %s\n", cfg.VerifiedAt.Time.UTC().Format("2006-01-02T15:04:05Z"))
	}
	if cfg.Failures > 0 {
		fmt.Printf("Failures:     %d\n", cfg.Failures)
	}
	if cfg.LastError != "" {
		fmt.Printf("Last error:   %s\n", cfg.LastError)
	}
	if cfg.UpdatedBy != "" {
		fmt.Printf("Updated by:   %s\n", cfg.UpdatedBy)
	}
	if cfg.UpdatedAt.Valid {
		fmt.Printf("Updated at:   %s\n", cfg.UpdatedAt.Time.UTC().Format("2006-01-02T15:04:05Z"))
	}
}

func displayValue(v string) string {
	if v == "" {
		return "(none - using APP_BASE_URL)"
	}
	return v
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/clintabrown/sbs/internal/adapter/postgres"
	"github.com/clintabrown/sbs/internal/auth"
	"github.com/clintabrown/sbs/internal/config"
	"github.com/jmoiron/sqlx"
)

//nolint:gosec // usage text, not a credential
const tokenUsage = `usage: sbs token <command>

commands:
  create       create an API token
  revoke       revoke an API token

create flags:
  -company     Company name (required)
  -expires     token lifetime, for example 720h (default: no expiry)

revoke flags:
  -id          token identifier (required)`

func runToken(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(tokenUsage)
	}

	switch args[0] {
	case "create":
		return runTokenCreate(ctx, args[1:])
	case "revoke":
		return runTokenRevoke(ctx, args[1:])
	default:
		return fmt.Errorf("unknown token command %q\n\n%s", args[0], tokenUsage)
	}
}

// runTokenCreate stores a new API token and prints it one time.
func runTokenCreate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("token create", flag.ContinueOnError)
	company := fs.String("company", "", "Company name")
	expires := fs.Duration("expires", 0, "token lifetime, zero for no expiry")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if *company == "" {
		return errors.New("token create: -company is required")
	}

	db, err := openAdminDB(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	return createToken(ctx, db, *company, *expires, os.Stdout)
}

// createToken stores a new API token for the Company and prints it one time.
func createToken(ctx context.Context, db *sqlx.DB, company string, expires time.Duration, out io.Writer) error {
	found, err := postgres.NewCompanyRepository(db).GetByName(ctx, company)
	if err != nil {
		return fmt.Errorf("find company %q: %w", company, err)
	}

	generated, err := auth.Generate()
	if err != nil {
		return err
	}

	var expiresAt *time.Time

	if expires > 0 {
		at := time.Now().Add(expires)
		expiresAt = &at
	}

	token, err := postgres.NewAPITokenRepository(db).Create(ctx, found.ID, generated.Hash, generated.Prefix, expiresAt)
	if err != nil {
		return err
	}

	writeToken(out, token, generated.Raw)

	return nil
}

// runTokenRevoke marks an API token as revoked.
func runTokenRevoke(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("token revoke", flag.ContinueOnError)
	id := fs.String("id", "", "token identifier")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if *id == "" {
		return errors.New("token revoke: -id is required")
	}

	db, err := openAdminDB(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	return revokeToken(ctx, db, *id, os.Stdout)
}

// revokeToken marks an API token as revoked.
func revokeToken(ctx context.Context, db *sqlx.DB, id string, out io.Writer) error {
	if err := postgres.NewAPITokenRepository(db).Revoke(ctx, id); err != nil {
		return err
	}

	_, err := fmt.Fprintf(out, "revoked: %s\n", id)

	return err
}

// openAdminDB opens the database with the admin role.
func openAdminDB(ctx context.Context) (*sqlx.DB, error) {
	cfg, err := config.LoadAdmin()
	if err != nil {
		return nil, err
	}

	return postgres.Open(ctx, cfg.DatabaseURL)
}

// writeToken prints a new token and its metadata. The raw token is shown one time.
func writeToken(w io.Writer, token postgres.APIToken, raw string) {
	expiresAt := "never"
	if token.ExpiresAt != nil {
		expiresAt = token.ExpiresAt.UTC().Format(time.RFC3339)
	}

	_, _ = fmt.Fprintf(w, "token: %s\nid: %s\nprefix: %s\nexpires_at: %s\n",
		raw, token.ID, token.Prefix, expiresAt)
}

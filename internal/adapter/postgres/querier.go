package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// ErrInvalidArgument reports an argument that the repository cannot use.
var ErrInvalidArgument = errors.New("invalid argument")

// ErrNotFound reports a record that does not exist.
var ErrNotFound = errors.New("record not found")

// ErrStateConflict reports a record that is not in the expected state.
var ErrStateConflict = errors.New("record state conflict")

// Querier is the set of database operations that a repository uses.
// A *sqlx.DB and a *sqlx.Tx both implement it.
type Querier interface {
	sqlx.ExtContext
	GetContext(ctx context.Context, dest any, query string, args ...any) error
	SelectContext(ctx context.Context, dest any, query string, args ...any) error
}

// queryError adds a message to a query error.
// It reports a missing row as ErrNotFound.
func queryError(err error, message string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s: %w", message, ErrNotFound)
	}

	return fmt.Errorf("%s: %w", message, err)
}

// requireOneRow returns an error when a statement changed no row.
func requireOneRow(result sql.Result, message string) error {
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: %w", message, err)
	}

	if changed == 0 {
		return fmt.Errorf("%s: %w", message, ErrNotFound)
	}

	return nil
}

// requireChanged returns an error when a statement changed no row.
// It reports a record that moved out of the expected state as ErrStateConflict.
func requireChanged(result sql.Result, message string) error {
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: %w", message, err)
	}

	if changed == 0 {
		return fmt.Errorf("%s: %w", message, ErrStateConflict)
	}

	return nil
}

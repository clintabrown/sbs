package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// Readiness checks the database connection and the applied migrations.
type Readiness struct {
	db *sqlx.DB
}

// NewReadiness creates a readiness check.
func NewReadiness(db *sqlx.DB) Readiness {
	return Readiness{db: db}
}

// Ready returns an error if the database is unreachable or not migrated.
func (r Readiness) Ready(ctx context.Context) error {
	var applied int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM flyway_schema_history WHERE success`).Scan(&applied)
	if err != nil {
		return fmt.Errorf("query migration history: %w", err)
	}
	if applied == 0 {
		return errors.New("no migrations applied")
	}
	return nil
}

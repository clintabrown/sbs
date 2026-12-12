// Package postgres implements the database adapters.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

const (
	maxConnections  = 10
	maxConnLifetime = time.Hour
	pingTimeout     = 5 * time.Second
)

// Open creates a connection pool and checks that the database answers.
func Open(ctx context.Context, dsn string) (*sqlx.DB, error) {
	connectCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	db, err := sqlx.ConnectContext(connectCtx, "postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(maxConnections)
	db.SetConnMaxLifetime(maxConnLifetime)
	return db, nil
}

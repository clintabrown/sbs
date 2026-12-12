package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	// releaseTimeout bounds the unlock when the worker stops.
	releaseTimeout = 5 * time.Second
	// workerLockKey is the advisory lock key of the singleton worker.
	workerLockKey int64 = 0x7362735f776f726b
)

// ErrWorkerRunning reports a second worker process.
var ErrWorkerRunning = errors.New("another worker is running")

// WorkerLock is the singleton lock of the worker.
// It holds one database connection until it is released.
type WorkerLock struct {
	conn *sql.Conn
}

// AcquireWorkerLock takes the worker lock.
// It returns ErrWorkerRunning when another worker holds it.
func AcquireWorkerLock(ctx context.Context, db *sqlx.DB) (*WorkerLock, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("open worker lock connection: %w", err)
	}

	var locked bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, workerLockKey).Scan(&locked); err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("take worker lock: %w", err)
	}

	if !locked {
		_ = conn.Close()

		return nil, ErrWorkerRunning
	}

	return &WorkerLock{conn: conn}, nil
}

// Release unlocks and returns the connection to the pool.
func (l *WorkerLock) Release() {
	if l == nil || l.conn == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
	defer cancel()

	_, _ = l.conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, workerLockKey)
	_ = l.conn.Close()
	l.conn = nil
}

//go:build integration

package main

import (
	"context"
	"os"
	"testing"

	"github.com/clintabrown/sbs/internal/adapter/postgres"
)

func TestRun_StopsWhenAnotherWorkerHoldsTheLock(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Setenv("DATABASE_URL", defaultTestDSN)
	}

	ctx := context.Background()

	db, err := postgres.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	lock, err := postgres.AcquireWorkerLock(ctx, db)
	if err != nil {
		t.Fatalf("acquire worker lock: %v", err)
	}
	defer lock.Release()

	if err := run(ctx, []string{"worker"}); err != nil {
		t.Fatalf("run() error = %v, want nil", err)
	}
}

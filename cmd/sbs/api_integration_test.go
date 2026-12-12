//go:build integration

package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

// defaultTestDSN is the development database of the compose stack.
//
//nolint:gosec // test credential
const defaultTestDSN = "postgres://sbs:sbs@localhost:5432/sbs?sslmode=disable"

func TestRun_StartsAndStopsTheAPI(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Setenv("DATABASE_URL", defaultTestDSN)
	}

	// Reserve a free port so the test can reach the server.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	t.Setenv("HTTP_ADDR", addr)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"api"}) }()

	waitForHealth(t, addr)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run() did not stop after the context ended")
	}
}

// waitForHealth polls the health endpoint until the API answers.
func waitForHealth(t *testing.T, addr string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/health") //nolint:gosec // test server URL
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("the API did not become healthy")
}

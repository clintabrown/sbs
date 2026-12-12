package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRun_RejectsWorkerWithoutDatabase(t *testing.T) {
	tests := []struct {
		args string
		name string
	}{
		{
			name: "Rejects a missing database URL.",
			args: "",
		},
		{
			name: "Rejects an unreachable database.",
			args: "postgres://sbs@127.0.0.1:1/sbs?sslmode=disable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", tt.args)

			if err := run(context.Background(), []string{"worker"}); err == nil {
				t.Fatal("run() error = nil, want an error")
			}
		})
	}
}

func TestRun_DispatchesCommands(t *testing.T) {
	t.Parallel()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(ts.Close)

	badCA := filepath.Join(t.TempDir(), "bad-ca.pem")
	if err := os.WriteFile(badCA, []byte("not a certificate"), 0o600); err != nil {
		t.Fatalf("write CA file: %v", err)
	}

	tests := []struct {
		args    []string
		name    string
		wantErr bool
	}{
		{
			name: "Runs the healthcheck command.",
			args: []string{"healthcheck", "-url", ts.URL},
		},
		{
			name:    "Rejects no command.",
			args:    nil,
			wantErr: true,
		},
		{
			name:    "Rejects an unknown command.",
			args:    []string{"unknown"},
			wantErr: true,
		},
		{
			name:    "Rejects an unknown healthcheck flag.",
			args:    []string{"healthcheck", "-unknown"},
			wantErr: true,
		},
		{
			name:    "Rejects a missing CA certificate.",
			args:    []string{"healthcheck", "-url", ts.URL, "-cacert", filepath.Join(t.TempDir(), "missing.pem")},
			wantErr: true,
		},
		{
			name:    "Rejects a CA file without certificates.",
			args:    []string{"healthcheck", "-url", ts.URL, "-cacert", badCA},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := run(context.Background(), tt.args)
			if tt.wantErr != (err != nil) {
				t.Errorf("run() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

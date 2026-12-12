package main

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/adapter/postgres"
	"github.com/clintabrown/sbs/internal/domain"
)

func TestRunToken(t *testing.T) {
	tests := []struct {
		env  map[string]string
		args []string
		name string
	}{
		{
			name: "Rejects no command.",
		},
		{
			name: "Rejects an unknown command.",
			args: []string{"unknown"},
		},
		{
			name: "Rejects create without a company.",
			args: []string{"create"},
			env:  map[string]string{"DATABASE_ADMIN_URL": "postgres://localhost/sbs"},
		},
		{
			name: "Rejects create without an admin database URL.",
			args: []string{"create", "-company", "Alpha Sales"},
		},
		{
			name: "Rejects revoke without an id.",
			args: []string{"revoke"},
			env:  map[string]string{"DATABASE_ADMIN_URL": "postgres://localhost/sbs"},
		},
		{
			name: "Rejects revoke without an admin database URL.",
			args: []string{"revoke", "-id", "11111111-1111-4111-8111-111111111111"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_ADMIN_URL", "")
			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			if err := runToken(context.Background(), tt.args); err == nil {
				t.Fatal("runToken() error = nil, want an error")
			}
		})
	}
}

func TestWriteToken(t *testing.T) {
	t.Parallel()

	expiresAt := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		args struct {
			raw   string
			token postgres.APIToken
		}
		name string
		want string
	}{
		{
			name: "Prints a token without an expiry.",
			args: struct {
				raw   string
				token postgres.APIToken
			}{
				raw: "sbs_secret",
				token: postgres.APIToken{
					ID:     "11111111-1111-4111-8111-111111111111",
					Prefix: "sbs_secret",
				},
			},
			want: "token: sbs_secret\nid: 11111111-1111-4111-8111-111111111111\nprefix: sbs_secret\nexpires_at: never\n",
		},
		{
			name: "Prints a token with an expiry.",
			args: struct {
				raw   string
				token postgres.APIToken
			}{
				raw: "sbs_secret",
				token: postgres.APIToken{
					CompanyID: domain.CompanyID("22222222-2222-4222-8222-222222222222"),
					ExpiresAt: &expiresAt,
					ID:        "11111111-1111-4111-8111-111111111111",
					Prefix:    "sbs_secret",
				},
			},
			want: "token: sbs_secret\nid: 11111111-1111-4111-8111-111111111111\nprefix: sbs_secret\nexpires_at: 2026-12-13T10:00:00Z\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			writeToken(&buf, tt.args.token, tt.args.raw)

			if res := buf.String(); res != tt.want {
				t.Errorf("writeToken() = %q, want %q", res, tt.want)
			}
		})
	}
}

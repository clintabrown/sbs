//go:build integration

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/adapter/postgres"
	"github.com/jmoiron/sqlx"
)

const (
	// defaultAdminTestDSN is the development database with the admin role.
	//
	//nolint:gosec // test credential
	defaultAdminTestDSN = "postgres://sbs_admin:sbs_admin@localhost:5432/sbs?sslmode=disable"
)

// openTestDB opens a test database from the environment or the default DSN.
func openTestDB(t *testing.T, env, dsn string) *sqlx.DB {
	t.Helper()

	if value := os.Getenv(env); value != "" {
		dsn = value
	}

	db, err := postgres.Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func TestCreateToken_StoresAndRevokes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	owner := openTestDB(t, "DATABASE_URL", defaultTestDSN)
	admin := openTestDB(t, "ADMIN_DATABASE_URL", defaultAdminTestDSN)

	name := fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano())
	company, err := postgres.NewCompanyRepository(owner).Create(ctx, name)
	if err != nil {
		t.Fatalf("create company: %v", err)
	}

	tests := []struct {
		args struct {
			company string
			expires time.Duration
		}
		name string
		want struct {
			err      bool
			revoked  bool
			expires  bool
			prefix   string
			rawToken bool
		}
	}{
		{
			name: "Creates a token with an expiry.",
			args: struct {
				company string
				expires time.Duration
			}{company: name, expires: time.Hour},
			want: struct {
				err      bool
				revoked  bool
				expires  bool
				prefix   string
				rawToken bool
			}{prefix: "sbs_", expires: true, rawToken: true},
		},
		{
			name: "Rejects an unknown company.",
			args: struct {
				company string
				expires time.Duration
			}{company: name + "-missing"},
			want: struct {
				err      bool
				revoked  bool
				expires  bool
				prefix   string
				rawToken bool
			}{err: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer
			err := createToken(ctx, admin, tt.args.company, tt.args.expires, &out)
			if tt.want.err {
				if err == nil {
					t.Fatal("createToken() error = nil, want an error")
				}
				return
			}

			if err != nil {
				t.Fatalf("createToken() error = %v", err)
			}
			if strings.Contains(out.String(), "token: "+tt.want.prefix) != tt.want.rawToken {
				t.Errorf("createToken() output = %q, want a raw token", out.String())
			}

			var stored struct {
				ExpiresAt *time.Time `db:"expires_at"`
				ID        string     `db:"id"`
				Prefix    string     `db:"prefix"`
			}
			if err := admin.GetContext(ctx, &stored,
				`SELECT expires_at, id, prefix FROM api_tokens WHERE company_id = $1`,
				company.ID.String(),
			); err != nil {
				t.Fatalf("read token: %v", err)
			}
			if !strings.HasPrefix(stored.Prefix, tt.want.prefix) {
				t.Errorf("prefix = %q, want it to start with %q", stored.Prefix, tt.want.prefix)
			}
			if (stored.ExpiresAt != nil) != tt.want.expires {
				t.Errorf("expires_at = %v, want expires %t", stored.ExpiresAt, tt.want.expires)
			}

			out.Reset()
			if err := revokeToken(ctx, admin, stored.ID, &out); err != nil {
				t.Fatalf("revokeToken() error = %v", err)
			}
			if !strings.Contains(out.String(), "revoked: "+stored.ID) {
				t.Errorf("revokeToken() output = %q, want the token ID", out.String())
			}
		})
	}
}

func TestRevokeToken_RejectsAnUnknownID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want error
	}{
		{
			name: "Returns a state conflict.",
			want: postgres.ErrStateConflict,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			admin := openTestDB(t, "ADMIN_DATABASE_URL", defaultAdminTestDSN)
			var out bytes.Buffer
			err := revokeToken(context.Background(), admin, "11111111-1111-4111-8111-111111111111", &out)
			if err == nil || !strings.Contains(err.Error(), tt.want.Error()) {
				t.Fatalf("revokeToken() error = %v, want %v", err, tt.want)
			}
		})
	}
}

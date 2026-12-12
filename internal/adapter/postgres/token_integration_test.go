//go:build integration

package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/auth"
	"github.com/clintabrown/sbs/internal/domain"
	"github.com/jmoiron/sqlx"
)

// defaultAdminTestDSN is the development database with the admin role.
//
//nolint:gosec // test credential
const defaultAdminTestDSN = "postgres://sbs_admin:sbs_admin@localhost:5432/sbs?sslmode=disable"

// adminDB opens the test database with the admin role.
func adminDB(t *testing.T) *sqlx.DB {
	t.Helper()

	dsn := os.Getenv("ADMIN_DATABASE_URL")
	if dsn == "" {
		dsn = defaultAdminTestDSN
	}

	db, err := Open(context.Background(), dsn)
	mustNoError(t, "open admin test database", err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// newTokenHash returns a token hash that is unique within the test run.
func newTokenHash(t *testing.T) []byte {
	t.Helper()

	generated, err := auth.Generate()
	mustNoError(t, "generate token", err)

	return generated.Hash
}

func TestTokenStore_GetByHash_ReturnsToken(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	tokenHash := newTokenHash(t)

	expiresAt := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	created, err := NewAPITokenRepository(db).Create(ctx, company.ID, tokenHash, "sbs_test", &expiresAt)
	mustNoError(t, "Create()", err)

	tests := []struct {
		args []byte
		name string
		want struct {
			company domain.CompanyID
			err     error
		}
	}{
		{
			name: "Returns the stored token.",
			args: tokenHash,
			want: struct {
				company domain.CompanyID
				err     error
			}{company: company.ID},
		},
		{
			name: "Reports an unknown token as not found.",
			args: auth.Hash("sbs_unknown"),
			want: struct {
				company domain.CompanyID
				err     error
			}{err: auth.ErrNotFound},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := NewTokenStore(db).GetByHash(ctx, tt.args)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("GetByHash() error = %v, want %v", err, tt.want.err)
			}
			if res.CompanyID != tt.want.company {
				t.Errorf("GetByHash() company = %s, want %s", res.CompanyID, tt.want.company)
			}
		})
	}

	mustNoError(t, "Revoke()", NewAPITokenRepository(db).Revoke(ctx, created.ID))

	revoked, err := NewTokenStore(db).GetByHash(ctx, tokenHash)
	mustNoError(t, "GetByHash()", err)
	if revoked.RevokedAt == nil {
		t.Error("GetByHash() revoked = nil, want a time")
	}
}

func TestAPITokenRepository_AdminRole_ManagesTokens(t *testing.T) {
	t.Parallel()

	owner := testDB(t)
	admin := adminDB(t)
	ctx := context.Background()
	company := newCompany(t, owner)
	tokenHash := newTokenHash(t)

	tests := []struct {
		name string
		want struct {
			prefix  string
			revoked bool
		}
	}{
		{
			name: "Creates and revokes a token.",
			want: struct {
				prefix  string
				revoked bool
			}{prefix: "sbs_admin", revoked: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := NewAPITokenRepository(admin)
			created, err := repo.Create(ctx, company.ID, tokenHash, tt.want.prefix, nil)
			mustNoError(t, "Create()", err)
			mustEqual(t, "Create() prefix", created.Prefix, tt.want.prefix)

			mustNoError(t, "Revoke()", repo.Revoke(ctx, created.ID))

			res, err := NewTokenStore(admin).GetByHash(ctx, tokenHash)
			mustNoError(t, "GetByHash()", err)
			mustEqual(t, "GetByHash() revoked", res.RevokedAt != nil, tt.want.revoked)
		})
	}
}

func TestAPITokenRepository_ServiceRole_CannotWrite(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	tokenHash := newTokenHash(t)
	created, err := NewAPITokenRepository(db).Create(ctx, company.ID, tokenHash, "sbs_test", nil)
	mustNoError(t, "Create()", err)

	tests := []struct {
		args serviceRoleStatement
		name string
		want string
	}{
		{
			name: "Rejects a token insert.",
			args: serviceRoleStatement{
				params:    []any{company.ID.String(), newTokenHash(t), "sbs_other"},
				statement: `INSERT INTO api_tokens (company_id, token_hash, prefix) VALUES ($1, $2, $3)`,
			},
			want: "42501",
		},
		{
			name: "Rejects a token revoke.",
			args: serviceRoleStatement{
				params:    []any{created.ID},
				statement: `UPDATE api_tokens SET revoked_at = now() WHERE id = $1`,
			},
			want: "42501",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := asServiceRole(t, db, func(ctx context.Context, tx *sqlx.Tx) error {
				_, err := tx.ExecContext(ctx, tt.args.statement, tt.args.params...)
				return err
			})
			mustPostgresErrorCode(t, "write API token", err, tt.want)
		})
	}
}

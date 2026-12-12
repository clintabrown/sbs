package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/clintabrown/sbs/internal/domain"
)

// APITokenRepository stores bearer tokens.
type APITokenRepository struct {
	db Querier
}

// NewAPITokenRepository creates an API token repository.
func NewAPITokenRepository(db Querier) APITokenRepository {
	return APITokenRepository{db: db}
}

// APIToken is a stored bearer token. Only the hash of the token is stored.
type APIToken struct {
	CompanyID domain.CompanyID
	ExpiresAt *time.Time
	ID        string
	Prefix    string
	RevokedAt *time.Time
}

// apiTokenRow is the stored form of an API token.
type apiTokenRow struct {
	CompanyID string     `db:"company_id"`
	ExpiresAt *time.Time `db:"expires_at"`
	ID        string     `db:"id"`
	Prefix    string     `db:"prefix"`
	RevokedAt *time.Time `db:"revoked_at"`
}

// token returns the API token for the row.
func (r apiTokenRow) token() APIToken {
	return APIToken{
		CompanyID: domain.CompanyID(r.CompanyID),
		ExpiresAt: r.ExpiresAt,
		ID:        r.ID,
		Prefix:    r.Prefix,
		RevokedAt: r.RevokedAt,
	}
}

// Create stores a new API token and returns it.
func (r APITokenRepository) Create(ctx context.Context, companyID domain.CompanyID, tokenHash []byte, prefix string, expiresAt *time.Time) (APIToken, error) {
	var row apiTokenRow
	err := r.db.GetContext(ctx, &row,
		`INSERT INTO api_tokens (company_id, token_hash, prefix, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING company_id, expires_at, id, prefix, revoked_at`,
		companyID.String(),
		tokenHash,
		prefix,
		expiresAt,
	)
	if err != nil {
		return APIToken{}, fmt.Errorf("create API token for company %s: %w", companyID, err)
	}

	return row.token(), nil
}

// GetByHash returns the API token with the token hash.
func (r APITokenRepository) GetByHash(ctx context.Context, tokenHash []byte) (APIToken, error) {
	var row apiTokenRow
	err := r.db.GetContext(ctx, &row,
		`SELECT company_id, expires_at, id, prefix, revoked_at
		FROM api_tokens
		WHERE token_hash = $1`,
		tokenHash,
	)
	if err != nil {
		return APIToken{}, queryError(err, "get API token by hash")
	}

	return row.token(), nil
}

// Revoke marks an API token as revoked.
func (r APITokenRepository) Revoke(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE api_tokens
		SET revoked_at = now()
		WHERE id = $1 AND revoked_at IS NULL`,
		id,
	)
	if err != nil {
		return fmt.Errorf("revoke API token %s: %w", id, err)
	}

	return requireChanged(result, fmt.Sprintf("revoke API token %s", id))
}

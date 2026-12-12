package postgres

import (
	"context"
	"fmt"

	"github.com/clintabrown/sbs/internal/domain"
)

// IdempotencyRepository stores the first result of an upload request.
type IdempotencyRepository struct {
	db Querier
}

// NewIdempotencyRepository creates an Idempotency key repository.
func NewIdempotencyRepository(db Querier) IdempotencyRepository {
	return IdempotencyRepository{db: db}
}

// IdempotencyKey is a stored upload result.
type IdempotencyKey struct {
	RequestHash    []byte
	ResponseBody   []byte
	ResponseStatus *int
	TransferFileID *string
}

// idempotencyKeyRow is the stored form of an Idempotency key.
type idempotencyKeyRow struct {
	RequestHash    []byte  `db:"request_hash"`
	ResponseBody   []byte  `db:"response_body"`
	ResponseStatus *int    `db:"response_status"`
	TransferFileID *string `db:"transfer_file_id"`
}

// key returns the Idempotency key for the row.
func (r idempotencyKeyRow) key() IdempotencyKey {
	return IdempotencyKey(r)
}

// Create reserves an Idempotency key for a request.
// It returns ErrStateConflict when the key exists.
func (r IdempotencyRepository) Create(ctx context.Context, companyID domain.CompanyID, key string, requestHash []byte) error {
	result, err := r.db.ExecContext(ctx,
		`INSERT INTO idempotency_keys (company_id, idempotency_key, request_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING`,
		companyID.String(),
		key,
		requestHash,
	)
	if err != nil {
		return fmt.Errorf("create idempotency key %q: %w", key, err)
	}

	return requireChanged(result, fmt.Sprintf("create idempotency key %q", key))
}

// Get returns the Idempotency key of a Company.
func (r IdempotencyRepository) Get(ctx context.Context, companyID domain.CompanyID, key string) (IdempotencyKey, error) {
	var row idempotencyKeyRow
	err := r.db.GetContext(ctx, &row,
		`SELECT request_hash, response_body, response_status, transfer_file_id
		FROM idempotency_keys
		WHERE company_id = $1 AND idempotency_key = $2`,
		companyID.String(),
		key,
	)
	if err != nil {
		return IdempotencyKey{}, queryError(err, fmt.Sprintf("get idempotency key %q", key))
	}

	return row.key(), nil
}

// SaveResponse stores the response of the first request with the key.
func (r IdempotencyRepository) SaveResponse(ctx context.Context, companyID domain.CompanyID, key string, status int, body []byte, transferFileID *string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE idempotency_keys
		SET response_status = $3, response_body = $4::jsonb, transfer_file_id = $5, updated_at = now()
		WHERE company_id = $1 AND idempotency_key = $2`,
		companyID.String(),
		key,
		status,
		string(body),
		transferFileID,
	)
	if err != nil {
		return fmt.Errorf("save response of idempotency key %q: %w", key, err)
	}

	return requireOneRow(result, fmt.Sprintf("save response of idempotency key %q", key))
}

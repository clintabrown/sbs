package postgres

import (
	"context"
	"fmt"

	"github.com/clintabrown/sbs/internal/domain"
)

// BookTransferRepository stores Book transfers.
type BookTransferRepository struct {
	db Querier
}

// NewBookTransferRepository creates a Book transfer repository.
func NewBookTransferRepository(db Querier) BookTransferRepository {
	return BookTransferRepository{db: db}
}

// Create stores a Book transfer and returns its identifier.
// The sending Account must belong to the Company.
func (r BookTransferRepository) Create(ctx context.Context, companyID domain.CompanyID, transfer domain.BookTransfer) (domain.BookTransferID, error) {
	if err := transfer.Validate(); err != nil {
		return "", fmt.Errorf("create book transfer: %w", err)
	}

	var id string
	err := r.db.GetContext(ctx, &id,
		`INSERT INTO book_transfers (company_id, from_account_id, to_account_id, amount_cents)
		SELECT $1, sender.id, receiver.id, $2
		FROM accounts sender
		JOIN accounts receiver ON receiver.account_number = $4
		WHERE sender.account_number = $3
		RETURNING id`,
		companyID.String(),
		transfer.Amount().Cents(),
		transfer.From().String(),
		transfer.To().String(),
	)
	if err != nil {
		return "", queryError(err, fmt.Sprintf("create book transfer from %s to %s", transfer.From(), transfer.To()))
	}

	return domain.BookTransferID(id), nil
}

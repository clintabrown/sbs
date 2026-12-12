package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/clintabrown/sbs/internal/domain"
)

// LedgerEntryRepository stores Ledger entries.
type LedgerEntryRepository struct {
	db Querier
}

// NewLedgerEntryRepository creates a Ledger entry repository.
func NewLedgerEntryRepository(db Querier) LedgerEntryRepository {
	return LedgerEntryRepository{db: db}
}

// ledgerEntryRow is the stored form of a Ledger entry with its Account number.
type ledgerEntryRow struct {
	AccountNumber   string         `db:"account_number"`
	AmountCents     int64          `db:"amount_cents"`
	BookTransferID  sql.NullString `db:"book_transfer_id"`
	Side            string         `db:"side"`
	TransactionType string         `db:"transaction_type"`
}

// entry returns the domain Ledger entry for the row.
func (r ledgerEntryRow) entry() (domain.LedgerEntry, error) {
	if domain.TransactionType(r.TransactionType).IsOpeningBalance() {
		return domain.NewOpeningBalanceEntry(
			domain.AccountNumber(r.AccountNumber),
			domain.Money(r.AmountCents),
		)
	}

	entry, err := domain.NewLedgerEntry(
		domain.AccountNumber(r.AccountNumber),
		domain.Money(r.AmountCents),
		domain.BookTransferID(r.BookTransferID.String),
		domain.Side(r.Side),
	)
	if err != nil {
		return domain.LedgerEntry{}, fmt.Errorf("map ledger entry of account %s: %w", r.AccountNumber, err)
	}

	return entry, nil
}

// CreateMany stores the Ledger entries of one Book transfer.
// The caller runs it in the same transaction as the Book transfer and the balance updates.
func (r LedgerEntryRepository) CreateMany(ctx context.Context, bookTransferID domain.BookTransferID, entries []domain.LedgerEntry) error {
	if err := bookTransferID.Validate(); err != nil {
		return fmt.Errorf("create ledger entries: %w", err)
	}

	for _, entry := range entries {
		if err := r.create(ctx, bookTransferID, entry); err != nil {
			return err
		}
	}

	return nil
}

// ListByAccountNumber returns the Ledger entries of an Account in insertion order.
func (r LedgerEntryRepository) ListByAccountNumber(ctx context.Context, number domain.AccountNumber) ([]domain.LedgerEntry, error) {
	var rows []ledgerEntryRow
	err := r.db.SelectContext(ctx, &rows,
		`SELECT account.account_number, entry.amount_cents, entry.book_transfer_id,
			entry.side, entry.transaction_type
		FROM ledger_entries entry
		JOIN accounts account ON account.id = entry.account_id
		WHERE account.account_number = $1
		ORDER BY entry.id`,
		number.String(),
	)
	if err != nil {
		return nil, fmt.Errorf("list ledger entries of account %s: %w", number, err)
	}

	entries := make([]domain.LedgerEntry, 0, len(rows))
	for _, row := range rows {
		entry, err := row.entry()
		if err != nil {
			return nil, err
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

// SumByAccountNumber returns the balance that the Ledger entries give for an Account.
// A debit subtracts and a credit adds.
func (r LedgerEntryRepository) SumByAccountNumber(ctx context.Context, number domain.AccountNumber) (domain.Money, error) {
	var sum int64
	err := r.db.GetContext(ctx, &sum,
		`SELECT coalesce(sum(CASE entry.side WHEN 'credit' THEN entry.amount_cents ELSE -entry.amount_cents END), 0)
		FROM ledger_entries entry
		JOIN accounts account ON account.id = entry.account_id
		WHERE account.account_number = $1`,
		number.String(),
	)
	if err != nil {
		return 0, fmt.Errorf("sum ledger entries of account %s: %w", number, err)
	}

	return domain.Money(sum), nil
}

// create stores one Ledger entry.
func (r LedgerEntryRepository) create(ctx context.Context, bookTransferID domain.BookTransferID, entry domain.LedgerEntry) error {
	if err := entry.Validate(); err != nil {
		return fmt.Errorf("create ledger entry: %w", err)
	}

	result, err := r.db.ExecContext(ctx,
		`INSERT INTO ledger_entries (transaction_type, book_transfer_id, account_id, side, amount_cents)
		SELECT $1, $2, account.id, $3, $4
		FROM accounts account
		WHERE account.account_number = $5`,
		string(entry.TransactionType()),
		bookTransferID.String(),
		string(entry.Side()),
		entry.Amount().Cents(),
		entry.AccountNumber().String(),
	)
	if err != nil {
		return fmt.Errorf("create ledger entry of account %s: %w", entry.AccountNumber(), err)
	}

	return requireOneRow(result, fmt.Sprintf("create ledger entry of account %s", entry.AccountNumber()))
}

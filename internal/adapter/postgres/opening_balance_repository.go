package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/clintabrown/sbs/internal/domain"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// uniqueViolation is the PostgreSQL code for a duplicate key.
const uniqueViolation = "23505"

// OpeningBalanceRepository loads Opening balances into Accounts.
type OpeningBalanceRepository struct {
	db *sqlx.DB
}

// NewOpeningBalanceRepository creates an Opening balance repository.
func NewOpeningBalanceRepository(db *sqlx.DB) OpeningBalanceRepository {
	return OpeningBalanceRepository{db: db}
}

// Load stores every Opening balance as an active Account of the Company in one transaction.
// It returns domain.ErrAccountExists when an account number is already loaded.
func (r OpeningBalanceRepository) Load(ctx context.Context, companyID domain.CompanyID, balances []domain.OpeningBalance) error {
	if len(balances) == 0 {
		return fmt.Errorf("load opening balances: no rows: %w", ErrInvalidArgument)
	}

	return WithTx(ctx, r.db, func(tx *sqlx.Tx) error {
		return insertOpeningBalances(ctx, tx, companyID, balances)
	})
}

// insertOpeningBalances stores the Opening balances and their Ledger entries in the transaction.
func insertOpeningBalances(ctx context.Context, tx *sqlx.Tx, companyID domain.CompanyID, balances []domain.OpeningBalance) error {
	accountStatement, err := tx.PreparexContext(ctx,
		`INSERT INTO accounts (company_id, account_number, balance_cents, status)
		VALUES ($1, $2, $3, $4)
		RETURNING id`,
	)
	if err != nil {
		return fmt.Errorf("prepare opening balance account insert: %w", err)
	}
	defer func() { _ = accountStatement.Close() }()

	entryStatement, err := tx.PreparexContext(ctx,
		`INSERT INTO ledger_entries (transaction_type, account_id, side, amount_cents)
		VALUES ($1, $2, $3, $4)`,
	)
	if err != nil {
		return fmt.Errorf("prepare opening balance entry insert: %w", err)
	}
	defer func() { _ = entryStatement.Close() }()

	for _, balance := range balances {
		if err := insertOpeningBalance(ctx, accountStatement, entryStatement, companyID, balance); err != nil {
			return err
		}
	}

	return nil
}

// insertOpeningBalance stores one Account and its Opening balance Ledger entry.
func insertOpeningBalance(ctx context.Context, accountStatement, entryStatement *sqlx.Stmt, companyID domain.CompanyID, balance domain.OpeningBalance) error {
	account, err := domain.OpenAccount(companyID, balance.AccountNumber(), balance.Amount())
	if err != nil {
		return fmt.Errorf("open account %s: %w", balance.AccountNumber(), err)
	}

	var accountID string
	err = accountStatement.QueryRowxContext(ctx,
		account.CompanyID().String(),
		account.Number().String(),
		account.Balance().Cents(),
		string(account.Status()),
	).Scan(&accountID)
	if err != nil {
		return insertAccountError(balance.AccountNumber(), err)
	}

	entry, err := balance.LedgerEntry()
	if err != nil {
		return fmt.Errorf("opening balance entry of account %s: %w", balance.AccountNumber(), err)
	}

	_, err = entryStatement.ExecContext(ctx,
		string(entry.TransactionType()),
		accountID,
		string(entry.Side()),
		entry.Amount().Cents(),
	)
	if err != nil {
		return fmt.Errorf("create opening balance entry of account %s: %w", balance.AccountNumber(), err)
	}

	return nil
}

// insertAccountError reports a duplicate account number as domain.ErrAccountExists.
func insertAccountError(number domain.AccountNumber, err error) error {
	var postgresError *pq.Error
	if errors.As(err, &postgresError) && string(postgresError.Code) == uniqueViolation {
		return fmt.Errorf("create account %s: %w", number, domain.ErrAccountExists)
	}

	return fmt.Errorf("create account %s: %w", number, err)
}

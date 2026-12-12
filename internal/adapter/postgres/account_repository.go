package postgres

import (
	"context"
	"fmt"

	"github.com/clintabrown/sbs/internal/domain"
)

// AccountRepository stores Accounts.
type AccountRepository struct {
	db Querier
}

// NewAccountRepository creates an Account repository.
func NewAccountRepository(db Querier) AccountRepository {
	return AccountRepository{db: db}
}

// accountRow is the stored form of an Account.
type accountRow struct {
	AccountNumber string `db:"account_number"`
	BalanceCents  int64  `db:"balance_cents"`
	CompanyID     string `db:"company_id"`
	Status        string `db:"status"`
}

// account returns the domain Account for the row.
func (r accountRow) account() (domain.Account, error) {
	account, err := domain.NewAccount(
		domain.CompanyID(r.CompanyID),
		domain.AccountNumber(r.AccountNumber),
		domain.AccountStatus(r.Status),
		domain.Money(r.BalanceCents),
	)
	if err != nil {
		return domain.Account{}, fmt.Errorf("map account %s: %w", r.AccountNumber, err)
	}

	return account, nil
}

// Create stores a new Account.
func (r AccountRepository) Create(ctx context.Context, account domain.Account) error {
	if err := account.Validate(); err != nil {
		return fmt.Errorf("create account: %w", err)
	}

	_, err := r.db.ExecContext(ctx,
		`INSERT INTO accounts (company_id, account_number, balance_cents, status)
		VALUES ($1, $2, $3, $4)`,
		account.CompanyID().String(),
		account.Number().String(),
		account.Balance().Cents(),
		string(account.Status()),
	)
	if err != nil {
		return fmt.Errorf("create account %s: %w", account.Number(), err)
	}

	return nil
}

// GetByNumber returns the Account with the account number.
func (r AccountRepository) GetByNumber(ctx context.Context, number domain.AccountNumber) (domain.Account, error) {
	return r.get(ctx, fmt.Sprintf("get account %s", number),
		`SELECT account_number, balance_cents, company_id, status
		FROM accounts
		WHERE account_number = $1`,
		number.String(),
	)
}

// GetForCompany returns the Account of the Company with the account number.
// It does not reveal an Account of another Company.
func (r AccountRepository) GetForCompany(ctx context.Context, companyID domain.CompanyID, number domain.AccountNumber) (domain.Account, error) {
	return r.get(ctx, fmt.Sprintf("get account %s for company %s", number, companyID),
		`SELECT account_number, balance_cents, company_id, status
		FROM accounts
		WHERE company_id = $1 AND account_number = $2`,
		companyID.String(),
		number.String(),
	)
}

// ListByCompany returns one page of the Accounts of a Company.
// It orders the Accounts by account number and starts after the cursor when the cursor is not empty.
func (r AccountRepository) ListByCompany(ctx context.Context, companyID domain.CompanyID, limit int, after domain.AccountNumber) ([]domain.Account, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("list accounts: limit %d: %w", limit, ErrInvalidArgument)
	}

	var rows []accountRow
	err := r.db.SelectContext(ctx, &rows,
		`SELECT account_number, balance_cents, company_id, status
		FROM accounts
		WHERE company_id = $1 AND ($2 = '' OR account_number > $2)
		ORDER BY account_number
		LIMIT $3`,
		companyID.String(),
		after.String(),
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list accounts of company %s: %w", companyID, err)
	}

	return toAccounts(rows)
}

// LockByNumber returns the Account with the account number and locks its row until the transaction ends.
func (r AccountRepository) LockByNumber(ctx context.Context, number domain.AccountNumber) (domain.Account, error) {
	return r.get(ctx, fmt.Sprintf("lock account %s", number),
		`SELECT account_number, balance_cents, company_id, status
		FROM accounts
		WHERE account_number = $1
		FOR UPDATE`,
		number.String(),
	)
}

// LockForCompany returns the Account of the Company with the account number and locks its row until the transaction ends.
func (r AccountRepository) LockForCompany(ctx context.Context, companyID domain.CompanyID, number domain.AccountNumber) (domain.Account, error) {
	return r.get(ctx, fmt.Sprintf("lock account %s for company %s", number, companyID),
		`SELECT account_number, balance_cents, company_id, status
		FROM accounts
		WHERE company_id = $1 AND account_number = $2
		FOR UPDATE`,
		companyID.String(),
		number.String(),
	)
}

// UpdateBalance stores the balance of the Account.
func (r AccountRepository) UpdateBalance(ctx context.Context, account domain.Account) error {
	if err := account.Validate(); err != nil {
		return fmt.Errorf("update account balance: %w", err)
	}

	result, err := r.db.ExecContext(ctx,
		`UPDATE accounts
		SET balance_cents = $1, updated_at = now()
		WHERE account_number = $2`,
		account.Balance().Cents(),
		account.Number().String(),
	)
	if err != nil {
		return fmt.Errorf("update balance of account %s: %w", account.Number(), err)
	}

	return requireOneRow(result, fmt.Sprintf("update balance of account %s", account.Number()))
}

// get runs a query that returns one Account row.
func (r AccountRepository) get(ctx context.Context, message, query string, args ...any) (domain.Account, error) {
	var row accountRow
	if err := r.db.GetContext(ctx, &row, query, args...); err != nil {
		return domain.Account{}, queryError(err, message)
	}

	return row.account()
}

// toAccounts maps Account rows to domain Accounts.
func toAccounts(rows []accountRow) ([]domain.Account, error) {
	accounts := make([]domain.Account, 0, len(rows))
	for _, row := range rows {
		account, err := row.account()
		if err != nil {
			return nil, err
		}

		accounts = append(accounts, account)
	}

	return accounts, nil
}

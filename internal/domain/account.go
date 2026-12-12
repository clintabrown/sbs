package domain

import (
	"fmt"
	"math"
)

// AccountStatus is the state of an Account.
type AccountStatus string

const (
	// AccountStatusActive reports an account that can take part in a book transfer.
	AccountStatusActive AccountStatus = "active"
	// AccountStatusClosed reports an account that cannot take part in a book transfer.
	AccountStatusClosed AccountStatus = "closed"
)

// IsActive reports whether the account can take part in a book transfer.
func (s AccountStatus) IsActive() bool {
	return s == AccountStatusActive
}

// Validate returns an error when the status is not active or closed.
func (s AccountStatus) Validate() error {
	switch s {
	case AccountStatusActive, AccountStatusClosed:
		return nil
	default:
		return fmt.Errorf("account status %q: %w", s, ErrInvalidAccountStatus)
	}
}

// Account is one store of money, identified by a 16 digit account number.
type Account struct {
	balance   Money
	companyID CompanyID
	number    AccountNumber
	status    AccountStatus
}

// Balance returns the stored balance of the account.
func (a Account) Balance() Money {
	return a.balance
}

// CompanyID returns the identifier of the company that owns the account.
func (a Account) CompanyID() CompanyID {
	return a.companyID
}

// Number returns the account number.
func (a Account) Number() AccountNumber {
	return a.number
}

// Status returns the status of the account.
func (a Account) Status() AccountStatus {
	return a.status
}

// NewAccount returns an Account with the given company, number, status and balance.
// It rejects an invalid company ID, an invalid account number, an invalid status or a negative balance.
func NewAccount(companyID CompanyID, number AccountNumber, status AccountStatus, balance Money) (Account, error) {
	account := Account{
		balance:   balance,
		companyID: companyID,
		number:    number,
		status:    status,
	}

	if err := account.Validate(); err != nil {
		return Account{}, err
	}

	return account, nil
}

// OpenAccount returns an active Account with the given company, number and opening balance.
// It rejects an invalid company ID, an invalid account number or a negative opening balance.
func OpenAccount(companyID CompanyID, number AccountNumber, openingBalance Money) (Account, error) {
	return NewAccount(companyID, number, AccountStatusActive, openingBalance)
}

// BelongsTo reports whether the account belongs to the company.
func (a Account) BelongsTo(companyID CompanyID) bool {
	return a.companyID == companyID
}

// Credit adds amount to the account balance.
// It rejects a non-positive amount, an inactive account and an amount that overflows the balance.
func (a *Account) Credit(amount Money) error {
	if err := amount.ValidatePositive(); err != nil {
		return err
	}

	if !a.status.IsActive() {
		return fmt.Errorf("account cannot be credited: %w", ErrAccountNotActive)
	}

	if a.balance > Money(math.MaxInt64)-amount {
		return fmt.Errorf("balance %d cents plus credit %d cents overflows: %w", a.balance, amount, ErrBalanceOverflow)
	}

	a.balance += amount

	return nil
}

// Debit subtracts amount from the account balance.
// It rejects a non-positive amount, an inactive account and an amount above the balance.
func (a *Account) Debit(amount Money) error {
	if err := amount.ValidatePositive(); err != nil {
		return err
	}

	if !a.status.IsActive() {
		return fmt.Errorf("account cannot be debited: %w", ErrAccountNotActive)
	}

	if amount > a.balance {
		return fmt.Errorf("balance %d cents is below debit %d cents: %w", a.balance, amount, ErrInsufficientFunds)
	}

	a.balance -= amount

	return nil
}

// Validate returns an error when the account is not well formed.
// It checks the company ID, the account number, the status and the balance.
func (a Account) Validate() error {
	if err := a.companyID.Validate(); err != nil {
		return err
	}

	if err := a.number.Validate(); err != nil {
		return err
	}

	if err := a.status.Validate(); err != nil {
		return err
	}

	if a.balance < 0 {
		return fmt.Errorf("balance %d cents: %w", a.balance, ErrNegativeBalance)
	}

	return nil
}

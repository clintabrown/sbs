package domain

import "fmt"

// OpeningBalance is the amount of money in an Account when it is first loaded.
type OpeningBalance struct {
	accountNumber AccountNumber
	amount        Money
}

// AccountNumber returns the account number.
func (b OpeningBalance) AccountNumber() AccountNumber {
	return b.accountNumber
}

// Amount returns the amount of the opening balance.
func (b OpeningBalance) Amount() Money {
	return b.amount
}

// NewOpeningBalance returns an Opening balance for an account number and an amount.
// It rejects an invalid account number or a negative amount.
func NewOpeningBalance(accountNumber AccountNumber, amount Money) (OpeningBalance, error) {
	balance := OpeningBalance{accountNumber: accountNumber, amount: amount}
	if err := balance.Validate(); err != nil {
		return OpeningBalance{}, err
	}

	return balance, nil
}

// ParseOpeningBalance returns the OpeningBalance for an account number and an amount.
// It rejects an invalid account number, an invalid amount or a negative amount.
func ParseOpeningBalance(accountRaw, amountRaw string) (OpeningBalance, error) {
	number, err := ParseAccountNumber(accountRaw)
	if err != nil {
		return OpeningBalance{}, err
	}

	amount, err := ParseMoney(amountRaw)
	if err != nil {
		return OpeningBalance{}, err
	}

	return NewOpeningBalance(number, amount)
}

// LedgerEntry returns the credit Ledger entry that records the Opening balance.
func (b OpeningBalance) LedgerEntry() (LedgerEntry, error) {
	return NewOpeningBalanceEntry(b.accountNumber, b.amount)
}

// Validate returns an error when the account number is invalid or the amount is negative.
func (b OpeningBalance) Validate() error {
	if err := b.accountNumber.Validate(); err != nil {
		return err
	}

	if b.amount < 0 {
		return fmt.Errorf("opening balance %d cents: %w", b.amount, ErrNegativeBalance)
	}

	return nil
}

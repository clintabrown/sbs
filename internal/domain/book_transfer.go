package domain

import (
	"fmt"
	"strings"
)

// BookTransferID is the identifier of the BookTransfer that made a LedgerEntry.
type BookTransferID string

// ApplyResult is the outcome of applying a BookTransfer.
type ApplyResult struct {
	Entries []LedgerEntry
	From    Account
	To      Account
}

// BookTransfer is one instruction to move money from one Account to another.
type BookTransfer struct {
	amount Money
	from   AccountNumber
	to     AccountNumber
}

// Amount returns the amount of the transfer.
func (t BookTransfer) Amount() Money {
	return t.amount
}

// From returns the sending account number.
func (t BookTransfer) From() AccountNumber {
	return t.from
}

// To returns the receiving account number.
func (t BookTransfer) To() AccountNumber {
	return t.to
}

// String returns the book transfer ID as text.
func (id BookTransferID) String() string {
	return string(id)
}

// Validate returns an error when the book transfer ID is empty.
func (id BookTransferID) Validate() error {
	if strings.TrimSpace(id.String()) == "" {
		return fmt.Errorf("book transfer ID %q: %w", id, ErrInvalidBookTransferID)
	}

	return nil
}

// Apply moves the transfer amount from the sending account to the receiving account.
// It checks that both accounts match the transfer and are active, then returns the two
// ledger entries and the updated accounts. It changes nothing when it returns an error.
func (t BookTransfer) Apply(id BookTransferID, from, to Account) (ApplyResult, error) {
	if err := t.Validate(); err != nil {
		return ApplyResult{}, err
	}

	debited, credited, err := t.applyToAccounts(from, to)
	if err != nil {
		return ApplyResult{}, err
	}

	entries, err := t.ledgerEntries(id)
	if err != nil {
		return ApplyResult{}, err
	}

	return ApplyResult{Entries: entries, From: debited, To: credited}, nil
}

// CheckAgainst returns an error when the accounts cannot take part in the transfer.
// It checks the transfer, that the accounts match it and are active, and that the
// sending account covers the amount. It changes nothing.
func (t BookTransfer) CheckAgainst(from, to Account) error {
	if err := t.Validate(); err != nil {
		return err
	}

	_, _, err := t.applyToAccounts(from, to)

	return err
}

// NewBookTransfer returns a Book transfer for a sending account, a receiving account and an amount.
// It rejects an invalid account number, a non-positive amount or a transfer between one account and itself.
func NewBookTransfer(from, to AccountNumber, amount Money) (BookTransfer, error) {
	transfer := BookTransfer{amount: amount, from: from, to: to}
	if err := transfer.Validate(); err != nil {
		return BookTransfer{}, err
	}

	return transfer, nil
}

// ParseBookTransfer returns the Book transfer for a sending account, a receiving account
// and an amount. It rejects an invalid account number, an invalid amount, an amount outside
// the inclusive range or a transfer between one account and itself.
func ParseBookTransfer(fromRaw, toRaw, amountRaw string, minimum, maximum Money) (BookTransfer, error) {
	from, err := ParseAccountNumber(fromRaw)
	if err != nil {
		return BookTransfer{}, err
	}

	to, err := ParseAccountNumber(toRaw)
	if err != nil {
		return BookTransfer{}, err
	}

	amount, err := ParseMoney(amountRaw)
	if err != nil {
		return BookTransfer{}, err
	}

	transfer, err := NewBookTransfer(from, to, amount)
	if err != nil {
		return BookTransfer{}, err
	}

	if err := amount.ValidateRange(minimum, maximum); err != nil {
		return BookTransfer{}, err
	}

	return transfer, nil
}

// LedgerEntries returns the two ledger entries that record the transfer.
// It returns the debit entry for the sending account first, then the credit entry for the receiving account.
func (t BookTransfer) LedgerEntries(id BookTransferID) ([]LedgerEntry, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}

	return t.ledgerEntries(id)
}

// Validate returns an error when the transfer is not well formed.
// It checks both account numbers, that the accounts differ and that the amount is positive.
func (t BookTransfer) Validate() error {
	if err := t.from.Validate(); err != nil {
		return err
	}

	if err := t.to.Validate(); err != nil {
		return err
	}

	if t.from == t.to {
		return fmt.Errorf("from and to account %q: %w", t.from, ErrSameAccount)
	}

	return t.amount.ValidatePositive()
}

// ledgerEntries returns the two ledger entries.
// The caller must validate the transfer first.
func (t BookTransfer) ledgerEntries(id BookTransferID) ([]LedgerEntry, error) {
	if err := id.Validate(); err != nil {
		return nil, err
	}

	debit := LedgerEntry{
		accountNumber:   t.from,
		amount:          t.amount,
		bookTransferID:  id,
		side:            SideDebit,
		transactionType: TransactionTypeBookTransfer,
	}

	credit := LedgerEntry{
		accountNumber:   t.to,
		amount:          t.amount,
		bookTransferID:  id,
		side:            SideCredit,
		transactionType: TransactionTypeBookTransfer,
	}

	return []LedgerEntry{debit, credit}, nil
}

// applyToAccounts checks the accounts and returns them with the transfer applied.
func (t BookTransfer) applyToAccounts(from, to Account) (Account, Account, error) {
	if err := t.validateAccounts(from, to); err != nil {
		return Account{}, Account{}, err
	}

	debited := from
	if err := debited.Debit(t.amount); err != nil {
		return Account{}, Account{}, fmt.Errorf("sending account %q: %w", debited.number, err)
	}

	credited := to
	if err := credited.Credit(t.amount); err != nil {
		return Account{}, Account{}, fmt.Errorf("receiving account %q: %w", credited.number, err)
	}

	return debited, credited, nil
}

// validateAccounts checks that the accounts match the transfer and are active.
func (t BookTransfer) validateAccounts(from, to Account) error {
	if from.number != t.from {
		return fmt.Errorf("sending account %q: %w", from.number, ErrAccountMismatch)
	}

	if to.number != t.to {
		return fmt.Errorf("receiving account %q: %w", to.number, ErrAccountMismatch)
	}

	if !from.status.IsActive() {
		return fmt.Errorf("sending account %q: %w", from.number, ErrSourceAccountInactive)
	}

	if !to.status.IsActive() {
		return fmt.Errorf("receiving account %q: %w", to.number, ErrDestinationAccountInactive)
	}

	return nil
}

package domain

import "fmt"

// Side is the classification of a LedgerEntry. It is a debit or a credit.
type Side string

const (
	// SideDebit reports a debit that subtracts money from an Account.
	SideDebit Side = "debit"
	// SideCredit reports a credit that adds money to an Account.
	SideCredit Side = "credit"
)

// IsCredit reports whether the side is a credit.
func (s Side) IsCredit() bool {
	return s == SideCredit
}

// IsDebit reports whether the side is a debit.
func (s Side) IsDebit() bool {
	return s == SideDebit
}

// Validate returns an error when the side is not a debit or a credit.
func (s Side) Validate() error {
	switch s {
	case SideDebit, SideCredit:
		return nil
	default:
		return fmt.Errorf("side %q: %w", s, ErrInvalidSide)
	}
}

// TransactionType is the kind of event that made a LedgerEntry.
type TransactionType string

const (
	// TransactionTypeBookTransfer reports an entry made by a Book transfer.
	TransactionTypeBookTransfer TransactionType = "book_transfer"
	// TransactionTypeOpeningBalance reports an entry made by an Opening balance.
	TransactionTypeOpeningBalance TransactionType = "opening_balance"
)

// IsOpeningBalance reports whether the transaction type is an Opening balance.
func (t TransactionType) IsOpeningBalance() bool {
	return t == TransactionTypeOpeningBalance
}

// Validate returns an error when the transaction type is not a Book transfer or an Opening balance.
func (t TransactionType) Validate() error {
	switch t {
	case TransactionTypeBookTransfer, TransactionTypeOpeningBalance:
		return nil
	default:
		return fmt.Errorf("transaction type %q: %w", t, ErrInvalidTransactionType)
	}
}

// LedgerEntry is one immutable debit or credit on an Account.
// Every BookTransfer is recorded as two LedgerEntries.
// Every OpeningBalance is recorded as one credit LedgerEntry.
type LedgerEntry struct {
	accountNumber   AccountNumber
	amount          Money
	bookTransferID  BookTransferID
	side            Side
	transactionType TransactionType
}

// NewLedgerEntry returns a validated LedgerEntry made by a Book transfer.
func NewLedgerEntry(accountNumber AccountNumber, amount Money, bookTransferID BookTransferID, side Side) (LedgerEntry, error) {
	entry := LedgerEntry{
		accountNumber:   accountNumber,
		amount:          amount,
		bookTransferID:  bookTransferID,
		side:            side,
		transactionType: TransactionTypeBookTransfer,
	}

	if err := entry.Validate(); err != nil {
		return LedgerEntry{}, err
	}

	return entry, nil
}

// NewOpeningBalanceEntry returns a validated credit LedgerEntry made by an Opening balance.
// An Opening balance entry has no Book transfer and accepts a zero amount.
func NewOpeningBalanceEntry(accountNumber AccountNumber, amount Money) (LedgerEntry, error) {
	entry := LedgerEntry{
		accountNumber:   accountNumber,
		amount:          amount,
		side:            SideCredit,
		transactionType: TransactionTypeOpeningBalance,
	}

	if err := entry.Validate(); err != nil {
		return LedgerEntry{}, err
	}

	return entry, nil
}

// AccountNumber returns the account number of the entry.
func (e LedgerEntry) AccountNumber() AccountNumber {
	return e.accountNumber
}

// Amount returns the amount of the entry.
func (e LedgerEntry) Amount() Money {
	return e.amount
}

// BookTransferID returns the identifier of the book transfer that made the entry.
func (e LedgerEntry) BookTransferID() BookTransferID {
	return e.bookTransferID
}

// Side returns the debit or credit classification of the entry.
func (e LedgerEntry) Side() Side {
	return e.side
}

// SignedAmount returns the amount as a change to the account balance.
// A debit is negative and a credit is positive.
func (e LedgerEntry) SignedAmount() (Money, error) {
	if err := e.side.Validate(); err != nil {
		return 0, err
	}

	if err := e.amount.ValidatePositive(); err != nil {
		return 0, err
	}

	if e.side.IsDebit() {
		return -e.amount, nil
	}

	return e.amount, nil
}

// TransactionType returns the kind of event that made the entry.
func (e LedgerEntry) TransactionType() TransactionType {
	return e.transactionType
}

// Validate returns an error when the entry is not well formed.
// It checks the account number, the transaction type, the side, the Book transfer and the amount.
func (e LedgerEntry) Validate() error {
	if err := e.accountNumber.Validate(); err != nil {
		return err
	}

	if err := e.transactionType.Validate(); err != nil {
		return err
	}

	if err := e.validateSide(); err != nil {
		return err
	}

	if err := e.validateBookTransfer(); err != nil {
		return err
	}

	return e.validateAmount()
}

// validateAmount checks the amount for the transaction type.
// A Book transfer entry is positive. An Opening balance entry is not negative.
func (e LedgerEntry) validateAmount() error {
	if e.transactionType.IsOpeningBalance() {
		if e.amount < 0 {
			return fmt.Errorf("opening balance %d cents: %w", e.amount, ErrNegativeBalance)
		}

		return nil
	}

	return e.amount.ValidatePositive()
}

// validateBookTransfer checks that only a Book transfer entry has a Book transfer.
func (e LedgerEntry) validateBookTransfer() error {
	if e.transactionType == TransactionTypeBookTransfer {
		return e.bookTransferID.Validate()
	}

	if e.bookTransferID != "" {
		return fmt.Errorf("opening balance entry has book transfer %q: %w", e.bookTransferID, ErrInvalidBookTransferID)
	}

	return nil
}

// validateSide checks the side and requires a credit for an Opening balance entry.
func (e LedgerEntry) validateSide() error {
	if err := e.side.Validate(); err != nil {
		return err
	}

	if e.transactionType.IsOpeningBalance() && e.side.IsDebit() {
		return fmt.Errorf("opening balance entry is a debit: %w", ErrInvalidSide)
	}

	return nil
}

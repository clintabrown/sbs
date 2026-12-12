package domain

import "errors"

// ErrAccountExists reports an account number that is already loaded.
var ErrAccountExists = errors.New("account already exists")

// ErrAccountMismatch reports an account that does not match the book transfer.
var ErrAccountMismatch = errors.New("account does not match the book transfer")

// ErrAmountTooLarge reports an amount above the configured maximum.
var ErrAmountTooLarge = errors.New("amount is above the maximum")

// ErrAmountTooSmall reports an amount below the configured minimum.
var ErrAmountTooSmall = errors.New("amount is below the minimum")

// ErrDestinationAccountInactive reports a receiving account that is not active.
var ErrDestinationAccountInactive = errors.New("receiving account is not active")

// ErrDestinationAccountUnavailable reports a receiving account that is unknown.
var ErrDestinationAccountUnavailable = errors.New("receiving account is unavailable")

// ErrInvalidAmount reports an amount that is not a decimal with at most two places.
var ErrInvalidAmount = errors.New("amount is invalid")

// ErrMoneyOverflow reports arithmetic outside the range of Money.
var ErrMoneyOverflow = errors.New("money overflow")

// ErrSourceAccountInactive reports a sending account that is not active.
var ErrSourceAccountInactive = errors.New("sending account is not active")

// ErrSourceAccountUnavailable reports a sending account that is unknown or not owned by the Company.
var ErrSourceAccountUnavailable = errors.New("sending account is unavailable")

// ErrBalanceOverflow reports a credit above the maximum balance.
var ErrBalanceOverflow = errors.New("balance would overflow")

// ErrInvalidCompanyID reports an empty company ID.
var ErrInvalidCompanyID = errors.New("company ID must not be empty")

// ErrInvalidAccountStatus reports an account status that is not active or closed.
var ErrInvalidAccountStatus = errors.New("account status must be active or closed")

// ErrNegativeBalance reports an account balance below zero.
var ErrNegativeBalance = errors.New("balance must not be negative")

// ErrInvalidRange reports a minimum amount above a maximum amount.
var ErrInvalidRange = errors.New("minimum amount is above the maximum")

// ErrNonPositiveAmount reports an amount that is zero or negative.
var ErrNonPositiveAmount = errors.New("amount must be positive")

// ErrInvalidAccountNumber reports an account number that is not 16 digits.
var ErrInvalidAccountNumber = errors.New("account number must be 16 digits")

// ErrAccountNotActive reports an account that cannot take part in a book transfer.
var ErrAccountNotActive = errors.New("account is not active")

// ErrInsufficientFunds reports a debit that is above the account balance.
var ErrInsufficientFunds = errors.New("insufficient funds")

// ErrInvalidSide reports a ledger entry side that is not a debit or a credit.
var ErrInvalidSide = errors.New("side must be debit or credit")

// ErrInvalidTransactionType reports a ledger entry transaction type that is not book_transfer or opening_balance.
var ErrInvalidTransactionType = errors.New("transaction type must be book_transfer or opening_balance")

// ErrInvalidBookTransferID reports an empty book transfer ID.
var ErrInvalidBookTransferID = errors.New("book transfer ID must not be empty")

// ErrSameAccount reports a book transfer between one account and itself.
var ErrSameAccount = errors.New("from and to accounts must differ")

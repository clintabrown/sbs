package domain

import "fmt"

// accountNumberLength is the number of digits in an account number.
const accountNumberLength = 16

// AccountNumber is the 16 digit identifier of an Account.
type AccountNumber string

// ParseAccountNumber returns the AccountNumber in raw.
// It rejects a value that is not exactly 16 ASCII digits.
func ParseAccountNumber(raw string) (AccountNumber, error) {
	if len(raw) != accountNumberLength {
		return "", fmt.Errorf("account number length %d: %w", len(raw), ErrInvalidAccountNumber)
	}

	for _, r := range raw {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("account number is not numeric: %w", ErrInvalidAccountNumber)
		}
	}

	return AccountNumber(raw), nil
}

// String returns the account number as text.
func (an AccountNumber) String() string {
	return string(an)
}

// Validate returns an error when the account number is not exactly 16 ASCII digits.
func (an AccountNumber) Validate() error {
	_, err := ParseAccountNumber(an.String())

	return err
}

package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Money is an amount of Australian dollars, stored as a whole number of cents.
type Money int64

// Cents returns the stored amount in whole cents.
func (m Money) Cents() int64 {
	return int64(m)
}

// Add returns the sum of m and amount.
// It returns an error when the sum is outside the range of Money.
func (m Money) Add(amount Money) (Money, error) {
	if amount > 0 && m > Money(math.MaxInt64)-amount {
		return 0, fmt.Errorf("%d cents plus %d cents: %w", m, amount, ErrMoneyOverflow)
	}

	if amount < 0 && m < Money(math.MinInt64)-amount {
		return 0, fmt.Errorf("%d cents plus %d cents: %w", m, amount, ErrMoneyOverflow)
	}

	return m + amount, nil
}

// Sub returns the difference of m and amount.
// It returns an error when the difference is outside the range of Money.
func (m Money) Sub(amount Money) (Money, error) {
	if amount > 0 && m < Money(math.MinInt64)+amount {
		return 0, fmt.Errorf("%d cents minus %d cents: %w", m, amount, ErrMoneyOverflow)
	}

	if amount < 0 && m > Money(math.MaxInt64)+amount {
		return 0, fmt.Errorf("%d cents minus %d cents: %w", m, amount, ErrMoneyOverflow)
	}

	return m - amount, nil
}

// IsPositive reports whether the amount is greater than zero.
func (m Money) IsPositive() bool {
	return m > 0
}

// ValidatePositive returns an error when the amount is zero or negative.
func (m Money) ValidatePositive() error {
	if !m.IsPositive() {
		return fmt.Errorf("amount %d cents: %w", m, ErrNonPositiveAmount)
	}

	return nil
}

// ValidateRange returns an error when the amount is outside the inclusive range.
// It also rejects a range whose minimum is above its maximum.
func (m Money) ValidateRange(minimum, maximum Money) error {
	if minimum > maximum {
		return fmt.Errorf("minimum %d cents is above maximum %d cents: %w", minimum, maximum, ErrInvalidRange)
	}

	if m < minimum {
		return fmt.Errorf("amount %d cents is below minimum %d cents: %w", m, minimum, ErrAmountTooSmall)
	}

	if m > maximum {
		return fmt.Errorf("amount %d cents is above maximum %d cents: %w", m, maximum, ErrAmountTooLarge)
	}

	return nil
}

// ParseMoney returns the Money for a decimal amount with at most two decimal places.
// It accepts an optional leading sign and no thousands separators.
func ParseMoney(raw string) (Money, error) {
	digits, sign, err := splitAmount(raw)
	if err != nil {
		return 0, err
	}

	whole, fraction, found := strings.Cut(digits, ".")
	if whole == "" || !isDigits(whole) {
		return 0, fmt.Errorf("amount %q: %w", raw, ErrInvalidAmount)
	}

	if found {
		if fraction == "" || len(fraction) > 2 || !isDigits(fraction) {
			return 0, fmt.Errorf("amount %q: %w", raw, ErrInvalidAmount)
		}
	}

	fraction += strings.Repeat("0", 2-len(fraction))

	cents, err := strconv.ParseInt(sign+whole+fraction, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount %q: %w", raw, ErrInvalidAmount)
	}

	return Money(cents), nil
}

// splitAmount returns the digits and the sign of a decimal amount.
func splitAmount(raw string) (digits, sign string, err error) {
	if raw == "" {
		return "", "", fmt.Errorf("amount %q: %w", raw, ErrInvalidAmount)
	}

	sign = ""
	digits = raw

	if digits[0] == '-' || digits[0] == '+' {
		sign = digits[:1]
		digits = digits[1:]
	}

	if digits == "" {
		return "", "", fmt.Errorf("amount %q: %w", raw, ErrInvalidAmount)
	}

	return digits, sign, nil
}

// isDigits reports whether every rune in s is an ASCII digit.
func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

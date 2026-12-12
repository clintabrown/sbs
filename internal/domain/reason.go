package domain

import "errors"

// ReasonCode is the API reason code for a rejected row.
type ReasonCode string

const (
	// ReasonAccountNumberInvalid reports an account number that is not 16 digits.
	ReasonAccountNumberInvalid ReasonCode = "ACCOUNT_NUMBER_INVALID"
	// ReasonAmountInvalid reports an amount that is not a decimal with at most two places.
	ReasonAmountInvalid ReasonCode = "AMOUNT_INVALID"
	// ReasonAmountTooLarge reports an amount above the configured maximum.
	ReasonAmountTooLarge ReasonCode = "AMOUNT_TOO_LARGE"
	// ReasonAmountTooSmall reports an amount below the configured minimum.
	ReasonAmountTooSmall ReasonCode = "AMOUNT_TOO_SMALL"
	// ReasonDestinationAccountUnavailable reports a receiving account that is unknown or inactive.
	ReasonDestinationAccountUnavailable ReasonCode = "DESTINATION_ACCOUNT_UNAVAILABLE"
	// ReasonInsufficientFunds reports a sending balance below the amount.
	ReasonInsufficientFunds ReasonCode = "INSUFFICIENT_FUNDS"
	// ReasonSameAccount reports a transfer between one account and itself.
	ReasonSameAccount ReasonCode = "SAME_ACCOUNT"
	// ReasonSourceAccountInactive reports a sending account that is not active.
	ReasonSourceAccountInactive ReasonCode = "SOURCE_ACCOUNT_INACTIVE"
	// ReasonSourceAccountUnavailable reports a sending account that is unknown or not owned by the Company.
	ReasonSourceAccountUnavailable ReasonCode = "SOURCE_ACCOUNT_UNAVAILABLE"
)

// reasonCodeRule pairs a domain error with its API reason code.
type reasonCodeRule struct {
	code ReasonCode
	err  error
}

// reasonCodeRules maps errors to reason codes, from the most specific to the most general.
var reasonCodeRules = [...]reasonCodeRule{
	{code: ReasonAccountNumberInvalid, err: ErrInvalidAccountNumber},
	{code: ReasonAmountTooSmall, err: ErrAmountTooSmall},
	{code: ReasonAmountTooLarge, err: ErrAmountTooLarge},
	{code: ReasonAmountInvalid, err: ErrInvalidAmount},
	{code: ReasonAmountInvalid, err: ErrNonPositiveAmount},
	{code: ReasonSameAccount, err: ErrSameAccount},
	{code: ReasonSourceAccountUnavailable, err: ErrSourceAccountUnavailable},
	{code: ReasonSourceAccountInactive, err: ErrSourceAccountInactive},
	{code: ReasonDestinationAccountUnavailable, err: ErrDestinationAccountUnavailable},
	{code: ReasonDestinationAccountUnavailable, err: ErrDestinationAccountInactive},
	{code: ReasonInsufficientFunds, err: ErrInsufficientFunds},
	{code: ReasonAmountTooLarge, err: ErrMoneyOverflow},
	{code: ReasonAmountTooLarge, err: ErrBalanceOverflow},
}

// ReasonCodeFor returns the reason code for a domain error.
// It reports false when the error has no row reason.
func ReasonCodeFor(err error) (ReasonCode, bool) {
	for _, rule := range reasonCodeRules {
		if errors.Is(err, rule.err) {
			return rule.code, true
		}
	}

	return "", false
}

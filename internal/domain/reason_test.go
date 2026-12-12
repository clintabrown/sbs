package domain

import (
	"errors"
	"fmt"
	"testing"
)

// reasonWant holds the expected result of ReasonCodeFor.
type reasonWant struct {
	code ReasonCode
	ok   bool
}

func TestReasonCode_ReasonCodeFor_ReturnsReasonCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args error
		name string
		want reasonWant
	}{
		{
			name: "Maps an invalid account number.",
			args: ErrInvalidAccountNumber,
			want: reasonWant{code: ReasonAccountNumberInvalid, ok: true},
		},
		{
			name: "Maps a wrapped invalid account number.",
			args: fmt.Errorf("parse: %w", ErrInvalidAccountNumber),
			want: reasonWant{code: ReasonAccountNumberInvalid, ok: true},
		},
		{
			name: "Maps an amount below the minimum.",
			args: ErrAmountTooSmall,
			want: reasonWant{code: ReasonAmountTooSmall, ok: true},
		},
		{
			name: "Maps an amount above the maximum.",
			args: ErrAmountTooLarge,
			want: reasonWant{code: ReasonAmountTooLarge, ok: true},
		},
		{
			name: "Maps an invalid amount.",
			args: ErrInvalidAmount,
			want: reasonWant{code: ReasonAmountInvalid, ok: true},
		},
		{
			name: "Maps a non-positive amount.",
			args: ErrNonPositiveAmount,
			want: reasonWant{code: ReasonAmountInvalid, ok: true},
		},
		{
			name: "Maps the same account.",
			args: ErrSameAccount,
			want: reasonWant{code: ReasonSameAccount, ok: true},
		},
		{
			name: "Maps an unavailable sending account.",
			args: ErrSourceAccountUnavailable,
			want: reasonWant{code: ReasonSourceAccountUnavailable, ok: true},
		},
		{
			name: "Maps an inactive sending account.",
			args: ErrSourceAccountInactive,
			want: reasonWant{code: ReasonSourceAccountInactive, ok: true},
		},
		{
			name: "Maps an unavailable receiving account.",
			args: ErrDestinationAccountUnavailable,
			want: reasonWant{code: ReasonDestinationAccountUnavailable, ok: true},
		},
		{
			name: "Maps an inactive receiving account.",
			args: ErrDestinationAccountInactive,
			want: reasonWant{code: ReasonDestinationAccountUnavailable, ok: true},
		},
		{
			name: "Maps insufficient funds.",
			args: ErrInsufficientFunds,
			want: reasonWant{code: ReasonInsufficientFunds, ok: true},
		},
		{
			name: "Maps a money overflow.",
			args: ErrMoneyOverflow,
			want: reasonWant{code: ReasonAmountTooLarge, ok: true},
		},
		{
			name: "Maps a balance overflow.",
			args: ErrBalanceOverflow,
			want: reasonWant{code: ReasonAmountTooLarge, ok: true},
		},
		{
			name: "Reports no reason for a generic inactive account.",
			args: ErrAccountNotActive,
			want: reasonWant{},
		},
		{
			name: "Reports no reason for another error.",
			args: errors.New("other"),
			want: reasonWant{},
		},
		{
			name: "Reports no reason for a nil error.",
			args: nil,
			want: reasonWant{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, ok := ReasonCodeFor(tt.args)
			if res != tt.want.code || ok != tt.want.ok {
				t.Errorf("ReasonCodeFor() = (%q, %t), want (%q, %t)", res, ok, tt.want.code, tt.want.ok)
			}
		})
	}
}

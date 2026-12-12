package domain

import (
	"errors"
	"testing"
)

func TestOpeningBalance_Accessors_ReturnStoredFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields OpeningBalance
		name   string
		want   OpeningBalance
	}{
		{
			name: "Returns the stored fields.",
			fields: OpeningBalance{
				accountNumber: "1111234522226789",
				amount:        500000,
			},
			want: OpeningBalance{
				accountNumber: "1111234522226789",
				amount:        500000,
			},
		},
		{
			name: "Returns the zero fields.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := OpeningBalance{
				accountNumber: tt.fields.AccountNumber(),
				amount:        tt.fields.Amount(),
			}
			if res != tt.want {
				t.Errorf("accessors = %+v, want %+v", res, tt.want)
			}
		})
	}
}

func TestParseOpeningBalance_ReturnsOpeningBalance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			accountRaw string
			amountRaw  string
		}
		name string
		want struct {
			err     error
			balance OpeningBalance
		}
	}{
		{
			name: "Parses an account number and an amount.",
			args: struct {
				accountRaw string
				amountRaw  string
			}{accountRaw: "1111234522226789", amountRaw: "5000.00"},
			want: struct {
				err     error
				balance OpeningBalance
			}{balance: OpeningBalance{accountNumber: "1111234522226789", amount: 500000}},
		},
		{
			name: "Accepts a zero amount.",
			args: struct {
				accountRaw string
				amountRaw  string
			}{accountRaw: "1111234522226789", amountRaw: "0.00"},
			want: struct {
				err     error
				balance OpeningBalance
			}{balance: OpeningBalance{accountNumber: "1111234522226789", amount: 0}},
		},
		{
			name: "Accepts an amount without a decimal point.",
			args: struct {
				accountRaw string
				amountRaw  string
			}{accountRaw: "1111234522226789", amountRaw: "12"},
			want: struct {
				err     error
				balance OpeningBalance
			}{balance: OpeningBalance{accountNumber: "1111234522226789", amount: 1200}},
		},
		{
			name: "Rejects a short account number.",
			args: struct {
				accountRaw string
				amountRaw  string
			}{accountRaw: "111123452222678", amountRaw: "5000.00"},
			want: struct {
				err     error
				balance OpeningBalance
			}{err: ErrInvalidAccountNumber},
		},
		{
			name: "Rejects a non-numeric account number.",
			args: struct {
				accountRaw string
				amountRaw  string
			}{accountRaw: "111123452222678a", amountRaw: "5000.00"},
			want: struct {
				err     error
				balance OpeningBalance
			}{err: ErrInvalidAccountNumber},
		},
		{
			name: "Rejects an invalid amount.",
			args: struct {
				accountRaw string
				amountRaw  string
			}{accountRaw: "1111234522226789", amountRaw: "five"},
			want: struct {
				err     error
				balance OpeningBalance
			}{err: ErrInvalidAmount},
		},
		{
			name: "Rejects an amount with three decimal places.",
			args: struct {
				accountRaw string
				amountRaw  string
			}{accountRaw: "1111234522226789", amountRaw: "5000.001"},
			want: struct {
				err     error
				balance OpeningBalance
			}{err: ErrInvalidAmount},
		},
		{
			name: "Rejects a negative amount.",
			args: struct {
				accountRaw string
				amountRaw  string
			}{accountRaw: "1111234522226789", amountRaw: "-5000.00"},
			want: struct {
				err     error
				balance OpeningBalance
			}{err: ErrNegativeBalance},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := ParseOpeningBalance(tt.args.accountRaw, tt.args.amountRaw)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("ParseOpeningBalance() error = %v, want %v", err, tt.want.err)
			}

			if res != tt.want.balance {
				t.Errorf("ParseOpeningBalance() = %+v, want %+v", res, tt.want.balance)
			}
		})
	}
}

func TestOpeningBalance_LedgerEntry_ReturnsCreditEntry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields OpeningBalance
		name   string
		want   LedgerEntry
	}{
		{
			name:   "Returns an Opening balance credit entry.",
			fields: OpeningBalance{accountNumber: "1111234522226789", amount: 500000},
			want: LedgerEntry{
				accountNumber:   "1111234522226789",
				amount:          500000,
				side:            SideCredit,
				transactionType: TransactionTypeOpeningBalance,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.fields.LedgerEntry()
			if err != nil {
				t.Fatalf("LedgerEntry() error = %v, want nil", err)
			}

			if res.AccountNumber() != tt.want.accountNumber {
				t.Errorf("AccountNumber() = %q, want %q", res.AccountNumber(), tt.want.accountNumber)
			}

			if res.Amount() != tt.want.amount {
				t.Errorf("Amount() = %d, want %d", res.Amount(), tt.want.amount)
			}

			if res.Side() != tt.want.side {
				t.Errorf("Side() = %q, want %q", res.Side(), tt.want.side)
			}

			if res.TransactionType() != tt.want.transactionType {
				t.Errorf("TransactionType() = %q, want %q", res.TransactionType(), tt.want.transactionType)
			}
		})
	}
}

func TestOpeningBalance_Validate_RejectsInvalidBalance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields OpeningBalance
		name   string
		want   error
	}{
		{
			name:   "Accepts a zero balance.",
			fields: OpeningBalance{accountNumber: "1111234522226789"},
		},
		{
			name:   "Rejects an invalid account number.",
			fields: OpeningBalance{accountNumber: "bad"},
			want:   ErrInvalidAccountNumber,
		},
		{
			name:   "Rejects a negative amount.",
			fields: OpeningBalance{accountNumber: "1111234522226789", amount: -1},
			want:   ErrNegativeBalance,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.fields.Validate()
			if !errors.Is(err, tt.want) {
				t.Fatalf("Validate() error = %v, want %v", err, tt.want)
			}
		})
	}
}

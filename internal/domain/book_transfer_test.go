package domain

import (
	"errors"
	"math"
	"slices"
	"testing"
)

var (
	testBookTransferID    = BookTransferID("123e4567-e89b-42d3-a456-426614174000")
	testFromAccountNumber = AccountNumber("1111234522226789")
	testToAccountNumber   = AccountNumber("1111234522221234")
)

// applyArgs holds the inputs of BookTransfer.Apply.
type applyArgs struct {
	from Account
	id   BookTransferID
	to   Account
}

// applyWant holds the expected result of BookTransfer.Apply.
type applyWant struct {
	entries     []LedgerEntry
	fromBalance Money
	toBalance   Money
}

// newTestAccount returns an account with the given number, balance and status.
func newTestAccount(number AccountNumber, balance Money, status AccountStatus) Account {
	return Account{
		balance: balance,
		number:  number,
		status:  status,
	}
}

func TestBookTransferID_String_ReturnsText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args BookTransferID
		name string
		want string
	}{
		{
			name: "Returns the book transfer ID.",
			args: testBookTransferID,
			want: "123e4567-e89b-42d3-a456-426614174000",
		},
		{
			name: "Returns an empty value.",
			args: "",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.args.String(); res != tt.want {
				t.Errorf("String() = %q, want %q", res, tt.want)
			}
		})
	}
}

func TestBookTransfer_Accessors_ReturnStoredFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields BookTransfer
		name   string
		want   BookTransfer
	}{
		{
			name: "Returns the stored fields.",
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			want: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
		},
		{
			name: "Returns the zero fields.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := BookTransfer{
				amount: tt.fields.Amount(),
				from:   tt.fields.From(),
				to:     tt.fields.To(),
			}
			if res != tt.want {
				t.Errorf("accessors = %+v, want %+v", res, tt.want)
			}
		})
	}
}

func TestBookTransfer_Apply_MovesAmountBetweenAccounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   applyArgs
		fields BookTransfer
		name   string
		want   applyWant
	}{
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				id:   testBookTransferID,
				to:   newTestAccount(testToAccountNumber, 100, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Moves part of the sending balance.",
			want: applyWant{
				entries: []LedgerEntry{
					{
						accountNumber:   testFromAccountNumber,
						amount:          200,
						bookTransferID:  testBookTransferID,
						side:            SideDebit,
						transactionType: TransactionTypeBookTransfer,
					},
					{
						accountNumber:   testToAccountNumber,
						amount:          200,
						bookTransferID:  testBookTransferID,
						side:            SideCredit,
						transactionType: TransactionTypeBookTransfer,
					},
				},
				fromBalance: 300,
				toBalance:   300,
			},
		},
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				id:   testBookTransferID,
				to:   newTestAccount(testToAccountNumber, 0, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Moves the whole sending balance.",
			want: applyWant{
				entries: []LedgerEntry{
					{
						accountNumber:   testFromAccountNumber,
						amount:          500,
						bookTransferID:  testBookTransferID,
						side:            SideDebit,
						transactionType: TransactionTypeBookTransfer,
					},
					{
						accountNumber:   testToAccountNumber,
						amount:          500,
						bookTransferID:  testBookTransferID,
						side:            SideCredit,
						transactionType: TransactionTypeBookTransfer,
					},
				},
				fromBalance: 0,
				toBalance:   500,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.fields.Apply(tt.args.id, tt.args.from, tt.args.to)
			if err != nil {
				t.Fatalf("Apply() error = %v, want nil", err)
			}

			if !slices.Equal(res.Entries, tt.want.entries) {
				t.Errorf("Apply() entries = %+v, want %+v", res.Entries, tt.want.entries)
			}

			if res.From.Balance() != tt.want.fromBalance {
				t.Errorf("sending balance = %d, want %d", res.From.Balance(), tt.want.fromBalance)
			}

			if res.To.Balance() != tt.want.toBalance {
				t.Errorf("receiving balance = %d, want %d", res.To.Balance(), tt.want.toBalance)
			}
		})
	}
}

func TestBookTransfer_Apply_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   applyArgs
		fields BookTransfer
		name   string
		want   error
	}{
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				id:   testBookTransferID,
				to:   newTestAccount(testFromAccountNumber, 100, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testFromAccountNumber,
			},
			name: "Rejects a transfer between one account and itself.",
			want: ErrSameAccount,
		},
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				to:   newTestAccount(testToAccountNumber, 100, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Rejects an empty book transfer ID.",
			want: ErrInvalidBookTransferID,
		},
		{
			args: applyArgs{
				from: newTestAccount(testToAccountNumber, 500, AccountStatusActive),
				id:   testBookTransferID,
				to:   newTestAccount(testToAccountNumber, 100, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Rejects a sending account that does not match.",
			want: ErrAccountMismatch,
		},
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				id:   testBookTransferID,
				to:   newTestAccount(testFromAccountNumber, 100, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Rejects a receiving account that does not match.",
			want: ErrAccountMismatch,
		},
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusClosed),
				id:   testBookTransferID,
				to:   newTestAccount(testToAccountNumber, 100, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Rejects an inactive sending account.",
			want: ErrSourceAccountInactive,
		},
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				id:   testBookTransferID,
				to:   newTestAccount(testToAccountNumber, 100, AccountStatusClosed),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Rejects an inactive receiving account.",
			want: ErrDestinationAccountInactive,
		},
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 100, AccountStatusActive),
				id:   testBookTransferID,
				to:   newTestAccount(testToAccountNumber, 100, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Rejects a balance below the amount.",
			want: ErrInsufficientFunds,
		},
		{
			args: applyArgs{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				id:   testBookTransferID,
				to:   newTestAccount(testToAccountNumber, Money(math.MaxInt64), AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 1,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			name: "Rejects a receiving balance that would overflow.",
			want: ErrBalanceOverflow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.fields.Apply(tt.args.id, tt.args.from, tt.args.to)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Apply() error = %v, want %v", err, tt.want)
			}

			if res.Entries != nil {
				t.Errorf("Apply() entries = %+v, want nil", res.Entries)
			}

			if res.From != (Account{}) || res.To != (Account{}) {
				t.Errorf("Apply() accounts = (%+v, %+v), want empty accounts", res.From, res.To)
			}
		})
	}
}

func TestBookTransfer_ParseBookTransfer_ReturnsTransfer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			from   string
			to     string
			amount string
		}
		fields struct {
			maximum Money
			minimum Money
		}
		name string
		want struct {
			err      error
			transfer BookTransfer
		}
	}{
		{
			name: "Accepts a valid row.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: testToAccountNumber.String(), amount: "500.00"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 100000, minimum: 1},
			want: struct {
				err      error
				transfer BookTransfer
			}{transfer: BookTransfer{amount: 50000, from: testFromAccountNumber, to: testToAccountNumber}},
		},
		{
			name: "Accepts the range boundaries.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: testToAccountNumber.String(), amount: "10"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 1000, minimum: 1000},
			want: struct {
				err      error
				transfer BookTransfer
			}{transfer: BookTransfer{amount: 1000, from: testFromAccountNumber, to: testToAccountNumber}},
		},
		{
			name: "Rejects an invalid sending account.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: "123", to: testToAccountNumber.String(), amount: "500.00"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 1000, minimum: 1},
			want: struct {
				err      error
				transfer BookTransfer
			}{err: ErrInvalidAccountNumber},
		},
		{
			name: "Rejects an invalid receiving account.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: "123", amount: "500.00"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 1000, minimum: 1},
			want: struct {
				err      error
				transfer BookTransfer
			}{err: ErrInvalidAccountNumber},
		},
		{
			name: "Rejects an invalid amount.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: testToAccountNumber.String(), amount: "5.001"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 1000, minimum: 1},
			want: struct {
				err      error
				transfer BookTransfer
			}{err: ErrInvalidAmount},
		},
		{
			name: "Rejects a zero amount.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: testToAccountNumber.String(), amount: "0"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 1000, minimum: 1},
			want: struct {
				err      error
				transfer BookTransfer
			}{err: ErrNonPositiveAmount},
		},
		{
			name: "Rejects a negative amount.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: testToAccountNumber.String(), amount: "-1"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 1000, minimum: 1},
			want: struct {
				err      error
				transfer BookTransfer
			}{err: ErrNonPositiveAmount},
		},
		{
			name: "Rejects an amount below the minimum.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: testToAccountNumber.String(), amount: "0.01"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 1000, minimum: 2},
			want: struct {
				err      error
				transfer BookTransfer
			}{err: ErrAmountTooSmall},
		},
		{
			name: "Rejects an amount above the maximum.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: testToAccountNumber.String(), amount: "1001"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 1000, minimum: 1},
			want: struct {
				err      error
				transfer BookTransfer
			}{err: ErrAmountTooLarge},
		},
		{
			name: "Rejects the same sending and receiving account.",
			args: struct {
				from   string
				to     string
				amount string
			}{from: testFromAccountNumber.String(), to: testFromAccountNumber.String(), amount: "500.00"},
			fields: struct {
				maximum Money
				minimum Money
			}{maximum: 100000, minimum: 1},
			want: struct {
				err      error
				transfer BookTransfer
			}{err: ErrSameAccount},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := ParseBookTransfer(tt.args.from, tt.args.to, tt.args.amount, tt.fields.minimum, tt.fields.maximum)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("ParseBookTransfer() error = %v, want %v", err, tt.want.err)
			}

			if res != tt.want.transfer {
				t.Errorf("ParseBookTransfer() = %+v, want %+v", res, tt.want.transfer)
			}
		})
	}
}

func TestBookTransfer_CheckAgainst_RejectsInvalidAccounts(t *testing.T) {
	t.Parallel()

	transfer := BookTransfer{
		amount: 200,
		from:   testFromAccountNumber,
		to:     testToAccountNumber,
	}

	tests := []struct {
		args struct {
			from Account
			to   Account
		}
		name string
		want error
	}{
		{
			name: "Accepts accounts with enough money.",
			args: struct {
				from Account
				to   Account
			}{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				to:   newTestAccount(testToAccountNumber, 0, AccountStatusActive),
			},
		},
		{
			name: "Rejects a sending account that does not match.",
			args: struct {
				from Account
				to   Account
			}{
				from: newTestAccount(testToAccountNumber, 500, AccountStatusActive),
				to:   newTestAccount(testToAccountNumber, 0, AccountStatusActive),
			},
			want: ErrAccountMismatch,
		},
		{
			name: "Rejects an inactive sending account.",
			args: struct {
				from Account
				to   Account
			}{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusClosed),
				to:   newTestAccount(testToAccountNumber, 0, AccountStatusActive),
			},
			want: ErrSourceAccountInactive,
		},
		{
			name: "Rejects a balance below the amount.",
			args: struct {
				from Account
				to   Account
			}{
				from: newTestAccount(testFromAccountNumber, 100, AccountStatusActive),
				to:   newTestAccount(testToAccountNumber, 0, AccountStatusActive),
			},
			want: ErrInsufficientFunds,
		},
		{
			name: "Rejects a receiving balance that would overflow.",
			args: struct {
				from Account
				to   Account
			}{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				to:   newTestAccount(testToAccountNumber, Money(math.MaxInt64), AccountStatusActive),
			},
			want: ErrBalanceOverflow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := transfer.CheckAgainst(tt.args.from, tt.args.to)
			if !errors.Is(err, tt.want) {
				t.Errorf("CheckAgainst() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestBookTransfer_CheckAgainst_RejectsInvalidTransfer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			from Account
			to   Account
		}
		fields BookTransfer
		name   string
		want   error
	}{
		{
			name: "Rejects a transfer between one account and itself.",
			args: struct {
				from Account
				to   Account
			}{
				from: newTestAccount(testFromAccountNumber, 500, AccountStatusActive),
				to:   newTestAccount(testToAccountNumber, 0, AccountStatusActive),
			},
			fields: BookTransfer{
				amount: 200,
				from:   testFromAccountNumber,
				to:     testFromAccountNumber,
			},
			want: ErrSameAccount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.fields.CheckAgainst(tt.args.from, tt.args.to)
			if !errors.Is(err, tt.want) {
				t.Errorf("CheckAgainst() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestBookTransfer_Validate_ReturnsErrorForInvalidTransfer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields BookTransfer
		name   string
		want   error
	}{
		{
			name: "Accepts a valid transfer.",
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			want: nil,
		},
		{
			name: "Rejects an empty sending account.",
			fields: BookTransfer{
				amount: 500,
				to:     testToAccountNumber,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a short sending account.",
			fields: BookTransfer{
				amount: 500,
				from:   AccountNumber("111123452222678"),
				to:     testToAccountNumber,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a non-numeric sending account.",
			fields: BookTransfer{
				amount: 500,
				from:   AccountNumber("111123452222678A"),
				to:     testToAccountNumber,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects an empty receiving account.",
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a short receiving account.",
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     AccountNumber("111123452222123"),
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a non-numeric receiving account.",
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     AccountNumber("111123452222123A"),
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects the same sending and receiving account.",
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testFromAccountNumber,
			},
			want: ErrSameAccount,
		},
		{
			name: "Rejects a zero amount.",
			fields: BookTransfer{
				from: testFromAccountNumber,
				to:   testToAccountNumber,
			},
			want: ErrNonPositiveAmount,
		},
		{
			name: "Rejects a negative amount.",
			fields: BookTransfer{
				amount: -500,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			want: ErrNonPositiveAmount,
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

func TestBookTransfer_LedgerEntries_ReturnsEntries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   BookTransferID
		fields BookTransfer
		name   string
		want   []LedgerEntry
	}{
		{
			name: "Returns a debit entry and a credit entry.",
			args: testBookTransferID,
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			want: []LedgerEntry{
				{
					accountNumber:   testFromAccountNumber,
					amount:          500,
					bookTransferID:  testBookTransferID,
					side:            SideDebit,
					transactionType: TransactionTypeBookTransfer,
				},
				{
					accountNumber:   testToAccountNumber,
					amount:          500,
					bookTransferID:  testBookTransferID,
					side:            SideCredit,
					transactionType: TransactionTypeBookTransfer,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.fields.LedgerEntries(tt.args)
			if err != nil {
				t.Fatalf("LedgerEntries() error = %v, want nil", err)
			}

			if len(res) != len(tt.want) {
				t.Fatalf("LedgerEntries() returned %d entries, want %d", len(res), len(tt.want))
			}

			for i := range tt.want {
				if res[i] != tt.want[i] {
					t.Errorf("LedgerEntries()[%d] = %+v, want %+v", i, res[i], tt.want[i])
				}
			}
		})
	}
}

func TestBookTransfer_LedgerEntries_RejectsInvalidTransfer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   BookTransferID
		fields BookTransfer
		name   string
		want   error
	}{
		{
			name: "Rejects an invalid transfer.",
			args: testBookTransferID,
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testFromAccountNumber,
			},
			want: ErrSameAccount,
		},
		{
			name: "Rejects an empty book transfer ID.",
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			want: ErrInvalidBookTransferID,
		},
		{
			name: "Rejects a whitespace book transfer ID.",
			args: BookTransferID(" "),
			fields: BookTransfer{
				amount: 500,
				from:   testFromAccountNumber,
				to:     testToAccountNumber,
			},
			want: ErrInvalidBookTransferID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.fields.LedgerEntries(tt.args)
			if !errors.Is(err, tt.want) {
				t.Fatalf("LedgerEntries() error = %v, want %v", err, tt.want)
			}

			if res != nil {
				t.Errorf("LedgerEntries() = %+v, want nil", res)
			}
		})
	}
}

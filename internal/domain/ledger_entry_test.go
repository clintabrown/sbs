package domain

import (
	"errors"
	"testing"
)

var testAccountNumber = AccountNumber("1111234522226789")

// ledgerEntryArgs holds the inputs of NewLedgerEntry.
type ledgerEntryArgs struct {
	accountNumber  AccountNumber
	amount         Money
	bookTransferID BookTransferID
	side           Side
}

func TestSide_IsCredit_ReportsCredit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args Side
		name string
		want bool
	}{
		{
			name: "Reports a credit.",
			args: SideCredit,
			want: true,
		},
		{
			name: "Reports a debit.",
			args: SideDebit,
			want: false,
		},
		{
			name: "Reports an unknown side.",
			args: Side("unknown"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.args.IsCredit(); res != tt.want {
				t.Errorf("IsCredit() = %t, want %t", res, tt.want)
			}
		})
	}
}

func TestSide_IsDebit_ReportsDebit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args Side
		name string
		want bool
	}{
		{
			name: "Reports a debit.",
			args: SideDebit,
			want: true,
		},
		{
			name: "Reports a credit.",
			args: SideCredit,
			want: false,
		},
		{
			name: "Reports an unknown side.",
			args: Side("unknown"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.args.IsDebit(); res != tt.want {
				t.Errorf("IsDebit() = %t, want %t", res, tt.want)
			}
		})
	}
}

func TestSide_Validate_ReturnsErrorForInvalidSide(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args Side
		name string
		want error
	}{
		{
			name: "Accepts a debit.",
			args: SideDebit,
			want: nil,
		},
		{
			name: "Accepts a credit.",
			args: SideCredit,
			want: nil,
		},
		{
			name: "Rejects an empty side.",
			args: "",
			want: ErrInvalidSide,
		},
		{
			name: "Rejects an unknown side.",
			args: Side("unknown"),
			want: ErrInvalidSide,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.args.Validate()
			if !errors.Is(err, tt.want) {
				t.Fatalf("Validate() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLedgerEntry_NewLedgerEntry_ReturnsErrorForInvalidEntry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args ledgerEntryArgs
		name string
		want error
	}{
		{
			name: "Accepts a debit entry.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				amount:         500,
				bookTransferID: testBookTransferID,
				side:           SideDebit,
			},
			want: nil,
		},
		{
			name: "Accepts a credit entry.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				amount:         500,
				bookTransferID: testBookTransferID,
				side:           SideCredit,
			},
			want: nil,
		},
		{
			name: "Rejects an empty account number.",
			args: ledgerEntryArgs{
				amount:         500,
				bookTransferID: testBookTransferID,
				side:           SideDebit,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a short account number.",
			args: ledgerEntryArgs{
				accountNumber:  AccountNumber("111123452222678"),
				amount:         500,
				bookTransferID: testBookTransferID,
				side:           SideDebit,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a non-numeric account number.",
			args: ledgerEntryArgs{
				accountNumber:  AccountNumber("111123452222678A"),
				amount:         500,
				bookTransferID: testBookTransferID,
				side:           SideDebit,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects an empty book transfer ID.",
			args: ledgerEntryArgs{
				accountNumber: testAccountNumber,
				amount:        500,
				side:          SideDebit,
			},
			want: ErrInvalidBookTransferID,
		},
		{
			name: "Rejects a whitespace book transfer ID.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				amount:         500,
				bookTransferID: BookTransferID(" "),
				side:           SideDebit,
			},
			want: ErrInvalidBookTransferID,
		},
		{
			name: "Rejects an empty side.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				amount:         500,
				bookTransferID: testBookTransferID,
			},
			want: ErrInvalidSide,
		},
		{
			name: "Rejects an unknown side.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				amount:         500,
				bookTransferID: testBookTransferID,
				side:           Side("unknown"),
			},
			want: ErrInvalidSide,
		},
		{
			name: "Rejects a zero amount.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				bookTransferID: testBookTransferID,
				side:           SideDebit,
			},
			want: ErrNonPositiveAmount,
		},
		{
			name: "Rejects a negative amount.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				amount:         -500,
				bookTransferID: testBookTransferID,
				side:           SideDebit,
			},
			want: ErrNonPositiveAmount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewLedgerEntry(tt.args.accountNumber, tt.args.amount, tt.args.bookTransferID, tt.args.side)
			if !errors.Is(err, tt.want) {
				t.Fatalf("NewLedgerEntry() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLedgerEntry_NewLedgerEntry_ReturnsEntry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args ledgerEntryArgs
		name string
		want LedgerEntry
	}{
		{
			name: "Returns a debit entry.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				amount:         500,
				bookTransferID: testBookTransferID,
				side:           SideDebit,
			},
			want: LedgerEntry{
				accountNumber:   testAccountNumber,
				amount:          500,
				bookTransferID:  testBookTransferID,
				side:            SideDebit,
				transactionType: TransactionTypeBookTransfer,
			},
		},
		{
			name: "Returns a credit entry.",
			args: ledgerEntryArgs{
				accountNumber:  testAccountNumber,
				amount:         250,
				bookTransferID: testBookTransferID,
				side:           SideCredit,
			},
			want: LedgerEntry{
				accountNumber:   testAccountNumber,
				amount:          250,
				bookTransferID:  testBookTransferID,
				side:            SideCredit,
				transactionType: TransactionTypeBookTransfer,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := NewLedgerEntry(tt.args.accountNumber, tt.args.amount, tt.args.bookTransferID, tt.args.side)
			if err != nil {
				t.Fatalf("NewLedgerEntry() error = %v, want nil", err)
			}

			if res.AccountNumber() != tt.want.accountNumber {
				t.Errorf("AccountNumber() = %q, want %q", res.AccountNumber(), tt.want.accountNumber)
			}

			if res.Amount() != tt.want.amount {
				t.Errorf("Amount() = %d, want %d", res.Amount(), tt.want.amount)
			}

			if res.BookTransferID() != tt.want.bookTransferID {
				t.Errorf("BookTransferID() = %q, want %q", res.BookTransferID(), tt.want.bookTransferID)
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

func TestTransactionType_IsOpeningBalance_ReportsOpeningBalance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args TransactionType
		name string
		want bool
	}{
		{
			name: "Reports an Opening balance.",
			args: TransactionTypeOpeningBalance,
			want: true,
		},
		{
			name: "Reports a Book transfer.",
			args: TransactionTypeBookTransfer,
			want: false,
		},
		{
			name: "Reports an unknown type.",
			args: TransactionType("unknown"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.args.IsOpeningBalance(); res != tt.want {
				t.Errorf("IsOpeningBalance() = %t, want %t", res, tt.want)
			}
		})
	}
}

func TestTransactionType_Validate_ReturnsErrorForInvalidType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args TransactionType
		name string
		want error
	}{
		{
			name: "Accepts a Book transfer.",
			args: TransactionTypeBookTransfer,
			want: nil,
		},
		{
			name: "Accepts an Opening balance.",
			args: TransactionTypeOpeningBalance,
			want: nil,
		},
		{
			name: "Rejects an empty type.",
			args: "",
			want: ErrInvalidTransactionType,
		},
		{
			name: "Rejects an unknown type.",
			args: TransactionType("unknown"),
			want: ErrInvalidTransactionType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.args.Validate()
			if !errors.Is(err, tt.want) {
				t.Fatalf("Validate() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLedgerEntry_NewOpeningBalanceEntry_ReturnsCreditEntry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			accountNumber AccountNumber
			amount        Money
		}
		name string
		want LedgerEntry
	}{
		{
			name: "Returns a credit entry for an amount.",
			args: struct {
				accountNumber AccountNumber
				amount        Money
			}{accountNumber: testAccountNumber, amount: 500},
			want: LedgerEntry{
				accountNumber:   testAccountNumber,
				amount:          500,
				side:            SideCredit,
				transactionType: TransactionTypeOpeningBalance,
			},
		},
		{
			name: "Returns a credit entry for a zero amount.",
			args: struct {
				accountNumber AccountNumber
				amount        Money
			}{accountNumber: testAccountNumber, amount: 0},
			want: LedgerEntry{
				accountNumber:   testAccountNumber,
				amount:          0,
				side:            SideCredit,
				transactionType: TransactionTypeOpeningBalance,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := NewOpeningBalanceEntry(tt.args.accountNumber, tt.args.amount)
			if err != nil {
				t.Fatalf("NewOpeningBalanceEntry() error = %v, want nil", err)
			}

			if res.AccountNumber() != tt.want.accountNumber {
				t.Errorf("AccountNumber() = %q, want %q", res.AccountNumber(), tt.want.accountNumber)
			}

			if res.Amount() != tt.want.amount {
				t.Errorf("Amount() = %d, want %d", res.Amount(), tt.want.amount)
			}

			if res.BookTransferID() != "" {
				t.Errorf("BookTransferID() = %q, want empty", res.BookTransferID())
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

func TestLedgerEntry_NewOpeningBalanceEntry_ReturnsErrorForInvalidEntry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			accountNumber AccountNumber
			amount        Money
		}
		name string
		want error
	}{
		{
			name: "Rejects an empty account number.",
			args: struct {
				accountNumber AccountNumber
				amount        Money
			}{amount: 500},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a negative amount.",
			args: struct {
				accountNumber AccountNumber
				amount        Money
			}{accountNumber: testAccountNumber, amount: -1},
			want: ErrNegativeBalance,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewOpeningBalanceEntry(tt.args.accountNumber, tt.args.amount)
			if !errors.Is(err, tt.want) {
				t.Fatalf("NewOpeningBalanceEntry() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLedgerEntry_Validate_RejectsMismatchedTransactionType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields LedgerEntry
		name   string
		want   error
	}{
		{
			name: "Rejects a Book transfer entry without a Book transfer.",
			fields: LedgerEntry{
				accountNumber:   testAccountNumber,
				amount:          500,
				side:            SideDebit,
				transactionType: TransactionTypeBookTransfer,
			},
			want: ErrInvalidBookTransferID,
		},
		{
			name: "Rejects an Opening balance entry with a Book transfer.",
			fields: LedgerEntry{
				accountNumber:   testAccountNumber,
				amount:          500,
				bookTransferID:  testBookTransferID,
				side:            SideCredit,
				transactionType: TransactionTypeOpeningBalance,
			},
			want: ErrInvalidBookTransferID,
		},
		{
			name: "Rejects an Opening balance debit.",
			fields: LedgerEntry{
				accountNumber:   testAccountNumber,
				amount:          500,
				side:            SideDebit,
				transactionType: TransactionTypeOpeningBalance,
			},
			want: ErrInvalidSide,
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

func TestLedgerEntry_SignedAmount_ReturnsSignedAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields LedgerEntry
		name   string
		want   Money
	}{
		{
			name: "Returns a negative amount for a debit.",
			fields: LedgerEntry{
				amount: 500,
				side:   SideDebit,
			},
			want: -500,
		},
		{
			name: "Returns a positive amount for a credit.",
			fields: LedgerEntry{
				amount: 500,
				side:   SideCredit,
			},
			want: 500,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.fields.SignedAmount()
			if err != nil {
				t.Fatalf("SignedAmount() error = %v, want nil", err)
			}

			if res != tt.want {
				t.Errorf("SignedAmount() = %d, want %d", res, tt.want)
			}
		})
	}
}

func TestLedgerEntry_SignedAmount_RejectsNonPositiveAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields LedgerEntry
		name   string
		want   error
	}{
		{
			name: "Rejects a zero amount.",
			fields: LedgerEntry{
				side: SideDebit,
			},
			want: ErrNonPositiveAmount,
		},
		{
			name: "Rejects a negative amount.",
			fields: LedgerEntry{
				amount: -500,
				side:   SideCredit,
			},
			want: ErrNonPositiveAmount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.fields.SignedAmount()
			if !errors.Is(err, tt.want) {
				t.Fatalf("SignedAmount() error = %v, want %v", err, tt.want)
			}

			if res != 0 {
				t.Errorf("SignedAmount() = %d, want 0", res)
			}
		})
	}
}

func TestLedgerEntry_SignedAmount_RejectsInvalidSide(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields LedgerEntry
		name   string
		want   error
	}{
		{
			name: "Rejects an empty side.",
			fields: LedgerEntry{
				amount: 500,
			},
			want: ErrInvalidSide,
		},
		{
			name: "Rejects an unknown side.",
			fields: LedgerEntry{
				amount: 500,
				side:   Side("unknown"),
			},
			want: ErrInvalidSide,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.fields.SignedAmount()
			if !errors.Is(err, tt.want) {
				t.Fatalf("SignedAmount() error = %v, want %v", err, tt.want)
			}

			if res != 0 {
				t.Errorf("SignedAmount() = %d, want 0", res)
			}
		})
	}
}

package domain

import (
	"errors"
	"math"
	"testing"
)

func TestAccountStatus_IsActive_ReportsActive(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args AccountStatus
		name string
		want bool
	}{
		{
			name: "Reports an active account.",
			args: AccountStatusActive,
			want: true,
		},
		{
			name: "Reports a closed account.",
			args: AccountStatusClosed,
			want: false,
		},
		{
			name: "Reports an unknown status.",
			args: AccountStatus("unknown"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.args.IsActive(); res != tt.want {
				t.Errorf("IsActive() = %t, want %t", res, tt.want)
			}
		})
	}
}

func TestAccount_Credit_RejectsNonPositiveAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   Money
		fields Account
		name   string
		want   error
	}{
		{
			name: "Rejects a zero amount.",
			args: 0,
			fields: Account{
				balance: 100,
				status:  AccountStatusActive,
			},
			want: ErrNonPositiveAmount,
		},
		{
			name: "Rejects a negative amount.",
			args: -1,
			fields: Account{
				balance: 100,
				status:  AccountStatusActive,
			},
			want: ErrNonPositiveAmount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := tt.fields
			before := account.balance
			err := account.Credit(tt.args)

			if !errors.Is(err, tt.want) {
				t.Fatalf("Credit(%d) error = %v, want %v", tt.args, err, tt.want)
			}

			if account.balance != before {
				t.Errorf("Credit(%d) balance = %d, want %d", tt.args, account.balance, before)
			}
		})
	}
}

func TestAccount_Credit_RejectsInactiveAccount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   Money
		fields Account
		name   string
		want   error
	}{
		{
			name: "Rejects an account with no status.",
			args: 50,
			fields: Account{
				balance: 100,
			},
			want: ErrAccountNotActive,
		},
		{
			name: "Rejects a closed account.",
			args: 50,
			fields: Account{
				balance: 100,
				status:  AccountStatusClosed,
			},
			want: ErrAccountNotActive,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := tt.fields
			before := account.balance
			err := account.Credit(tt.args)

			if !errors.Is(err, tt.want) {
				t.Fatalf("Credit(%d) error = %v, want %v", tt.args, err, tt.want)
			}

			if account.balance != before {
				t.Errorf("Credit(%d) balance = %d, want %d", tt.args, account.balance, before)
			}
		})
	}
}

func TestAccount_Credit_RejectsOverflow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   Money
		fields Account
		name   string
		want   error
	}{
		{
			name: "Rejects a credit above the maximum balance.",
			args: 1,
			fields: Account{
				balance: Money(math.MaxInt64),
				status:  AccountStatusActive,
			},
			want: ErrBalanceOverflow,
		},
		{
			name: "Rejects a credit that doubles the maximum balance.",
			args: Money(math.MaxInt64),
			fields: Account{
				balance: Money(math.MaxInt64),
				status:  AccountStatusActive,
			},
			want: ErrBalanceOverflow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := tt.fields
			before := account.balance
			err := account.Credit(tt.args)

			if !errors.Is(err, tt.want) {
				t.Fatalf("Credit(%d) error = %v, want %v", tt.args, err, tt.want)
			}

			if account.balance != before {
				t.Errorf("Credit(%d) balance = %d, want %d", tt.args, account.balance, before)
			}
		})
	}
}

func TestAccount_Credit_AddsAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   Money
		fields Account
		name   string
		want   Money
	}{
		{
			name: "Adds an amount to the balance.",
			args: 200,
			fields: Account{
				balance: 500,
				status:  AccountStatusActive,
			},
			want: 700,
		},
		{
			name: "Adds an amount to a zero balance.",
			args: 100,
			fields: Account{
				status: AccountStatusActive,
			},
			want: 100,
		},
		{
			name: "Adds an amount up to the maximum balance.",
			args: 1,
			fields: Account{
				balance: Money(math.MaxInt64 - 1),
				status:  AccountStatusActive,
			},
			want: Money(math.MaxInt64),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := tt.fields
			err := account.Credit(tt.args)
			if err != nil {
				t.Fatalf("Credit(%d) error = %v, want nil", tt.args, err)
			}

			if account.balance != tt.want {
				t.Errorf("Credit(%d) balance = %d, want %d", tt.args, account.balance, tt.want)
			}
		})
	}
}

func TestAccount_Debit_RejectsNonPositiveAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   Money
		fields Account
		name   string
		want   error
	}{
		{
			name: "Rejects a zero amount.",
			args: 0,
			fields: Account{
				balance: 100,
				status:  AccountStatusActive,
			},
			want: ErrNonPositiveAmount,
		},
		{
			name: "Rejects a negative amount.",
			args: -1,
			fields: Account{
				balance: 100,
				status:  AccountStatusActive,
			},
			want: ErrNonPositiveAmount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := tt.fields
			before := account.balance
			err := account.Debit(tt.args)

			if !errors.Is(err, tt.want) {
				t.Fatalf("Debit(%d) error = %v, want %v", tt.args, err, tt.want)
			}

			if account.balance != before {
				t.Errorf("Debit(%d) balance = %d, want %d", tt.args, account.balance, before)
			}
		})
	}
}

func TestAccount_Debit_RejectsInactiveAccount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   Money
		fields Account
		name   string
		want   error
	}{
		{
			name: "Rejects an account with no status.",
			args: 50,
			fields: Account{
				balance: 100,
			},
			want: ErrAccountNotActive,
		},
		{
			name: "Rejects a closed account.",
			args: 50,
			fields: Account{
				balance: 100,
				status:  AccountStatusClosed,
			},
			want: ErrAccountNotActive,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := tt.fields
			before := account.balance
			err := account.Debit(tt.args)

			if !errors.Is(err, tt.want) {
				t.Fatalf("Debit(%d) error = %v, want %v", tt.args, err, tt.want)
			}

			if account.balance != before {
				t.Errorf("Debit(%d) balance = %d, want %d", tt.args, account.balance, before)
			}
		})
	}
}

func TestAccount_Debit_RejectsAmountAboveBalance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   Money
		fields Account
		name   string
		want   error
	}{
		{
			name: "Rejects an amount above the balance.",
			args: 101,
			fields: Account{
				balance: 100,
				status:  AccountStatusActive,
			},
			want: ErrInsufficientFunds,
		},
		{
			name: "Rejects an amount when the balance is zero.",
			args: 1,
			fields: Account{
				status: AccountStatusActive,
			},
			want: ErrInsufficientFunds,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := tt.fields
			before := account.balance
			err := account.Debit(tt.args)

			if !errors.Is(err, tt.want) {
				t.Fatalf("Debit(%d) error = %v, want %v", tt.args, err, tt.want)
			}

			if account.balance != before {
				t.Errorf("Debit(%d) balance = %d, want %d", tt.args, account.balance, before)
			}
		})
	}
}

// openArgs holds the inputs of OpenAccount.
type openArgs struct {
	companyID      CompanyID
	number         AccountNumber
	openingBalance Money
}

func TestAccountStatus_Validate_ReturnsErrorForInvalidStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args AccountStatus
		name string
		want error
	}{
		{
			name: "Accepts the active status.",
			args: AccountStatusActive,
			want: nil,
		},
		{
			name: "Accepts the closed status.",
			args: AccountStatusClosed,
			want: nil,
		},
		{
			name: "Rejects an empty status.",
			args: "",
			want: ErrInvalidAccountStatus,
		},
		{
			name: "Rejects an unknown status.",
			args: AccountStatus("unknown"),
			want: ErrInvalidAccountStatus,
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

func TestAccount_Validate_ReturnsErrorForInvalidAccount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields Account
		name   string
		want   error
	}{
		{
			name: "Accepts an active account.",
			fields: Account{
				balance:   100,
				companyID: testCompanyID,
				number:    testAccountNumber,
				status:    AccountStatusActive,
			},
			want: nil,
		},
		{
			name: "Accepts a closed account.",
			fields: Account{
				companyID: testCompanyID,
				number:    testAccountNumber,
				status:    AccountStatusClosed,
			},
			want: nil,
		},
		{
			name: "Rejects an empty company ID.",
			fields: Account{
				number: testAccountNumber,
				status: AccountStatusActive,
			},
			want: ErrInvalidCompanyID,
		},
		{
			name: "Rejects an empty account number.",
			fields: Account{
				companyID: testCompanyID,
				status:    AccountStatusActive,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a short account number.",
			fields: Account{
				companyID: testCompanyID,
				number:    AccountNumber("111123452222678"),
				status:    AccountStatusActive,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a non-numeric account number.",
			fields: Account{
				companyID: testCompanyID,
				number:    AccountNumber("111123452222678A"),
				status:    AccountStatusActive,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects an empty status.",
			fields: Account{
				companyID: testCompanyID,
				number:    testAccountNumber,
			},
			want: ErrInvalidAccountStatus,
		},
		{
			name: "Rejects an unknown status.",
			fields: Account{
				companyID: testCompanyID,
				number:    testAccountNumber,
				status:    AccountStatus("unknown"),
			},
			want: ErrInvalidAccountStatus,
		},
		{
			name: "Rejects a negative balance.",
			fields: Account{
				balance:   -1,
				companyID: testCompanyID,
				number:    testAccountNumber,
				status:    AccountStatusActive,
			},
			want: ErrNegativeBalance,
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

func TestAccount_BelongsTo_ReportsOwnership(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   CompanyID
		fields Account
		name   string
		want   bool
	}{
		{
			name: "Reports the owning company.",
			args: testCompanyID,
			fields: Account{
				companyID: testCompanyID,
			},
			want: true,
		},
		{
			name: "Reports another company.",
			args: testCompanyID,
			fields: Account{
				companyID: CompanyID("22222222-2222-4222-8222-222222222222"),
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.fields.BelongsTo(tt.args); res != tt.want {
				t.Errorf("BelongsTo() = %t, want %t", res, tt.want)
			}
		})
	}
}

func TestAccount_OpenAccount_ReturnsActiveAccount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args openArgs
		name string
		want Account
	}{
		{
			name: "Opens an account with an opening balance.",
			args: openArgs{
				companyID:      testCompanyID,
				number:         testAccountNumber,
				openingBalance: 500,
			},
			want: Account{
				balance:   500,
				companyID: testCompanyID,
				number:    testAccountNumber,
				status:    AccountStatusActive,
			},
		},
		{
			name: "Opens an account with a zero balance.",
			args: openArgs{
				companyID: testCompanyID,
				number:    testAccountNumber,
			},
			want: Account{
				companyID: testCompanyID,
				number:    testAccountNumber,
				status:    AccountStatusActive,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := OpenAccount(tt.args.companyID, tt.args.number, tt.args.openingBalance)
			if err != nil {
				t.Fatalf("OpenAccount() error = %v, want nil", err)
			}

			if res != tt.want {
				t.Errorf("OpenAccount() = %+v, want %+v", res, tt.want)
			}
		})
	}
}

func TestAccount_OpenAccount_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args openArgs
		name string
		want error
	}{
		{
			name: "Rejects an empty company ID.",
			args: openArgs{
				number:         testAccountNumber,
				openingBalance: 500,
			},
			want: ErrInvalidCompanyID,
		},
		{
			name: "Rejects an empty account number.",
			args: openArgs{
				companyID:      testCompanyID,
				openingBalance: 500,
			},
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a negative opening balance.",
			args: openArgs{
				companyID:      testCompanyID,
				number:         testAccountNumber,
				openingBalance: -1,
			},
			want: ErrNegativeBalance,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := OpenAccount(tt.args.companyID, tt.args.number, tt.args.openingBalance)
			if !errors.Is(err, tt.want) {
				t.Fatalf("OpenAccount() error = %v, want %v", err, tt.want)
			}

			if res != (Account{}) {
				t.Errorf("OpenAccount() = %+v, want an empty account", res)
			}
		})
	}
}

func TestAccount_Debit_SubtractsAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   Money
		fields Account
		name   string
		want   Money
	}{
		{
			name: "Subtracts an amount below the balance.",
			args: 200,
			fields: Account{
				balance: 500,
				status:  AccountStatusActive,
			},
			want: 300,
		},
		{
			name: "Subtracts the whole balance.",
			args: 500,
			fields: Account{
				balance: 500,
				status:  AccountStatusActive,
			},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := tt.fields
			err := account.Debit(tt.args)
			if err != nil {
				t.Fatalf("Debit(%d) error = %v, want nil", tt.args, err)
			}

			if account.balance != tt.want {
				t.Errorf("Debit(%d) balance = %d, want %d", tt.args, account.balance, tt.want)
			}
		})
	}
}

func TestAccount_Accessors_ReturnStoredFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields Account
		name   string
		want   Account
	}{
		{
			name: "Returns the stored fields.",
			fields: Account{
				balance:   500,
				companyID: testCompanyID,
				number:    testAccountNumber,
				status:    AccountStatusActive,
			},
			want: Account{
				balance:   500,
				companyID: testCompanyID,
				number:    testAccountNumber,
				status:    AccountStatusActive,
			},
		},
		{
			name: "Returns the zero fields.",
			want: Account{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := Account{
				balance:   tt.fields.Balance(),
				companyID: tt.fields.CompanyID(),
				number:    tt.fields.Number(),
				status:    tt.fields.Status(),
			}
			if res != tt.want {
				t.Errorf("accessors = %+v, want %+v", res, tt.want)
			}
		})
	}
}

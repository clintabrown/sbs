package domain

import (
	"errors"
	"math"
	"testing"
)

// moneyArgs holds the inputs of a Money method under test.
type moneyArgs struct {
	amount Money
	money  Money
}

// rangeArgs holds the inputs of Money.ValidateRange.
type rangeArgs struct {
	amount  Money
	maximum Money
	minimum Money
}

func TestMoney_Cents_ReturnsWholeCents(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args moneyArgs
		name string
		want int64
	}{
		{
			name: "Returns a positive amount.",
			args: moneyArgs{money: 12_345},
			want: 12_345,
		},
		{
			name: "Returns a zero amount.",
			args: moneyArgs{money: 0},
			want: 0,
		},
		{
			name: "Returns a negative amount.",
			args: moneyArgs{money: -500},
			want: -500,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.args.money.Cents(); res != tt.want {
				t.Errorf("Cents() = %d, want %d", res, tt.want)
			}
		})
	}
}

func TestMoney_Add_ReturnsSum(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args moneyArgs
		name string
		want Money
	}{
		{
			name: "Returns the sum of positive amounts.",
			args: moneyArgs{money: 100, amount: 250},
			want: 350,
		},
		{
			name: "Returns the sum of a negative and a positive.",
			args: moneyArgs{money: -100, amount: 250},
			want: 150,
		},
		{
			name: "Returns zero for two zero amounts.",
			args: moneyArgs{money: 0, amount: 0},
			want: 0,
		},
		{
			name: "Returns the maximum for the maximum and zero.",
			args: moneyArgs{money: Money(math.MaxInt64), amount: 0},
			want: Money(math.MaxInt64),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.args.money.Add(tt.args.amount)
			if err != nil {
				t.Fatalf("Add(%d) error = %v, want nil", tt.args.amount, err)
			}

			if res != tt.want {
				t.Errorf("Add(%d) = %d, want %d", tt.args.amount, res, tt.want)
			}
		})
	}
}

func TestMoney_Add_RejectsOverflow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args moneyArgs
		name string
		want error
	}{
		{
			name: "Rejects a sum above the maximum.",
			args: moneyArgs{money: Money(math.MaxInt64), amount: 1},
			want: ErrMoneyOverflow,
		},
		{
			name: "Rejects a sum below the minimum.",
			args: moneyArgs{money: Money(math.MinInt64), amount: -1},
			want: ErrMoneyOverflow,
		},
		{
			name: "Rejects a negative sum that overflows.",
			args: moneyArgs{money: -1, amount: Money(math.MinInt64)},
			want: ErrMoneyOverflow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.args.money.Add(tt.args.amount)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Add(%d) error = %v, want %v", tt.args.amount, err, tt.want)
			}

			if res != 0 {
				t.Errorf("Add(%d) = %d, want 0", tt.args.amount, res)
			}
		})
	}
}

func TestMoney_Sub_ReturnsDifference(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args moneyArgs
		name string
		want Money
	}{
		{
			name: "Returns a positive difference.",
			args: moneyArgs{money: 500, amount: 200},
			want: 300,
		},
		{
			name: "Returns a negative difference.",
			args: moneyArgs{money: 100, amount: 250},
			want: -150,
		},
		{
			name: "Returns zero for equal amounts.",
			args: moneyArgs{money: 700, amount: 700},
			want: 0,
		},
		{
			name: "Returns zero for the minimum minus the minimum.",
			args: moneyArgs{money: Money(math.MinInt64), amount: Money(math.MinInt64)},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.args.money.Sub(tt.args.amount)
			if err != nil {
				t.Fatalf("Sub(%d) error = %v, want nil", tt.args.amount, err)
			}

			if res != tt.want {
				t.Errorf("Sub(%d) = %d, want %d", tt.args.amount, res, tt.want)
			}
		})
	}
}

func TestMoney_Sub_RejectsOverflow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args moneyArgs
		name string
		want error
	}{
		{
			name: "Rejects a difference below the minimum.",
			args: moneyArgs{money: Money(math.MinInt64), amount: 1},
			want: ErrMoneyOverflow,
		},
		{
			name: "Rejects a difference above the maximum.",
			args: moneyArgs{money: Money(math.MaxInt64), amount: -1},
			want: ErrMoneyOverflow,
		},
		{
			name: "Rejects zero minus the minimum.",
			args: moneyArgs{money: 0, amount: Money(math.MinInt64)},
			want: ErrMoneyOverflow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := tt.args.money.Sub(tt.args.amount)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Sub(%d) error = %v, want %v", tt.args.amount, err, tt.want)
			}

			if res != 0 {
				t.Errorf("Sub(%d) = %d, want 0", tt.args.amount, res)
			}
		})
	}
}

func TestMoney_IsPositive_ReportsSign(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args moneyArgs
		name string
		want bool
	}{
		{
			name: "Reports a positive amount.",
			args: moneyArgs{money: 1},
			want: true,
		},
		{
			name: "Reports a zero amount.",
			args: moneyArgs{money: 0},
			want: false,
		},
		{
			name: "Reports a negative amount.",
			args: moneyArgs{money: -1},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.args.money.IsPositive(); res != tt.want {
				t.Errorf("IsPositive() = %t, want %t", res, tt.want)
			}
		})
	}
}

func TestMoney_ValidatePositive_RejectsNonPositive(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args moneyArgs
		name string
		want error
	}{
		{
			name: "Accepts a positive amount.",
			args: moneyArgs{money: 1},
			want: nil,
		},
		{
			name: "Rejects a zero amount.",
			args: moneyArgs{money: 0},
			want: ErrNonPositiveAmount,
		},
		{
			name: "Rejects a negative amount.",
			args: moneyArgs{money: -1},
			want: ErrNonPositiveAmount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.args.money.ValidatePositive()
			if !errors.Is(err, tt.want) {
				t.Fatalf("ValidatePositive() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestMoney_ValidateRange_ReturnsErrorForOutOfRange(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args rangeArgs
		name string
		want error
	}{
		{
			name: "Accepts an amount inside the range.",
			args: rangeArgs{amount: 500, minimum: 100, maximum: 1000},
			want: nil,
		},
		{
			name: "Accepts the minimum amount.",
			args: rangeArgs{amount: 100, minimum: 100, maximum: 1000},
			want: nil,
		},
		{
			name: "Accepts the maximum amount.",
			args: rangeArgs{amount: 1000, minimum: 100, maximum: 1000},
			want: nil,
		},
		{
			name: "Rejects an amount below the minimum.",
			args: rangeArgs{amount: 99, minimum: 100, maximum: 1000},
			want: ErrAmountTooSmall,
		},
		{
			name: "Rejects an amount above the maximum.",
			args: rangeArgs{amount: 1001, minimum: 100, maximum: 1000},
			want: ErrAmountTooLarge,
		},
		{
			name: "Rejects a minimum above the maximum.",
			args: rangeArgs{amount: 500, minimum: 1000, maximum: 100},
			want: ErrInvalidRange,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.args.amount.ValidateRange(tt.args.minimum, tt.args.maximum)
			if !errors.Is(err, tt.want) {
				t.Fatalf("ValidateRange() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestMoney_ParseMoney_ReturnsAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args string
		name string
		want Money
	}{
		{
			name: "Parses two decimal places.",
			args: "500.00",
			want: 50000,
		},
		{
			name: "Parses one decimal place.",
			args: "25.6",
			want: 2560,
		},
		{
			name: "Parses whole dollars.",
			args: "100",
			want: 10000,
		},
		{
			name: "Parses zero.",
			args: "0",
			want: 0,
		},
		{
			name: "Parses one cent.",
			args: "0.01",
			want: 1,
		},
		{
			name: "Parses a negative amount.",
			args: "-12.34",
			want: -1234,
		},
		{
			name: "Parses a positive sign.",
			args: "+12.34",
			want: 1234,
		},
		{
			name: "Parses leading zeros.",
			args: "0001.20",
			want: 120,
		},
		{
			name: "Parses the maximum amount.",
			args: "92233720368547758.07",
			want: Money(math.MaxInt64),
		},
		{
			name: "Parses the minimum amount.",
			args: "-92233720368547758.08",
			want: Money(math.MinInt64),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := ParseMoney(tt.args)
			if err != nil {
				t.Fatalf("ParseMoney(%q) error = %v, want nil", tt.args, err)
			}

			if res != tt.want {
				t.Errorf("ParseMoney(%q) = %d, want %d", tt.args, res, tt.want)
			}
		})
	}
}

func TestMoney_ParseMoney_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args string
		name string
		want error
	}{
		{
			name: "Rejects an empty value.",
			args: "",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects a sign without digits.",
			args: "-",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects a dot without digits.",
			args: ".",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects a fraction without a whole part.",
			args: ".5",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects a whole part without a fraction.",
			args: "1.",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects three decimal places.",
			args: "1.234",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects thousands separators.",
			args: "1,000.00",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects letters.",
			args: "abc",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects a space.",
			args: "1 00",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects two signs.",
			args: "--1",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects an exponent.",
			args: "1e2",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects an amount above the maximum.",
			args: "92233720368547758.08",
			want: ErrInvalidAmount,
		},
		{
			name: "Rejects an amount below the minimum.",
			args: "-92233720368547758.09",
			want: ErrInvalidAmount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := ParseMoney(tt.args)
			if !errors.Is(err, tt.want) {
				t.Fatalf("ParseMoney(%q) error = %v, want %v", tt.args, err, tt.want)
			}

			if res != 0 {
				t.Errorf("ParseMoney(%q) = %d, want 0", tt.args, res)
			}
		})
	}
}

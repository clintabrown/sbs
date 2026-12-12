package domain

import (
	"errors"
	"testing"
)

func TestAccountNumber_String_ReturnsText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args AccountNumber
		name string
		want string
	}{
		{
			name: "Returns the account number.",
			args: AccountNumber("1111234522226789"),
			want: "1111234522226789",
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

func TestAccountNumber_Validate_ReturnsErrorForInvalidNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args AccountNumber
		name string
		want error
	}{
		{
			name: "Accepts a sixteen digit number.",
			args: AccountNumber("1111234522226789"),
			want: nil,
		},
		{
			name: "Rejects an empty value.",
			args: "",
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects fifteen digits.",
			args: AccountNumber("111123452222678"),
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a letter.",
			args: AccountNumber("111123452222678A"),
			want: ErrInvalidAccountNumber,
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

func TestAccountNumber_ParseAccountNumber_AcceptsSixteenDigits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args string
		name string
		want AccountNumber
	}{
		{
			name: "Accepts a sixteen digit number.",
			args: "1111234522226789",
			want: AccountNumber("1111234522226789"),
		},
		{
			name: "Accepts leading zeros.",
			args: "0000000000000001",
			want: AccountNumber("0000000000000001"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := ParseAccountNumber(tt.args)
			if err != nil {
				t.Fatalf("ParseAccountNumber(%q) error = %v", tt.args, err)
			}

			if res != tt.want {
				t.Errorf("ParseAccountNumber(%q) = %q, want %q", tt.args, res, tt.want)
			}
		})
	}
}

func TestAccountNumber_ParseAccountNumber_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args string
		name string
		want error
	}{
		{
			name: "Rejects an empty value.",
			args: "",
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects fifteen digits.",
			args: "111123452222678",
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects seventeen digits.",
			args: "11112345222267890",
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a letter.",
			args: "111123452222678A",
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a space.",
			args: "111123452222 6789",
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects a sign.",
			args: "+1111234522226789",
			want: ErrInvalidAccountNumber,
		},
		{
			name: "Rejects non ASCII digits.",
			args: "11112345222267١",
			want: ErrInvalidAccountNumber,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := ParseAccountNumber(tt.args)

			if !errors.Is(err, tt.want) {
				t.Fatalf("ParseAccountNumber(%q) error = %v, want %v", tt.args, err, tt.want)
			}

			if res != "" {
				t.Errorf("ParseAccountNumber(%q) = %q, want empty", tt.args, res)
			}
		})
	}
}

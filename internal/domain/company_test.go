package domain

import (
	"errors"
	"testing"
)

const testCompanyID = CompanyID("11111111-1111-4111-8111-111111111111")

func TestCompanyID_String_ReturnsText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args CompanyID
		name string
		want string
	}{
		{
			name: "Returns the company ID.",
			args: testCompanyID,
			want: "11111111-1111-4111-8111-111111111111",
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

func TestCompanyID_Validate_RejectsInvalidID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args CompanyID
		name string
		want error
	}{
		{
			name: "Accepts a company ID.",
			args: testCompanyID,
			want: nil,
		},
		{
			name: "Rejects an empty company ID.",
			args: "",
			want: ErrInvalidCompanyID,
		},
		{
			name: "Rejects a whitespace company ID.",
			args: " ",
			want: ErrInvalidCompanyID,
		},
		{
			name: "Rejects a company ID with the wrong length.",
			args: CompanyID("11111111-1111-4111-8111-11111111111"),
			want: ErrInvalidCompanyID,
		},
		{
			name: "Rejects a company ID with a misplaced hyphen.",
			args: CompanyID("1111111-11111-4111-8111-111111111111"),
			want: ErrInvalidCompanyID,
		},
		{
			name: "Rejects a company ID with a non-hex character.",
			args: CompanyID("11111111-1111-4111-8111-11111111111g"),
			want: ErrInvalidCompanyID,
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

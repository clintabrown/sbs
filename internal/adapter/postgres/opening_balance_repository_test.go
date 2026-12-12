package postgres

import (
	"errors"
	"testing"

	"github.com/clintabrown/sbs/internal/domain"
	"github.com/lib/pq"
)

func TestInsertAccountError_MapsDuplicateKey(t *testing.T) {
	t.Parallel()

	number := domain.AccountNumber("1111234522226789")

	tests := []struct {
		args error
		name string
		want error
	}{
		{
			name: "Reports a duplicate account.",
			args: &pq.Error{Code: uniqueViolation},
			want: domain.ErrAccountExists,
		},
		{
			name: "Keeps another error.",
			args: errors.New("disk is full"),
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := insertAccountError(number, tt.args)
			if tt.want == nil {
				if errors.Is(res, domain.ErrAccountExists) {
					t.Errorf("insertAccountError() = %v, want another error", res)
				}
				return
			}

			if !errors.Is(res, tt.want) {
				t.Errorf("insertAccountError() = %v, want %v", res, tt.want)
			}
		})
	}
}

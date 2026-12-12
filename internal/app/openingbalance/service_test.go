package openingbalance

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
)

const testCompanyID = domain.CompanyID("11111111-1111-4111-8111-111111111111")

// fakeLoader records the call and returns a fixed error.
type fakeLoader struct {
	balances  []domain.OpeningBalance
	called    bool
	companyID domain.CompanyID
	err       error
}

func (f *fakeLoader) Load(_ context.Context, companyID domain.CompanyID, balances []domain.OpeningBalance) error {
	f.called = true
	f.companyID = companyID
	f.balances = balances

	return f.err
}

// mustOpeningBalance returns an Opening balance or fails the test.
func mustOpeningBalance(t *testing.T, accountNumber domain.AccountNumber, amount domain.Money) domain.OpeningBalance {
	t.Helper()

	balance, err := domain.NewOpeningBalance(accountNumber, amount)
	if err != nil {
		t.Fatalf("new opening balance: %v", err)
	}

	return balance
}

func TestService_Load_LoadsOpeningBalances(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			input string
		}
		fields struct {
			err error
		}
		name string
		want struct {
			balances []domain.OpeningBalance
			err      error
			loaded   int
			row      int
		}
	}{
		{
			name: "Loads every row in file order.",
			args: struct {
				input string
			}{input: "1111234522226789,5000.00\n1111234522221234,10000.00\n"},
			want: struct {
				balances []domain.OpeningBalance
				err      error
				loaded   int
				row      int
			}{
				balances: []domain.OpeningBalance{
					mustOpeningBalance(t, "1111234522226789", 500000),
					mustOpeningBalance(t, "1111234522221234", 1000000),
				},
				loaded: 2,
			},
		},
		{
			name: "Returns the row number of an invalid row.",
			args: struct {
				input string
			}{input: "1111234522226789,5000.00\nbad,10000.00\n"},
			want: struct {
				balances []domain.OpeningBalance
				err      error
				loaded   int
				row      int
			}{err: domain.ErrInvalidAccountNumber, row: 2},
		},
		{
			name: "Returns an empty file error.",
			args: struct {
				input string
			}{input: ""},
			want: struct {
				balances []domain.OpeningBalance
				err      error
				loaded   int
				row      int
			}{err: csvfile.ErrEmptyFile},
		},
		{
			name: "Returns the loader error.",
			args: struct {
				input string
			}{input: "1111234522226789,5000.00\n"},
			fields: struct {
				err error
			}{err: domain.ErrAccountExists},
			want: struct {
				balances []domain.OpeningBalance
				err      error
				loaded   int
				row      int
			}{
				balances: []domain.OpeningBalance{
					mustOpeningBalance(t, "1111234522226789", 500000),
				},
				err: domain.ErrAccountExists,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			loader := &fakeLoader{err: tt.fields.err}
			service := NewService(loader, 100)

			res, err := service.Load(context.Background(), testCompanyID, strings.NewReader(tt.args.input))
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("Load() error = %v, want %v", err, tt.want.err)
			}

			if res.Loaded != tt.want.loaded {
				t.Errorf("Load() loaded = %d, want %d", res.Loaded, tt.want.loaded)
			}

			var fileErr *csvfile.Error
			if errors.As(err, &fileErr) && fileErr.Row != tt.want.row {
				t.Errorf("Load() row = %d, want %d", fileErr.Row, tt.want.row)
			}

			if !reflect.DeepEqual(loader.balances, tt.want.balances) {
				t.Errorf("Load() balances = %v, want %v", loader.balances, tt.want.balances)
			}

			if loader.called && loader.companyID != testCompanyID {
				t.Errorf("Load() company = %s, want %s", loader.companyID, testCompanyID)
			}
		})
	}
}

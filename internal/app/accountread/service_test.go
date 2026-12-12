package accountread

import (
	"context"
	"errors"
	"testing"

	"github.com/clintabrown/sbs/internal/domain"
)

const testCompanyID = domain.CompanyID("11111111-1111-4111-8111-111111111111")

// errStore is a failure of the store.
var errStore = errors.New("database is down")

// getArgs is the request of one Get test case.
type getArgs struct {
	number domain.AccountNumber
}

// getFields is the store state of one Get test case.
type getFields struct {
	account domain.Account
	err     error
}

// getWant is the expected result of one Get test case.
type getWant struct {
	account domain.Account
	err     error
}

// listArgs is the request of one List test case.
type listArgs struct {
	after domain.AccountNumber
	limit int
}

// listFields is the store state of one List test case.
type listFields struct {
	accounts []domain.Account
	err      error
}

// listWant is the expected result of one List test case.
type listWant struct {
	accounts []domain.Account
	after    domain.AccountNumber
	err      error
	hasMore  bool
	limit    int
}

// testAccount returns an Account for the tests.
func testAccount(t *testing.T, number domain.AccountNumber, balance domain.Money) domain.Account {
	t.Helper()

	account, err := domain.OpenAccount(testCompanyID, number, balance)
	if err != nil {
		t.Fatalf("open account: %v", err)
	}

	return account
}

// fakeStore records the calls of the service.
type fakeStore struct {
	account  domain.Account
	accounts []domain.Account
	after    domain.AccountNumber
	getErr   error
	limit    int
	listErr  error
	number   domain.AccountNumber
}

func (f *fakeStore) GetForCompany(_ context.Context, _ domain.CompanyID, number domain.AccountNumber) (domain.Account, error) {
	f.number = number

	return f.account, f.getErr
}

func (f *fakeStore) ListByCompany(_ context.Context, _ domain.CompanyID, limit int, after domain.AccountNumber) ([]domain.Account, error) {
	f.after = after
	f.limit = limit

	return f.accounts, f.listErr
}

func TestService_Get_ReturnsAccount(t *testing.T) {
	t.Parallel()

	number := domain.AccountNumber("1111234522226789")
	account := testAccount(t, number, 1000)

	tests := []struct {
		args   getArgs
		fields getFields
		name   string
		want   getWant
	}{
		{
			name:   "Returns the account.",
			args:   getArgs{number: number},
			fields: getFields{account: account},
			want:   getWant{account: account},
		},
		{
			name:   "Returns a not found error.",
			args:   getArgs{number: number},
			fields: getFields{err: ErrNotFound},
			want:   getWant{err: ErrNotFound},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &fakeStore{account: tt.fields.account, getErr: tt.fields.err}
			service := NewService(store)

			res, err := service.Get(context.Background(), testCompanyID, tt.args.number)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("Get() error = %v, want %v", err, tt.want.err)
			}
			if res != tt.want.account {
				t.Errorf("Get() account = %v, want %v", res, tt.want.account)
			}
			if store.number != tt.args.number {
				t.Errorf("GetForCompany() number = %s, want %s", store.number, tt.args.number)
			}
		})
	}
}

func TestService_List_ReturnsPage(t *testing.T) {
	t.Parallel()

	first := testAccount(t, domain.AccountNumber("1111234522226789"), 100)
	second := testAccount(t, domain.AccountNumber("1212343433335665"), 200)
	third := testAccount(t, domain.AccountNumber("3212343433335755"), 300)

	tests := []struct {
		args   listArgs
		fields listFields
		name   string
		want   listWant
	}{
		{
			name: "Returns an empty page.",
			args: listArgs{limit: 10},
			want: listWant{limit: 11},
		},
		{
			name:   "Returns a page with more accounts.",
			args:   listArgs{after: first.Number(), limit: 2},
			fields: listFields{accounts: []domain.Account{second, third, first}},
			want: listWant{
				accounts: []domain.Account{second, third},
				after:    first.Number(),
				hasMore:  true,
				limit:    3,
			},
		},
		{
			name:   "Returns the last page.",
			args:   listArgs{limit: 2},
			fields: listFields{accounts: []domain.Account{first, second}},
			want: listWant{
				accounts: []domain.Account{first, second},
				limit:    3,
			},
		},
		{
			name: "Rejects a zero limit.",
			args: listArgs{limit: 0},
			want: listWant{err: ErrInvalidArgument},
		},
		{
			name:   "Returns a store error.",
			args:   listArgs{limit: 10},
			fields: listFields{err: errStore},
			want:   listWant{err: errStore, limit: 11},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &fakeStore{accounts: tt.fields.accounts, listErr: tt.fields.err}
			service := NewService(store)

			res, err := service.List(context.Background(), testCompanyID, tt.args.limit, tt.args.after)
			assertList(t, res, err, store, tt.want)
		})
	}
}

// assertList checks the result of a List call.
func assertList(t *testing.T, res Page, err error, store *fakeStore, want listWant) {
	t.Helper()

	if want.err != nil {
		if !errors.Is(err, want.err) {
			t.Fatalf("List() error = %v, want %v", err, want.err)
		}
		return
	}

	if err != nil {
		t.Fatalf("List() error = %v, want nil", err)
	}

	if res.HasMore != want.hasMore {
		t.Errorf("List() has more = %v, want %v", res.HasMore, want.hasMore)
	}

	if len(res.Accounts) != len(want.accounts) {
		t.Fatalf("List() accounts = %d, want %d", len(res.Accounts), len(want.accounts))
	}

	for i := range res.Accounts {
		if res.Accounts[i] != want.accounts[i] {
			t.Errorf("List() account %d = %v, want %v", i, res.Accounts[i], want.accounts[i])
		}
	}

	if store.after != want.after {
		t.Errorf("ListByCompany() after = %s, want %s", store.after, want.after)
	}

	if store.limit != want.limit {
		t.Errorf("ListByCompany() limit = %d, want %d", store.limit, want.limit)
	}
}

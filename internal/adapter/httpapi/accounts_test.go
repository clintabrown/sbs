package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/clintabrown/sbs/internal/app/accountread"
	"github.com/clintabrown/sbs/internal/domain"
)

// accountsArgs is the request of one test case.
type accountsArgs struct {
	path string
}

// accountsCase is one case of an Account handler test.
type accountsCase struct {
	args   accountsArgs
	fields accountsFields
	name   string
	want   accountsWant
}

// accountsFields is the reader state of one test case.
type accountsFields struct {
	account domain.Account
	getErr  error
	listErr error
	page    accountread.Page
}

// accountsWant is the expected response of one test case.
type accountsWant struct {
	account    *accountResponse
	after      domain.AccountNumber
	items      []accountResponse
	limit      int
	nextCursor *string
	status     int
	title      string
}

// fakeAccounts records the calls of the handlers.
type fakeAccounts struct {
	account   domain.Account
	after     domain.AccountNumber
	getCalls  int
	getErr    error
	limit     int
	listCalls int
	listErr   error
	number    domain.AccountNumber
	page      accountread.Page
}

func (f *fakeAccounts) Get(_ context.Context, _ domain.CompanyID, number domain.AccountNumber) (domain.Account, error) {
	f.getCalls++
	f.number = number

	return f.account, f.getErr
}

func (f *fakeAccounts) List(_ context.Context, _ domain.CompanyID, limit int, after domain.AccountNumber) (accountread.Page, error) {
	f.listCalls++
	f.after = after
	f.limit = limit

	return f.page, f.listErr
}

// newAccountsServer creates a test server for the Account endpoints.
func newAccountsServer(t *testing.T, reader AccountReader) *httptest.Server {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(Options{
		Accounts:      reader,
		Addr:          ":0",
		Authenticator: fakeAuthenticator{companyID: testCompanyID},
		Logger:        logger,
		Readiness:     fakeReadiness{},
	})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	return ts
}

// newTestAccount returns an Account for the tests.
func newTestAccount(t *testing.T, number domain.AccountNumber, balance domain.Money) domain.Account {
	t.Helper()

	account, err := domain.OpenAccount(testCompanyID, number, balance)
	if err != nil {
		t.Fatalf("open account: %v", err)
	}

	return account
}

// fakeAccountsFrom returns a fake reader with the state of a case.
func fakeAccountsFrom(fields accountsFields) *fakeAccounts {
	return &fakeAccounts{
		account: fields.account,
		getErr:  fields.getErr,
		listErr: fields.listErr,
		page:    fields.page,
	}
}

// doAccountsRequest sends a GET request to the Account endpoints and returns the response.
func doAccountsRequest(t *testing.T, reader AccountReader, path string) *http.Response {
	t.Helper()

	ts := newAccountsServer(t, reader)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+path, nil) //nolint:gosec // test server URL
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer test")

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	return resp
}

func TestHandleAccount_ReturnsAccount(t *testing.T) {
	t.Parallel()

	account := newTestAccount(t, domain.AccountNumber("1111234522226789"), 100)

	tests := []accountsCase{
		{
			name: "Returns the account.",
			args: accountsArgs{path: "/v0/accounts/" + account.Number().String()},
			fields: accountsFields{
				account: account,
			},
			want: accountsWant{
				account: &accountResponse{
					AccountNumber: account.Number().String(),
					Balance:       moneyResponse{AmountCents: 100, Currency: currencyAUD},
					Status:        string(domain.AccountStatusActive),
				},
				status: http.StatusOK,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeAccountsFrom(tt.fields)
			resp := doAccountsRequest(t, reader, tt.args.path)

			assertAccountResponse(t, resp, tt.want)

			if reader.getCalls != 1 {
				t.Errorf("Get() calls = %d, want 1", reader.getCalls)
			}
			if reader.number != account.Number() {
				t.Errorf("Get() number = %s, want %s", reader.number, account.Number())
			}
		})
	}
}

func TestHandleAccount_WritesNotFound(t *testing.T) {
	t.Parallel()

	tests := []accountsCase{
		{
			name: "Writes a not found problem.",
			args: accountsArgs{path: "/v0/accounts/1111234522226789"},
			fields: accountsFields{
				getErr: accountread.ErrNotFound,
			},
			want: accountsWant{
				status: http.StatusNotFound,
				title:  "Not found",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeAccountsFrom(tt.fields)
			resp := doAccountsRequest(t, reader, tt.args.path)

			assertAccountResponse(t, resp, tt.want)

			if reader.getCalls != 1 {
				t.Errorf("Get() calls = %d, want 1", reader.getCalls)
			}
		})
	}
}

func TestHandleAccount_WritesInternalError(t *testing.T) {
	t.Parallel()

	tests := []accountsCase{
		{
			name: "Writes an internal error problem.",
			args: accountsArgs{path: "/v0/accounts/1111234522226789"},
			fields: accountsFields{
				getErr: errors.New("database is down"),
			},
			want: accountsWant{
				status: http.StatusInternalServerError,
				title:  "Internal error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeAccountsFrom(tt.fields)
			resp := doAccountsRequest(t, reader, tt.args.path)

			assertAccountResponse(t, resp, tt.want)

			if reader.getCalls != 1 {
				t.Errorf("Get() calls = %d, want 1", reader.getCalls)
			}
		})
	}
}

func TestHandleAccounts_ReturnsPage(t *testing.T) {
	t.Parallel()

	first := newTestAccount(t, domain.AccountNumber("1111234522226789"), 100)
	second := newTestAccount(t, domain.AccountNumber("1212343433335665"), 200)

	tests := []accountsCase{
		{
			name: "Returns a page with a next cursor.",
			args: accountsArgs{path: "/v0/accounts?limit=2"},
			fields: accountsFields{
				page: accountread.Page{Accounts: []domain.Account{first, second}, HasMore: true},
			},
			want: accountsWant{
				items: []accountResponse{
					newAccountResponse(first),
					newAccountResponse(second),
				},
				limit:      2,
				nextCursor: cursorFor(second.Number().String()),
				status:     http.StatusOK,
			},
		},
		{
			name: "Returns a page after a cursor.",
			args: accountsArgs{path: "/v0/accounts?limit=5&cursor=" + encodeTestCursor(first.Number().String())},
			fields: accountsFields{
				page: accountread.Page{Accounts: []domain.Account{second}},
			},
			want: accountsWant{
				after:  first.Number(),
				items:  []accountResponse{newAccountResponse(second)},
				limit:  5,
				status: http.StatusOK,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeAccountsFrom(tt.fields)
			resp := doAccountsRequest(t, reader, tt.args.path)

			assertAccountListResponse(t, resp, tt.want)

			if reader.listCalls != 1 {
				t.Errorf("List() calls = %d, want 1", reader.listCalls)
			}
			if reader.limit != tt.want.limit {
				t.Errorf("List() limit = %d, want %d", reader.limit, tt.want.limit)
			}
			if reader.after != tt.want.after {
				t.Errorf("List() after = %s, want %s", reader.after, tt.want.after)
			}
		})
	}
}

func TestHandleAccounts_RejectsInvalidQuery(t *testing.T) {
	t.Parallel()

	tests := []accountsCase{
		{
			name: "Rejects a limit above the maximum.",
			args: accountsArgs{path: "/v0/accounts?limit=1001"},
			want: accountsWant{
				status: http.StatusBadRequest,
				title:  "Invalid limit",
			},
		},
		{
			name: "Rejects a cursor that is not base64.",
			args: accountsArgs{path: "/v0/accounts?cursor=***"},
			want: accountsWant{
				status: http.StatusBadRequest,
				title:  "Invalid cursor",
			},
		},
		{
			name: "Rejects a cursor that is not an account number.",
			args: accountsArgs{path: "/v0/accounts?cursor=" + encodeTestCursor("123")},
			want: accountsWant{
				status: http.StatusBadRequest,
				title:  "Invalid cursor",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeAccountsFrom(tt.fields)
			resp := doAccountsRequest(t, reader, tt.args.path)

			assertAccountListResponse(t, resp, tt.want)

			if reader.listCalls != 0 {
				t.Errorf("List() calls = %d, want 0", reader.listCalls)
			}
		})
	}
}

func TestHandleAccounts_WritesInternalError(t *testing.T) {
	t.Parallel()

	tests := []accountsCase{
		{
			name: "Writes an internal error problem.",
			args: accountsArgs{path: "/v0/accounts"},
			fields: accountsFields{
				listErr: errors.New("database is down"),
			},
			want: accountsWant{
				status: http.StatusInternalServerError,
				title:  "Internal error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeAccountsFrom(tt.fields)
			resp := doAccountsRequest(t, reader, tt.args.path)

			assertAccountListResponse(t, resp, tt.want)

			if reader.listCalls != 1 {
				t.Errorf("List() calls = %d, want 1", reader.listCalls)
			}
		})
	}
}

// assertAccountResponse checks the status and the body of an Account response.
func assertAccountResponse(t *testing.T, resp *http.Response, want accountsWant) {
	t.Helper()

	if !assertAccountsResponse(t, resp, want) {
		return
	}

	var body accountResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode account: %v", err)
	}

	if !reflect.DeepEqual(&body, want.account) {
		t.Errorf("account = %v, want %v", body, want.account)
	}
}

// assertAccountListResponse checks the status and the body of an Account list response.
func assertAccountListResponse(t *testing.T, resp *http.Response, want accountsWant) {
	t.Helper()

	if !assertAccountsResponse(t, resp, want) {
		return
	}

	var body accountListResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode accounts: %v", err)
	}

	if !reflect.DeepEqual(body.Items, want.items) {
		t.Errorf("items = %v, want %v", body.Items, want.items)
	}

	if !reflect.DeepEqual(body.NextCursor, want.nextCursor) {
		t.Errorf("next cursor = %v, want %v", body.NextCursor, want.nextCursor)
	}
}

// assertAccountsResponse checks the status and, for a problem, the title.
// It reports whether the response has a JSON body.
func assertAccountsResponse(t *testing.T, resp *http.Response, want accountsWant) bool {
	t.Helper()

	if resp.StatusCode != want.status {
		t.Errorf("status = %d, want %d", resp.StatusCode, want.status)
	}

	if want.title != "" {
		assertProblemTitle(t, resp, want.title)
		return false
	}

	assertJSONContentType(t, resp)

	return true
}

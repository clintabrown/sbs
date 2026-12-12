package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/clintabrown/sbs/internal/app/openingbalance"
	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
)

// openingBalancesArgs is the request of one test case.
type openingBalancesArgs struct {
	body        string
	contentType string
	method      string
	path        string
}

// openingBalancesFields is the loader state of one test case.
type openingBalancesFields struct {
	err    error
	result openingbalance.Result
}

// openingBalancesWant is the expected response of one test case.
type openingBalancesWant struct {
	hasBody bool
	loaded  int
	row     int
	status  int
	title   string
}

// fakeOpeningBalances records the load and returns a fixed result.
type fakeOpeningBalances struct {
	body      string
	called    bool
	companyID domain.CompanyID
	err       error
	result    openingbalance.Result
}

func (f *fakeOpeningBalances) Load(_ context.Context, companyID domain.CompanyID, file io.Reader) (openingbalance.Result, error) {
	f.called = true
	f.companyID = companyID

	body, err := io.ReadAll(file)
	if err != nil {
		return openingbalance.Result{}, err
	}
	f.body = string(body)

	return f.result, f.err
}

func newOpeningBalancesServer(t *testing.T, loader OpeningBalanceLoader) *httptest.Server {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(Options{
		Addr:            ":0",
		Authenticator:   fakeAuthenticator{companyID: testCompanyID},
		Logger:          logger,
		MaxUploadBytes:  testUploadSize,
		OpeningBalances: loader,
		Readiness:       fakeReadiness{},
	})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	return ts
}

func TestOpeningBalances(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   openingBalancesArgs
		fields openingBalancesFields
		name   string
		want   openingBalancesWant
	}{
		{
			name: "Loads a valid file.",
			args: openingBalancesArgs{
				body:        "1111234522226789,5000.00\n",
				contentType: "text/csv",
				method:      http.MethodPost,
				path:        "/v0/opening-balances",
			},
			fields: openingBalancesFields{result: openingbalance.Result{Loaded: 1}},
			want:   openingBalancesWant{hasBody: true, loaded: 1, status: http.StatusOK},
		},
		{
			name: "Returns the row number of an invalid row.",
			args: openingBalancesArgs{
				body:        "1111234522226789,5000.00\nbad,1.00\n",
				contentType: "text/csv",
				method:      http.MethodPost,
				path:        "/v0/opening-balances",
			},
			fields: openingBalancesFields{err: &csvfile.Error{Err: domain.ErrInvalidAccountNumber, Row: 2}},
			want:   openingBalancesWant{hasBody: true, row: 2, status: http.StatusUnprocessableEntity, title: "Invalid file"},
		},
		{
			name: "Returns a conflict for an existing account.",
			args: openingBalancesArgs{
				body:        "1111234522226789,5000.00\n",
				contentType: "text/csv",
				method:      http.MethodPost,
				path:        "/v0/opening-balances",
			},
			fields: openingBalancesFields{err: domain.ErrAccountExists},
			want:   openingBalancesWant{hasBody: true, status: http.StatusConflict, title: "Account already exists"},
		},
		{
			name: "Rejects a file above the upload limit.",
			args: openingBalancesArgs{
				body:        "1111234522226789,5000.00\n",
				contentType: "text/csv",
				method:      http.MethodPost,
				path:        "/v0/opening-balances",
			},
			fields: openingBalancesFields{err: &csvfile.Error{Err: &http.MaxBytesError{Limit: testUploadSize}}},
			want:   openingBalancesWant{hasBody: true, status: http.StatusRequestEntityTooLarge, title: "File too large"},
		},
		{
			name: "Rejects another content type.",
			args: openingBalancesArgs{
				body:        "{}",
				contentType: "application/json",
				method:      http.MethodPost,
				path:        "/v0/opening-balances",
			},
			want: openingBalancesWant{hasBody: true, status: http.StatusUnsupportedMediaType, title: "Unsupported media type"},
		},
		{
			name: "Returns an internal error for an unknown failure.",
			args: openingBalancesArgs{
				body:        "1111234522226789,5000.00\n",
				contentType: "text/csv",
				method:      http.MethodPost,
				path:        "/v0/opening-balances",
			},
			fields: openingBalancesFields{err: errors.New("database is down")},
			want:   openingBalancesWant{hasBody: true, status: http.StatusInternalServerError, title: "Internal error"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			loader := &fakeOpeningBalances{err: tt.fields.err, result: tt.fields.result}
			ts := newOpeningBalancesServer(t, loader)

			req, err := http.NewRequestWithContext(context.Background(), tt.args.method, ts.URL+tt.args.path, strings.NewReader(tt.args.body)) //nolint:gosec // test server URL
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			req.Header.Set("Authorization", "Bearer test")
			req.Header.Set("Content-Type", tt.args.contentType)

			resp, err := ts.Client().Do(req)
			if err != nil {
				t.Fatalf("%s %s: %v", tt.args.method, tt.args.path, err)
			}
			defer func() { _ = resp.Body.Close() }()

			assertOpeningBalances(t, resp, tt.want)
		})
	}
}

// assertOpeningBalances checks the response of an Opening balance request.
func assertOpeningBalances(t *testing.T, resp *http.Response, want openingBalancesWant) {
	t.Helper()

	if resp.StatusCode != want.status {
		t.Errorf("status = %d, want %d", resp.StatusCode, want.status)
	}

	if !want.hasBody {
		return
	}

	assertContentType(t, resp, want.status)
	if want.status == http.StatusOK {
		assertLoaded(t, resp, want.loaded)
		return
	}

	assertProblem(t, resp, want)
}

// assertContentType checks the response media type.
func assertContentType(t *testing.T, resp *http.Response, status int) {
	t.Helper()

	want := "application/json"
	if status != http.StatusOK {
		want = "application/problem+json"
	}

	if res := resp.Header.Get("Content-Type"); res != want {
		t.Errorf("Content-Type = %q, want %q", res, want)
	}
}

// assertLoaded checks a successful Opening balance response.
func assertLoaded(t *testing.T, resp *http.Response, want int) {
	t.Helper()

	var body openingBalancesResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	if body.Loaded != want {
		t.Errorf("loaded = %d, want %d", body.Loaded, want)
	}
}

// assertProblem checks a Problem Details response.
func assertProblem(t *testing.T, resp *http.Response, want openingBalancesWant) {
	t.Helper()

	var body problem
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode problem: %v", err)
	}

	if body.Row != want.row {
		t.Errorf("row = %d, want %d", body.Row, want.row)
	}
	if body.Title != want.title {
		t.Errorf("title = %q, want %q", body.Title, want.title)
	}
}

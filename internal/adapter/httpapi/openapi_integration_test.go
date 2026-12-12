//go:build integration

package httpapi

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/clintabrown/sbs/api"
	"github.com/clintabrown/sbs/internal/adapter/postgres"
	"github.com/clintabrown/sbs/internal/app/accountread"
	"github.com/clintabrown/sbs/internal/app/transferread"
	"github.com/clintabrown/sbs/internal/domain"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/jmoiron/sqlx"
)

// defaultTestDSN is the development database of the compose stack.
//
//nolint:gosec // test credential
const defaultTestDSN = "postgres://sbs:sbs@localhost:5432/sbs?sslmode=disable"

// defaultServiceTestDSN is the development database with the service role.
//
//nolint:gosec // test credential
const defaultServiceTestDSN = "postgres://sbs_service:sbs_service@localhost:5432/sbs?sslmode=disable"

// openTestDB opens the test database from the environment or the default DSN.
func openTestDB(t *testing.T, env, dsn string) *sqlx.DB {
	t.Helper()

	if value := os.Getenv(env); value != "" {
		dsn = value
	}

	db, err := postgres.Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// newCompany creates a Company with a unique name.
func newCompany(t *testing.T, db *sqlx.DB) postgres.Company {
	t.Helper()

	name := fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano())
	company, err := postgres.NewCompanyRepository(db).Create(context.Background(), name)
	if err != nil {
		t.Fatalf("create company: %v", err)
	}

	return company
}

// newAccountNumber returns a random 16 digit account number.
func newAccountNumber(t *testing.T) domain.AccountNumber {
	t.Helper()

	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatalf("read random account number: %v", err)
	}

	value := new(big.Int).SetBytes(raw[:]).Uint64() % 10_000_000_000_000_000
	number, err := domain.ParseAccountNumber(fmt.Sprintf("%016d", value))
	if err != nil {
		t.Fatalf("parse account number: %v", err)
	}

	return number
}

// newAccount creates an Account with a balance.
func newAccount(t *testing.T, db *sqlx.DB, companyID domain.CompanyID, balance domain.Money) domain.Account {
	t.Helper()

	account, err := domain.OpenAccount(companyID, newAccountNumber(t), balance)
	if err != nil {
		t.Fatalf("open account: %v", err)
	}

	if err := postgres.NewAccountRepository(db).Create(context.Background(), account); err != nil {
		t.Fatalf("create account: %v", err)
	}

	return account
}

// newTransferFile creates a queued Transfer file with the rows.
func newTransferFile(t *testing.T, db *sqlx.DB, companyID domain.CompanyID, rows []string) postgres.TransferFile {
	t.Helper()

	ctx := context.Background()
	file, err := postgres.NewTransferFileRepository(db).Create(ctx, companyID, time.Now(), len(rows))
	if err != nil {
		t.Fatalf("create transfer file: %v", err)
	}

	items := make([]postgres.TransferItemStaging, 0, len(rows))
	for index, raw := range rows {
		items = append(items, postgres.TransferItemStaging{RawRow: raw, RowNumber: index + 1})
	}

	if err := postgres.NewTransferItemRepository(db).CreateMany(ctx, file.ID, items); err != nil {
		t.Fatalf("stage transfer items: %v", err)
	}

	return file
}

// newReadServer starts the API with the read endpoints for a Company.
func newReadServer(t *testing.T, db *sqlx.DB, companyID domain.CompanyID) *httptest.Server {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(Options{
		Accounts:      accountread.NewService(postgres.NewAccountReadRepository(db)),
		Addr:          ":0",
		Authenticator: fakeAuthenticator{companyID: companyID},
		Logger:        logger,
		Readiness:     postgres.NewReadiness(db),
		TransferReads: transferread.NewService(postgres.NewTransferReadRepository(db)),
	})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	return ts
}

// loadOpenAPIDocument parses and validates the embedded contract.
func loadOpenAPIDocument(t *testing.T) *openapi3.T {
	t.Helper()

	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData(api.OpenAPI)
	if err != nil {
		t.Fatalf("load OpenAPI document: %v", err)
	}

	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("validate OpenAPI document: %v", err)
	}

	return doc
}

// newOpenAPIRouter creates the router that matches requests to the contract.
func newOpenAPIRouter(t *testing.T, doc *openapi3.T) routers.Router {
	t.Helper()

	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		t.Fatalf("create OpenAPI router: %v", err)
	}

	return router
}

func TestAPI_ResponsesMatchOpenAPI(t *testing.T) {
	t.Parallel()

	ownerDB := openTestDB(t, "DATABASE_URL", defaultTestDSN)
	serviceDB := openTestDB(t, "SERVICE_DATABASE_URL", defaultServiceTestDSN)

	company := newCompany(t, ownerDB)
	other := newCompany(t, ownerDB)
	first := newAccount(t, ownerDB, company.ID, 1000)
	second := newAccount(t, ownerDB, company.ID, 2000)
	file := newTransferFile(t, ownerDB, company.ID, []string{"row one", "row two"})

	ts := newReadServer(t, serviceDB, company.ID)
	otherTS := newReadServer(t, serviceDB, other.ID)
	doc := loadOpenAPIDocument(t)
	router := newOpenAPIRouter(t, doc)
	base := openAPIBase(t, doc)

	tests := []struct {
		args struct {
			path   string
			server *httptest.Server
		}
		name string
		want int
	}{
		{
			name: "Returns a Transfer file.",
			args: struct {
				path   string
				server *httptest.Server
			}{path: "/v0/transfer-files/" + file.ID, server: ts},
			want: http.StatusOK,
		},
		{
			name: "Returns the results of a Transfer file.",
			args: struct {
				path   string
				server *httptest.Server
			}{path: "/v0/transfer-files/" + file.ID + "/results?limit=1", server: ts},
			want: http.StatusOK,
		},
		{
			name: "Returns the Accounts of the Company.",
			args: struct {
				path   string
				server *httptest.Server
			}{path: "/v0/accounts?limit=1", server: ts},
			want: http.StatusOK,
		},
		{
			name: "Returns one Account.",
			args: struct {
				path   string
				server *httptest.Server
			}{path: "/v0/accounts/" + first.Number().String(), server: ts},
			want: http.StatusOK,
		},
		{
			name: "Returns not found for another Company's Transfer file.",
			args: struct {
				path   string
				server *httptest.Server
			}{path: "/v0/transfer-files/" + file.ID, server: otherTS},
			want: http.StatusNotFound,
		},
		{
			name: "Returns not found for another Company's results.",
			args: struct {
				path   string
				server *httptest.Server
			}{path: "/v0/transfer-files/" + file.ID + "/results", server: otherTS},
			want: http.StatusNotFound,
		},
		{
			name: "Returns not found for another Company's Account.",
			args: struct {
				path   string
				server *httptest.Server
			}{path: "/v0/accounts/" + second.Number().String(), server: otherTS},
			want: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, tt.args.server.URL+tt.args.path, nil) //nolint:gosec // test server URL
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			req.Header.Set("Authorization", "Bearer test")

			resp, err := tt.args.server.Client().Do(req)
			if err != nil {
				t.Fatalf("GET %s: %v", tt.args.path, err)
			}
			defer func() { _ = resp.Body.Close() }()

			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}

			if resp.StatusCode != tt.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.want)
			}

			assertOpenAPIResponse(t, router, base, req, resp, body)
		})
	}
}

// openAPIBase returns the server URL of the contract.
func openAPIBase(t *testing.T, doc *openapi3.T) *url.URL {
	t.Helper()

	if len(doc.Servers) == 0 {
		t.Fatal("the OpenAPI document has no server")
	}

	base, err := url.Parse(doc.Servers[0].URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	if !base.IsAbs() {
		origin := &url.URL{Scheme: "https", Host: "localhost"}
		base = origin.ResolveReference(base)
	}

	return base
}

// assertOpenAPIResponse checks one response against the contract.
func assertOpenAPIResponse(t *testing.T, router routers.Router, base *url.URL, req *http.Request, resp *http.Response, body []byte) {
	t.Helper()

	// The router matches the host and the scheme of the contract server.
	routeReq := req.Clone(context.Background())
	routeReq.Host = base.Host
	routeReq.URL.Host = base.Host
	routeReq.URL.Scheme = base.Scheme

	route, pathParams, err := router.FindRoute(routeReq)
	if err != nil {
		t.Fatalf("find route for %s: %v", req.URL.Path, err)
	}

	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			PathParams: pathParams,
			Request:    routeReq,
			Route:      route,
		},
		Header: resp.Header,
		Status: resp.StatusCode,
	}
	input.SetBodyBytes(body)

	if err := openapi3filter.ValidateResponse(context.Background(), input); err != nil {
		t.Errorf("response does not match the OpenAPI document: %v", err)
	}
}

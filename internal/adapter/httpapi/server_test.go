package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/clintabrown/sbs/api"
	"github.com/clintabrown/sbs/internal/domain"
)

type fakeReadiness struct {
	err error
}

func (f fakeReadiness) Ready(context.Context) error {
	return f.err
}

// fakeAuthenticator returns a fixed Company or error.
type fakeAuthenticator struct {
	companyID domain.CompanyID
	err       error
}

// Authenticate returns the fixed Company or error.
func (f fakeAuthenticator) Authenticate(context.Context, string) (domain.CompanyID, error) {
	return f.companyID, f.err
}

// fakeRateLimiter returns a fixed decision.
type fakeRateLimiter struct {
	allowed bool
	retry   time.Duration
}

// Allow returns the fixed decision.
func (f fakeRateLimiter) Allow(string) (bool, time.Duration) {
	return f.allowed, f.retry
}

func newTestServer(t *testing.T, readiness Readiness) *httptest.Server {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(Options{Addr: ":0", Readiness: readiness, Logger: logger})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func request(t *testing.T, url, method string) *http.Response {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), method, url, nil) //nolint:gosec // test server URL
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, url, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func decodeStatus(t *testing.T, resp *http.Response) statusResponse {
	t.Helper()

	var body statusResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return body
}

func TestHSTS(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tls  bool
		want string
	}{
		{name: "https sets the header", tls: true, want: hstsHeader},
		{name: "http does not set the header", tls: false, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			handler := New(Options{Addr: ":0", Readiness: fakeReadiness{}, Logger: logger}).Handler()

			var ts *httptest.Server
			if tt.tls {
				ts = httptest.NewTLSServer(handler)
			} else {
				ts = httptest.NewServer(handler)
			}
			t.Cleanup(ts.Close)

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+"/health", nil) //nolint:gosec // test server URL
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			resp, err := ts.Client().Do(req)
			if err != nil {
				t.Fatalf("GET /health: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()

			if res := resp.Header.Get("Strict-Transport-Security"); res != tt.want {
				t.Errorf("Strict-Transport-Security = %q, want %q", res, tt.want)
			}
		})
	}
}

func TestCORS_Request_AllowsSwaggerUI(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args struct {
			method string
			path   string
		}
		want struct {
			allowHeaders string
			allowMethods string
			allowOrigin  string
			status       int
		}
	}{
		{
			name: "Allows a read of the OpenAPI document.",
			args: struct {
				method string
				path   string
			}{method: http.MethodGet, path: "/openapi.yaml"},
			want: struct {
				allowHeaders string
				allowMethods string
				allowOrigin  string
				status       int
			}{allowOrigin: "*", status: http.StatusOK},
		},
		{
			name: "Answers a preflight request.",
			args: struct {
				method string
				path   string
			}{method: http.MethodOptions, path: "/v0/transfer-files"},
			want: struct {
				allowHeaders string
				allowMethods string
				allowOrigin  string
				status       int
			}{
				allowHeaders: "Authorization, Content-Type, Idempotency-Key",
				allowMethods: "GET, POST, OPTIONS",
				allowOrigin:  "*",
				status:       http.StatusNoContent,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ts := newTestServer(t, fakeReadiness{})
			resp := request(t, ts.URL+tt.args.path, tt.args.method)

			if resp.StatusCode != tt.want.status {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.want.status)
			}
			if res := resp.Header.Get("Access-Control-Allow-Origin"); res != tt.want.allowOrigin {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", res, tt.want.allowOrigin)
			}
			if tt.want.allowHeaders != "" {
				if res := resp.Header.Get("Access-Control-Allow-Headers"); res != tt.want.allowHeaders {
					t.Errorf("Access-Control-Allow-Headers = %q, want %q", res, tt.want.allowHeaders)
				}
			}
			if tt.want.allowMethods != "" {
				if res := resp.Header.Get("Access-Control-Allow-Methods"); res != tt.want.allowMethods {
					t.Errorf("Access-Control-Allow-Methods = %q, want %q", res, tt.want.allowMethods)
				}
			}
		})
	}
}

func TestHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		method          string
		name            string
		path            string
		readiness       error
		wantBody        statusResponse
		wantContentType string
		wantStatus      int
	}{
		{
			name:            "health returns ok",
			method:          http.MethodGet,
			path:            "/health",
			wantStatus:      http.StatusOK,
			wantBody:        statusResponse{Status: "ok"},
			wantContentType: "application/json",
		},
		{
			name:       "health rejects other methods",
			method:     http.MethodPost,
			path:       "/health",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:            "ready returns ok when the dependency is ready",
			method:          http.MethodGet,
			path:            "/ready",
			wantStatus:      http.StatusOK,
			wantBody:        statusResponse{Status: "ok"},
			wantContentType: "application/json",
		},
		{
			name:            "ready returns unavailable when the dependency fails",
			readiness:       errors.New("database is down"),
			method:          http.MethodGet,
			path:            "/ready",
			wantStatus:      http.StatusServiceUnavailable,
			wantBody:        statusResponse{Status: "unavailable"},
			wantContentType: "application/json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ts := newTestServer(t, fakeReadiness{err: tt.readiness})
			resp := request(t, ts.URL+tt.path, tt.method)

			if resp.StatusCode != tt.wantStatus {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if tt.wantContentType != "" {
				if res := resp.Header.Get("Content-Type"); res != tt.wantContentType {
					t.Errorf("Content-Type = %q, want %q", res, tt.wantContentType)
				}
			}
			if tt.wantBody.Status == "" {
				return
			}
			if body := decodeStatus(t, resp); body != tt.wantBody {
				t.Errorf("status body = %+v, want %+v", body, tt.wantBody)
			}
		})
	}
}

func TestHandler_OpenAPI_ServesDocument(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			method string
			path   string
		}
		name string
		want struct {
			body        string
			contentType string
			status      int
		}
	}{
		{
			name: "Serves the contract.",
			args: struct {
				method string
				path   string
			}{method: http.MethodGet, path: "/openapi.yaml"},
			want: struct {
				body        string
				contentType string
				status      int
			}{body: string(api.OpenAPI), contentType: "application/yaml", status: http.StatusOK},
		},
		{
			name: "Rejects another method.",
			args: struct {
				method string
				path   string
			}{method: http.MethodPost, path: "/openapi.yaml"},
			want: struct {
				body        string
				contentType string
				status      int
			}{status: http.StatusMethodNotAllowed},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ts := newTestServer(t, fakeReadiness{})
			resp := request(t, ts.URL+tt.args.path, tt.args.method)
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != tt.want.status {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.want.status)
			}

			if tt.want.contentType != "" {
				if res := resp.Header.Get("Content-Type"); res != tt.want.contentType {
					t.Errorf("Content-Type = %q, want %q", res, tt.want.contentType)
				}
			}

			if tt.want.body == "" {
				return
			}

			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}

			if string(body) != tt.want.body {
				t.Errorf("body = %q, want the embedded contract", body)
			}
		})
	}
}

func TestServer_ListenAndServe_StopsOnShutdown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args Options
		name string
	}{
		{
			name: "Stops when the server shuts down.",
			args: Options{
				Addr:      "127.0.0.1:0",
				Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
				Readiness: fakeReadiness{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := New(tt.args)
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.ListenAndServe() }()

			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()

			if err := server.Shutdown(ctx); err != nil {
				t.Fatalf("Shutdown() error = %v", err)
			}

			select {
			case err := <-serveErr:
				if err != nil {
					t.Errorf("ListenAndServe() error = %v, want nil", err)
				}
			case <-ctx.Done():
				t.Fatal("ListenAndServe() did not stop after Shutdown()")
			}
		})
	}
}

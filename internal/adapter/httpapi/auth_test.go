package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/auth"
	"github.com/clintabrown/sbs/internal/domain"
)

// authArgs is the request of one authentication test case.
type authArgs struct {
	header string
}

// authFields is the authenticator state of one test case.
type authFields struct {
	err error
}

// authWant is the expected outcome of one test case.
type authWant struct {
	called    bool
	companyID domain.CompanyID
	status    int
	title     string
}

func TestAuthenticate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   authArgs
		fields authFields
		name   string
		want   authWant
	}{
		{
			name: "Rejects a missing header.",
			args: authArgs{},
			want: authWant{status: http.StatusUnauthorized, title: "Unauthorized"},
		},
		{
			name: "Rejects another scheme.",
			args: authArgs{header: "Basic abc"},
			want: authWant{status: http.StatusUnauthorized, title: "Unauthorized"},
		},
		{
			name: "Rejects an empty bearer token.",
			args: authArgs{header: "Bearer "},
			want: authWant{status: http.StatusUnauthorized, title: "Unauthorized"},
		},
		{
			name: "Rejects a bearer token with spaces.",
			args: authArgs{header: "Bearer a b"},
			want: authWant{status: http.StatusUnauthorized, title: "Unauthorized"},
		},
		{
			name: "Rejects an invalid token.",
			args: authArgs{header: "Bearer bad"},
			fields: authFields{
				err: auth.ErrInvalidToken,
			},
			want: authWant{status: http.StatusUnauthorized, title: "Unauthorized"},
		},
		{
			name: "Returns an internal error for a failed lookup.",
			args: authArgs{header: "Bearer broken"},
			fields: authFields{
				err: errors.New("database is down"),
			},
			want: authWant{status: http.StatusInternalServerError, title: "Internal error"},
		},
		{
			name: "Passes the Company to the handler.",
			args: authArgs{header: "Bearer good"},
			want: authWant{
				called:    true,
				companyID: testCompanyID,
				status:    http.StatusOK,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			called := false
			var companyID domain.CompanyID

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				companyID = companyIDFrom(r.Context())
				w.WriteHeader(http.StatusOK)
			})

			handler := authenticate(fakeAuthenticator{companyID: testCompanyID, err: tt.fields.err}, next)
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/v0/accounts", nil)
			req.Header.Set("Authorization", tt.args.header)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.want.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.want.status)
			}
			if called != tt.want.called {
				t.Errorf("handler called = %t, want %t", called, tt.want.called)
			}
			if companyID != tt.want.companyID {
				t.Errorf("company = %s, want %s", companyID, tt.want.companyID)
			}
			if tt.want.title != "" {
				var body problem
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
					t.Fatalf("decode problem: %v", err)
				}
				if body.Title != tt.want.title {
					t.Errorf("title = %q, want %q", body.Title, tt.want.title)
				}
			}
		})
	}
}

func TestRateLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields struct {
			limiter RateLimiter
		}
		name string
		want struct {
			called     bool
			retryAfter string
			status     int
			title      string
		}
	}{
		{
			name: "Passes a request below the limit.",
			fields: struct {
				limiter RateLimiter
			}{limiter: fakeRateLimiter{allowed: true}},
			want: struct {
				called     bool
				retryAfter string
				status     int
				title      string
			}{called: true, status: http.StatusOK},
		},
		{
			name: "Rejects a request above the limit.",
			fields: struct {
				limiter RateLimiter
			}{limiter: fakeRateLimiter{allowed: false, retry: 1500 * time.Millisecond}},
			want: struct {
				called     bool
				retryAfter string
				status     int
				title      string
			}{retryAfter: "2", status: http.StatusTooManyRequests, title: "Too many requests"},
		},
		{
			name: "Passes a request without a limiter.",
			fields: struct {
				limiter RateLimiter
			}{},
			want: struct {
				called     bool
				retryAfter string
				status     int
				title      string
			}{called: true, status: http.StatusOK},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			})

			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/v0/accounts", nil)
			req = req.WithContext(withCompanyID(req.Context(), testCompanyID))
			rec := httptest.NewRecorder()

			rateLimit(tt.fields.limiter, next).ServeHTTP(rec, req)

			if rec.Code != tt.want.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.want.status)
			}
			if called != tt.want.called {
				t.Errorf("handler called = %t, want %t", called, tt.want.called)
			}
			if res := rec.Header().Get("Retry-After"); res != tt.want.retryAfter {
				t.Errorf("Retry-After = %q, want %q", res, tt.want.retryAfter)
			}
			if tt.want.title != "" {
				var body problem
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
					t.Fatalf("decode problem: %v", err)
				}
				if body.Title != tt.want.title {
					t.Errorf("title = %q, want %q", body.Title, tt.want.title)
				}
			}
		})
	}
}

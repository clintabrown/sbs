package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/domain"
)

const testCompanyID = domain.CompanyID("11111111-1111-4111-8111-111111111111")

// serviceArgs is the request of one test case.
type serviceArgs struct {
	raw string
}

// serviceFields is the store state of one test case.
type serviceFields struct {
	err   error
	token Token
}

// serviceWant is the expected outcome of one test case.
type serviceWant struct {
	company domain.CompanyID
	err     error
}

// fakeStore returns a fixed token or error.
type fakeStore struct {
	err   error
	token Token
}

func (f fakeStore) GetByHash(context.Context, []byte) (Token, error) {
	return f.token, f.err
}

func TestService_Authenticate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	expired := now.Add(-time.Minute)
	valid := now.Add(time.Minute)
	revoked := now.Add(-time.Hour)
	storeErr := errors.New("database is down")

	tests := []struct {
		args   serviceArgs
		fields serviceFields
		name   string
		want   serviceWant
	}{
		{
			name:   "Rejects an empty token.",
			args:   serviceArgs{raw: ""},
			fields: serviceFields{token: Token{CompanyID: testCompanyID}},
			want:   serviceWant{err: ErrInvalidToken},
		},
		{
			name:   "Returns the Company of a valid token.",
			args:   serviceArgs{raw: "sbs_valid"},
			fields: serviceFields{token: Token{CompanyID: testCompanyID, ExpiresAt: &valid}},
			want:   serviceWant{company: testCompanyID},
		},
		{
			name:   "Accepts a token without an expiry.",
			args:   serviceArgs{raw: "sbs_valid"},
			fields: serviceFields{token: Token{CompanyID: testCompanyID}},
			want:   serviceWant{company: testCompanyID},
		},
		{
			name:   "Rejects an unknown token.",
			args:   serviceArgs{raw: "sbs_unknown"},
			fields: serviceFields{err: ErrNotFound},
			want:   serviceWant{err: ErrInvalidToken},
		},
		{
			name:   "Rejects an expired token.",
			args:   serviceArgs{raw: "sbs_expired"},
			fields: serviceFields{token: Token{CompanyID: testCompanyID, ExpiresAt: &expired}},
			want:   serviceWant{err: ErrInvalidToken},
		},
		{
			name:   "Rejects a token that expires now.",
			args:   serviceArgs{raw: "sbs_expired"},
			fields: serviceFields{token: Token{CompanyID: testCompanyID, ExpiresAt: &now}},
			want:   serviceWant{err: ErrInvalidToken},
		},
		{
			name:   "Rejects a revoked token.",
			args:   serviceArgs{raw: "sbs_revoked"},
			fields: serviceFields{token: Token{CompanyID: testCompanyID, RevokedAt: &revoked}},
			want:   serviceWant{err: ErrInvalidToken},
		},
		{
			name:   "Returns a store error.",
			args:   serviceArgs{raw: "sbs_broken"},
			fields: serviceFields{err: storeErr},
			want:   serviceWant{err: storeErr},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := NewServiceWithClock(fakeStore{token: tt.fields.token, err: tt.fields.err}, func() time.Time { return now })

			res, err := service.Authenticate(context.Background(), tt.args.raw)
			if tt.want.err != nil {
				if !errors.Is(err, tt.want.err) {
					t.Fatalf("Authenticate() error = %v, want %v", err, tt.want.err)
				}
				return
			}

			if err != nil {
				t.Fatalf("Authenticate() error = %v", err)
			}
			if res != tt.want.company {
				t.Errorf("Authenticate() company = %s, want %s", res, tt.want.company)
			}
		})
	}
}

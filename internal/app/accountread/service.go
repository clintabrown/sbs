// Package accountread reads Accounts for a Company.
package accountread

import (
	"context"
	"errors"
	"fmt"

	"github.com/clintabrown/sbs/internal/domain"
)

// ErrInvalidArgument reports an argument that the service cannot use.
var ErrInvalidArgument = errors.New("invalid argument")

// ErrNotFound reports an Account that does not exist for the Company.
var ErrNotFound = errors.New("account not found")

// Store reads Accounts.
type Store interface {
	GetForCompany(ctx context.Context, companyID domain.CompanyID, number domain.AccountNumber) (domain.Account, error)
	ListByCompany(ctx context.Context, companyID domain.CompanyID, limit int, after domain.AccountNumber) ([]domain.Account, error)
}

// Page is one page of Accounts.
type Page struct {
	Accounts []domain.Account
	HasMore  bool
}

// Service reads Accounts.
type Service struct {
	store Store
}

// NewService creates an Account read service.
func NewService(store Store) Service {
	return Service{store: store}
}

// Get returns the Account of the Company with the account number.
func (s Service) Get(ctx context.Context, companyID domain.CompanyID, number domain.AccountNumber) (domain.Account, error) {
	return s.store.GetForCompany(ctx, companyID, number)
}

// List returns one page of the Accounts of the Company.
// It asks the store for one extra Account, so HasMore is exact.
func (s Service) List(ctx context.Context, companyID domain.CompanyID, limit int, after domain.AccountNumber) (Page, error) {
	if limit <= 0 {
		return Page{}, fmt.Errorf("list accounts: limit %d: %w", limit, ErrInvalidArgument)
	}

	accounts, err := s.store.ListByCompany(ctx, companyID, limit+1, after)
	if err != nil {
		return Page{}, err
	}

	if len(accounts) > limit {
		return Page{Accounts: accounts[:limit], HasMore: true}, nil
	}

	return Page{Accounts: accounts}, nil
}

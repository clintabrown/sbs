package postgres

import (
	"context"
	"errors"

	"github.com/clintabrown/sbs/internal/app/accountread"
	"github.com/clintabrown/sbs/internal/domain"
)

// AccountReadRepository reads Accounts for the API.
type AccountReadRepository struct {
	accounts AccountRepository
}

// NewAccountReadRepository creates an Account read repository.
func NewAccountReadRepository(db Querier) AccountReadRepository {
	return AccountReadRepository{accounts: NewAccountRepository(db)}
}

// GetForCompany returns the Account of the Company with the account number.
// It reports an Account of another Company as not found.
func (r AccountReadRepository) GetForCompany(ctx context.Context, companyID domain.CompanyID, number domain.AccountNumber) (domain.Account, error) {
	account, err := r.accounts.GetForCompany(ctx, companyID, number)
	if errors.Is(err, ErrNotFound) {
		return domain.Account{}, accountread.ErrNotFound
	}

	return account, err
}

// ListByCompany returns one page of the Accounts of a Company.
func (r AccountReadRepository) ListByCompany(ctx context.Context, companyID domain.CompanyID, limit int, after domain.AccountNumber) ([]domain.Account, error) {
	return r.accounts.ListByCompany(ctx, companyID, limit, after)
}

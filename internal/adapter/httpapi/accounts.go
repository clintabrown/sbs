package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/clintabrown/sbs/internal/app/accountread"
	"github.com/clintabrown/sbs/internal/domain"
)

// currencyAUD is the currency of every amount in the API.
const currencyAUD = "AUD"

// AccountReader reads Accounts for a Company.
type AccountReader interface {
	Get(ctx context.Context, companyID domain.CompanyID, number domain.AccountNumber) (domain.Account, error)
	List(ctx context.Context, companyID domain.CompanyID, limit int, after domain.AccountNumber) (accountread.Page, error)
}

// accountListResponse is one page of Accounts.
type accountListResponse struct {
	Items      []accountResponse `json:"items"`
	NextCursor *string           `json:"next_cursor"`
}

// accountResponse is one Account in the API.
type accountResponse struct {
	AccountNumber string        `json:"account_number"`
	Balance       moneyResponse `json:"balance"`
	Status        string        `json:"status"`
}

// moneyResponse is an amount of money in the API.
type moneyResponse struct {
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

// handleAccounts lists the Accounts of the Company.
func handleAccounts(reader AccountReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit, ok := pageLimit(w, r)
		if !ok {
			return
		}

		after, ok := accountCursor(w, r)
		if !ok {
			return
		}

		page, err := reader.List(r.Context(), companyIDFrom(r.Context()), limit, after)
		if err != nil {
			writeAccountReadError(w, err)
			return
		}

		writeJSON(w, http.StatusOK, newAccountListResponse(page))
	}
}

// handleAccount returns one Account of the Company.
func handleAccount(reader AccountReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		number := domain.AccountNumber(r.PathValue("accountNumber"))

		account, err := reader.Get(r.Context(), companyIDFrom(r.Context()), number)
		if err != nil {
			writeAccountReadError(w, err)
			return
		}

		writeJSON(w, http.StatusOK, newAccountResponse(account))
	}
}

// newAccountListResponse returns the API form of one page of Accounts.
func newAccountListResponse(page accountread.Page) accountListResponse {
	items := make([]accountResponse, 0, len(page.Accounts))
	for _, account := range page.Accounts {
		items = append(items, newAccountResponse(account))
	}

	res := accountListResponse{Items: items}
	if page.HasMore && len(items) > 0 {
		res.NextCursor = cursorFor(items[len(items)-1].AccountNumber)
	}

	return res
}

// newAccountResponse returns the API form of an Account.
func newAccountResponse(account domain.Account) accountResponse {
	return accountResponse{
		AccountNumber: account.Number().String(),
		Balance: moneyResponse{
			AmountCents: account.Balance().Cents(),
			Currency:    currencyAUD,
		},
		Status: string(account.Status()),
	}
}

// writeAccountReadError writes the response for a failed Account read.
func writeAccountReadError(w http.ResponseWriter, err error) {
	if errors.Is(err, accountread.ErrNotFound) {
		writeNotFound(w, "the account does not exist")
		return
	}

	writeInternalError(w)
}

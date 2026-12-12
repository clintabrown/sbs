// Package openingbalance loads Opening balances for a Company.
package openingbalance

import (
	"context"
	"errors"
	"io"

	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
)

// fieldCount is the number of fields in an Opening balance row: account number and balance.
const fieldCount = 2

// Loader stores the Opening balances of one file in one transaction.
type Loader interface {
	Load(ctx context.Context, companyID domain.CompanyID, balances []domain.OpeningBalance) error
}

// Result is the outcome of an Opening balance load.
type Result struct {
	Loaded int
}

// Service loads Opening balances from a CSV file.
type Service struct {
	loader  Loader
	maxRows int
}

// NewService creates an Opening balance service.
func NewService(loader Loader, maxRows int) Service {
	return Service{loader: loader, maxRows: maxRows}
}

// Load parses the file and loads every Opening balance for the Company.
// It returns a csvfile.Error with the row number when a row is invalid.
func (s Service) Load(ctx context.Context, companyID domain.CompanyID, file io.Reader) (Result, error) {
	balances, err := s.parse(file)
	if err != nil {
		return Result{}, err
	}

	if err := s.loader.Load(ctx, companyID, balances); err != nil {
		return Result{}, err
	}

	return Result{Loaded: len(balances)}, nil
}

// parse returns the Opening balances in the file.
func (s Service) parse(file io.Reader) ([]domain.OpeningBalance, error) {
	rows := csvfile.NewReader(file, s.maxRows, fieldCount)

	var balances []domain.OpeningBalance
	for {
		row, err := rows.Read()
		if errors.Is(err, io.EOF) {
			return balances, nil
		}

		if err != nil {
			return nil, err
		}

		balance, err := domain.ParseOpeningBalance(row.Fields[0], row.Fields[1])
		if err != nil {
			return nil, &csvfile.Error{Err: err, Row: row.Number}
		}

		balances = append(balances, balance)
	}
}

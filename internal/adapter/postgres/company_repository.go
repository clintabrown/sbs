package postgres

import (
	"context"
	"fmt"

	"github.com/clintabrown/sbs/internal/domain"
)

// CompanyRepository stores Companies.
type CompanyRepository struct {
	db Querier
}

// NewCompanyRepository creates a Company repository.
func NewCompanyRepository(db Querier) CompanyRepository {
	return CompanyRepository{db: db}
}

// Company is a stored Company.
type Company struct {
	ID   domain.CompanyID
	Name string
}

// companyRow is the stored form of a Company.
type companyRow struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

// company returns the Company for the row.
func (r companyRow) company() Company {
	return Company{ID: domain.CompanyID(r.ID), Name: r.Name}
}

// Create stores a new Company and returns it.
func (r CompanyRepository) Create(ctx context.Context, name string) (Company, error) {
	var row companyRow
	err := r.db.GetContext(ctx, &row,
		`INSERT INTO companies (name)
		VALUES ($1)
		RETURNING id, name`,
		name,
	)
	if err != nil {
		return Company{}, fmt.Errorf("create company %q: %w", name, err)
	}

	return row.company(), nil
}

// Get returns the Company with the identifier.
func (r CompanyRepository) Get(ctx context.Context, id domain.CompanyID) (Company, error) {
	var row companyRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, name
		FROM companies
		WHERE id = $1`,
		id.String(),
	)
	if err != nil {
		return Company{}, queryError(err, fmt.Sprintf("get company %s", id))
	}

	return row.company(), nil
}

// GetByName returns the Company with the name.
func (r CompanyRepository) GetByName(ctx context.Context, name string) (Company, error) {
	var row companyRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, name
		FROM companies
		WHERE name = $1`,
		name,
	)
	if err != nil {
		return Company{}, queryError(err, fmt.Sprintf("get company %q", name))
	}

	return row.company(), nil
}

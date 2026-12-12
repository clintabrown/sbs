// Package transferread reads Transfer files and their row results.
package transferread

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/clintabrown/sbs/internal/domain"
)

// ErrInvalidArgument reports an argument that the service cannot use.
var ErrInvalidArgument = errors.New("invalid argument")

// ErrNotFound reports a Transfer file that does not exist for the Company.
var ErrNotFound = errors.New("transfer file not found")

// State is the state of a Transfer file.
type State string

const (
	// StateCompleted reports a file whose rows are all applied or rejected.
	StateCompleted State = "completed"
	// StateFailed reports a file that stopped with an error.
	StateFailed State = "failed"
	// StateProcessing reports a file that the worker applies.
	StateProcessing State = "processing"
	// StateQueued reports a file that waits for the worker.
	StateQueued State = "queued"
)

// Status is the result of a Transfer file row.
type Status string

const (
	// StatusAccepted reports a row that made a Book transfer.
	StatusAccepted Status = "accepted"
	// StatusPending reports a row that the worker did not apply yet.
	StatusPending Status = "pending"
	// StatusRejected reports a row that the worker rejected.
	StatusRejected Status = "rejected"
)

// File is the summary of a Transfer file.
type File struct {
	AcceptedCount int
	CreatedAt     time.Time
	FinishedAt    *time.Time
	ID            string
	RejectedCount int
	RowCount      int
	State         State
	ValueDate     time.Time
}

// Item is one row result of a Transfer file.
type Item struct {
	BookTransferID *domain.BookTransferID
	RawRow         string
	ReasonCode     *domain.ReasonCode
	RowNumber      int
	Status         Status
}

// ResultsPage is one page of Transfer file rows.
type ResultsPage struct {
	HasMore bool
	Items   []Item
}

// Store reads Transfer files and their rows.
type Store interface {
	ExistsForCompany(ctx context.Context, companyID domain.CompanyID, id string) (bool, error)
	Get(ctx context.Context, companyID domain.CompanyID, id string) (File, error)
	ListItems(ctx context.Context, transferFileID string, afterRow, limit int) ([]Item, error)
}

// Service reads Transfer files.
type Service struct {
	store Store
}

// NewService creates a Transfer read service.
func NewService(store Store) Service {
	return Service{store: store}
}

// File returns the Transfer file of the Company with the identifier.
func (s Service) File(ctx context.Context, companyID domain.CompanyID, id string) (File, error) {
	return s.store.Get(ctx, companyID, id)
}

// Results returns one page of the row results of a Transfer file of the Company.
// It checks that the file belongs to the Company and asks the store for one
// extra row, so HasMore is exact.
func (s Service) Results(ctx context.Context, companyID domain.CompanyID, id string, limit, afterRow int) (ResultsPage, error) {
	if limit <= 0 {
		return ResultsPage{}, fmt.Errorf("list transfer results: limit %d: %w", limit, ErrInvalidArgument)
	}

	if afterRow < 0 {
		return ResultsPage{}, fmt.Errorf("list transfer results: after row %d: %w", afterRow, ErrInvalidArgument)
	}

	exists, err := s.store.ExistsForCompany(ctx, companyID, id)
	if err != nil {
		return ResultsPage{}, err
	}

	if !exists {
		return ResultsPage{}, ErrNotFound
	}

	items, err := s.store.ListItems(ctx, id, afterRow, limit+1)
	if err != nil {
		return ResultsPage{}, err
	}

	if len(items) > limit {
		return ResultsPage{HasMore: true, Items: items[:limit]}, nil
	}

	return ResultsPage{Items: items}, nil
}

package postgres

import (
	"context"
	"errors"

	"github.com/clintabrown/sbs/internal/app/transferread"
	"github.com/clintabrown/sbs/internal/domain"
)

// TransferReadRepository reads Transfer files and their rows for the API.
type TransferReadRepository struct {
	files TransferFileRepository
	items TransferItemRepository
}

// NewTransferReadRepository creates a Transfer read repository.
func NewTransferReadRepository(db Querier) TransferReadRepository {
	return TransferReadRepository{
		files: NewTransferFileRepository(db),
		items: NewTransferItemRepository(db),
	}
}

// ExistsForCompany reports whether the Company has the Transfer file.
func (r TransferReadRepository) ExistsForCompany(ctx context.Context, companyID domain.CompanyID, id string) (bool, error) {
	return r.files.ExistsForCompany(ctx, companyID, id)
}

// Get returns the Transfer file of the Company with the identifier.
// It reports a Transfer file of another Company as not found.
func (r TransferReadRepository) Get(ctx context.Context, companyID domain.CompanyID, id string) (transferread.File, error) {
	file, err := r.files.Get(ctx, companyID, id)
	if errors.Is(err, ErrNotFound) {
		return transferread.File{}, transferread.ErrNotFound
	}

	if err != nil {
		return transferread.File{}, err
	}

	return readFile(file), nil
}

// ListItems returns one page of the rows of a Transfer file in row order.
func (r TransferReadRepository) ListItems(ctx context.Context, transferFileID string, afterRow, limit int) ([]transferread.Item, error) {
	items, err := r.items.ListByFile(ctx, transferFileID, afterRow, limit)
	if err != nil {
		return nil, err
	}

	return readItems(items), nil
}

// readFile returns the read view of a Transfer file.
func readFile(file TransferFile) transferread.File {
	return transferread.File{
		AcceptedCount: file.AcceptedCount,
		CreatedAt:     file.CreatedAt,
		FinishedAt:    file.FinishedAt,
		ID:            file.ID,
		RejectedCount: file.RejectedCount,
		RowCount:      file.RowCount,
		State:         transferread.State(file.State),
		ValueDate:     file.ValueDate,
	}
}

// readItems maps stored Transfer items to read items.
func readItems(items []TransferItem) []transferread.Item {
	result := make([]transferread.Item, 0, len(items))
	for _, item := range items {
		result = append(result, transferread.Item{
			BookTransferID: item.BookTransferID,
			RawRow:         item.RawRow,
			ReasonCode:     item.ReasonCode,
			RowNumber:      item.RowNumber,
			Status:         transferread.Status(item.Status),
		})
	}

	return result
}

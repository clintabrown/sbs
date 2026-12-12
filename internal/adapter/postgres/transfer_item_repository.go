package postgres

import (
	"context"
	"fmt"

	"github.com/clintabrown/sbs/internal/domain"
	"github.com/jmoiron/sqlx"
)

// TransferItemStatus is the result of a staged Transfer item.
type TransferItemStatus string

const (
	// TransferItemStatusAccepted reports a row that made a Book transfer.
	TransferItemStatusAccepted TransferItemStatus = "accepted"
	// TransferItemStatusPending reports a row that the worker did not apply yet.
	TransferItemStatusPending TransferItemStatus = "pending"
	// TransferItemStatusRejected reports a row that the worker rejected.
	TransferItemStatusRejected TransferItemStatus = "rejected"
)

// TransferItemRepository stores the staged rows of Transfer files.
type TransferItemRepository struct {
	db Querier
}

// NewTransferItemRepository creates a Transfer item repository.
func NewTransferItemRepository(db Querier) TransferItemRepository {
	return TransferItemRepository{db: db}
}

// TransferItem is a stored row of a Transfer file.
type TransferItem struct {
	BookTransferID *domain.BookTransferID
	RawRow         string
	ReasonCode     *domain.ReasonCode
	RowNumber      int
	Status         TransferItemStatus
	TransferFileID string
}

// TransferItemStaging is one row to stage in a Transfer file.
type TransferItemStaging struct {
	RawRow    string
	RowNumber int
}

// transferItemInsert is the named form of a staged row.
type transferItemInsert struct {
	RawRow         string `db:"raw_row"`
	RowNumber      int    `db:"row_number"`
	TransferFileID string `db:"transfer_file_id"`
}

// transferItemRow is the stored form of a Transfer item.
type transferItemRow struct {
	BookTransferID *string `db:"book_transfer_id"`
	RawRow         string  `db:"raw_row"`
	ReasonCode     *string `db:"reason_code"`
	RowNumber      int     `db:"row_number"`
	Status         string  `db:"status"`
	TransferFileID string  `db:"transfer_file_id"`
}

// item returns the Transfer item for the row.
func (r transferItemRow) item() TransferItem {
	item := TransferItem{
		RawRow:         r.RawRow,
		RowNumber:      r.RowNumber,
		Status:         TransferItemStatus(r.Status),
		TransferFileID: r.TransferFileID,
	}

	if r.BookTransferID != nil {
		id := domain.BookTransferID(*r.BookTransferID)
		item.BookTransferID = &id
	}

	if r.ReasonCode != nil {
		code := domain.ReasonCode(*r.ReasonCode)
		item.ReasonCode = &code
	}

	return item
}

// CreateMany stages the rows of a Transfer file.
// The caller assigns the row numbers from one.
func (r TransferItemRepository) CreateMany(ctx context.Context, transferFileID string, rows []TransferItemStaging) error {
	if transferFileID == "" {
		return fmt.Errorf("stage transfer items: empty transfer file ID: %w", ErrInvalidArgument)
	}

	if len(rows) == 0 {
		return nil
	}

	inserts := make([]transferItemInsert, 0, len(rows))
	for _, row := range rows {
		if row.RowNumber <= 0 {
			return fmt.Errorf("stage transfer item: row number %d: %w", row.RowNumber, ErrInvalidArgument)
		}

		inserts = append(inserts, transferItemInsert{
			RawRow:         row.RawRow,
			RowNumber:      row.RowNumber,
			TransferFileID: transferFileID,
		})
	}

	_, err := sqlx.NamedExecContext(ctx, r.db,
		`INSERT INTO transfer_items (transfer_file_id, row_number, raw_row)
		VALUES (:transfer_file_id, :row_number, :raw_row)`,
		inserts,
	)
	if err != nil {
		return fmt.Errorf("stage transfer items of file %s: %w", transferFileID, err)
	}

	return nil
}

// Get returns one Transfer item of a Transfer file.
func (r TransferItemRepository) Get(ctx context.Context, transferFileID string, rowNumber int) (TransferItem, error) {
	var row transferItemRow
	err := r.db.GetContext(ctx, &row,
		`SELECT book_transfer_id, raw_row, reason_code, row_number, status, transfer_file_id
		FROM transfer_items
		WHERE transfer_file_id = $1 AND row_number = $2`,
		transferFileID,
		rowNumber,
	)
	if err != nil {
		return TransferItem{}, queryError(err, fmt.Sprintf("get transfer item %d of file %s", rowNumber, transferFileID))
	}

	return row.item(), nil
}

// ListByFile returns one page of the Transfer items of a file in row order.
func (r TransferItemRepository) ListByFile(ctx context.Context, transferFileID string, afterRow, limit int) ([]TransferItem, error) {
	return r.list(ctx, transferFileID, "", afterRow, limit)
}

// ListPending returns one page of the pending Transfer items of a file in row order.
func (r TransferItemRepository) ListPending(ctx context.Context, transferFileID string, afterRow, limit int) ([]TransferItem, error) {
	return r.list(ctx, transferFileID, TransferItemStatusPending, afterRow, limit)
}

// MarkAccepted records that a row made a Book transfer.
func (r TransferItemRepository) MarkAccepted(ctx context.Context, transferFileID string, rowNumber int, bookTransferID domain.BookTransferID) error {
	if err := bookTransferID.Validate(); err != nil {
		return fmt.Errorf("accept transfer item: %w", err)
	}

	result, err := r.db.ExecContext(ctx,
		`UPDATE transfer_items
		SET status = 'accepted', book_transfer_id = $3, updated_at = now()
		WHERE transfer_file_id = $1 AND row_number = $2 AND status = 'pending'`,
		transferFileID,
		rowNumber,
		bookTransferID.String(),
	)
	if err != nil {
		return fmt.Errorf("accept transfer item %d of file %s: %w", rowNumber, transferFileID, err)
	}

	return requireChanged(result, fmt.Sprintf("accept transfer item %d of file %s", rowNumber, transferFileID))
}

// MarkRejected records that a row was rejected with a reason.
func (r TransferItemRepository) MarkRejected(ctx context.Context, transferFileID string, rowNumber int, reason domain.ReasonCode) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE transfer_items
		SET status = 'rejected', reason_code = $3, updated_at = now()
		WHERE transfer_file_id = $1 AND row_number = $2 AND status = 'pending'`,
		transferFileID,
		rowNumber,
		reason,
	)
	if err != nil {
		return fmt.Errorf("reject transfer item %d of file %s: %w", rowNumber, transferFileID, err)
	}

	return requireChanged(result, fmt.Sprintf("reject transfer item %d of file %s", rowNumber, transferFileID))
}

// list returns one page of Transfer items, filtered by status when it is not empty.
func (r TransferItemRepository) list(ctx context.Context, transferFileID string, status TransferItemStatus, afterRow, limit int) ([]TransferItem, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("list transfer items: limit %d: %w", limit, ErrInvalidArgument)
	}

	var rows []transferItemRow
	err := r.db.SelectContext(ctx, &rows,
		`SELECT book_transfer_id, raw_row, reason_code, row_number, status, transfer_file_id
		FROM transfer_items
		WHERE transfer_file_id = $1 AND row_number > $2 AND ($3 = '' OR status = $3)
		ORDER BY row_number
		LIMIT $4`,
		transferFileID,
		afterRow,
		string(status),
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list transfer items of file %s: %w", transferFileID, err)
	}

	items := make([]TransferItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.item())
	}

	return items, nil
}

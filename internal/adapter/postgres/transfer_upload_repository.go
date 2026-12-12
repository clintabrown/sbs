package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/clintabrown/sbs/internal/app/transferfile"
	"github.com/clintabrown/sbs/internal/domain"
	"github.com/jmoiron/sqlx"
)

// stagingBatchSize is the number of Transfer items in one staging insert.
const stagingBatchSize = 1000

// TransferUploadRepository stages Transfer files and stores the first result of each request.
type TransferUploadRepository struct {
	db *sqlx.DB
}

// NewTransferUploadRepository creates a Transfer upload repository.
func NewTransferUploadRepository(db *sqlx.DB) TransferUploadRepository {
	return TransferUploadRepository{db: db}
}

// uploadResponse is the body of an accepted upload.
type uploadResponse struct {
	ID        string `json:"id"`
	RowCount  int    `json:"row_count"`
	State     string `json:"state"`
	ValueDate string `json:"value_date"`
}

// Upload stages the rows of a Transfer file in one transaction.
// It returns the first result when the Idempotency key was used before.
// It returns transferfile.ErrIdempotencyConflict for a key with different content.
func (r TransferUploadRepository) Upload(ctx context.Context, companyID domain.CompanyID, request transferfile.Request, read func(transferfile.RowWriter) ([]byte, error)) (transferfile.Result, error) {
	var result transferfile.Result

	err := WithTx(ctx, r.db, func(tx *sqlx.Tx) error {
		if err := lockIdempotencyKey(ctx, tx, companyID, request.IdempotencyKey); err != nil {
			return err
		}

		existing, err := NewIdempotencyRepository(tx).Get(ctx, companyID, request.IdempotencyKey)
		switch {
		case err == nil:
			return replayUpload(existing, read, &result)
		case errors.Is(err, ErrNotFound):
			return stageUpload(ctx, tx, companyID, request, read, &result)
		default:
			return err
		}
	})
	if err != nil {
		return transferfile.Result{}, err
	}

	return result, nil
}

// lockIdempotencyKey serializes requests of one Company with the same Idempotency key.
// The lock is released when the transaction ends.
func lockIdempotencyKey(ctx context.Context, tx *sqlx.Tx, companyID domain.CompanyID, key string) error {
	_, err := tx.ExecContext(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		companyID.String()+":"+key,
	)
	if err != nil {
		return fmt.Errorf("lock idempotency key %q: %w", key, err)
	}

	return nil
}

// replayUpload returns the first result of a request with the same content.
func replayUpload(existing IdempotencyKey, read func(transferfile.RowWriter) ([]byte, error), result *transferfile.Result) error {
	requestHash, err := read(discardRowWriter{})
	if !bytes.Equal(requestHash, existing.RequestHash) {
		return fmt.Errorf("idempotency key: %w", transferfile.ErrIdempotencyConflict)
	}

	if err != nil {
		return err
	}

	if existing.ResponseStatus == nil {
		return transferfile.ErrIdempotencyInProgress
	}

	*result = transferfile.Result{
		Body:     existing.ResponseBody,
		Replayed: true,
		Status:   *existing.ResponseStatus,
	}
	if existing.TransferFileID != nil {
		result.TransferFileID = *existing.TransferFileID
	}

	return nil
}

// stageUpload stores a Transfer file, its rows and the first result of the request.
func stageUpload(ctx context.Context, tx *sqlx.Tx, companyID domain.CompanyID, request transferfile.Request, read func(transferfile.RowWriter) ([]byte, error), result *transferfile.Result) error {
	files := NewTransferFileRepository(tx)

	file, err := files.Create(ctx, companyID, request.ValueDate, 0)
	if err != nil {
		return err
	}

	writer := newStagingWriter(NewTransferItemRepository(tx), file.ID)
	requestHash, err := read(writer)
	if err != nil {
		return err
	}

	if err := writer.flush(ctx); err != nil {
		return err
	}

	if err := files.SetRowCount(ctx, file.ID, writer.count); err != nil {
		return err
	}

	body, err := marshalUploadResponse(file.ID, writer.count, string(file.State), request.ValueDate)
	if err != nil {
		return err
	}

	keys := NewIdempotencyRepository(tx)
	if err := keys.Create(ctx, companyID, request.IdempotencyKey, requestHash); err != nil {
		return err
	}

	if err := keys.SaveResponse(ctx, companyID, request.IdempotencyKey, transferfile.StatusAccepted, body, &file.ID); err != nil {
		return err
	}

	*result = transferfile.Result{
		Body:           body,
		Status:         transferfile.StatusAccepted,
		TransferFileID: file.ID,
	}

	return nil
}

// marshalUploadResponse returns the body of an accepted upload.
func marshalUploadResponse(id string, rowCount int, state string, valueDate time.Time) ([]byte, error) {
	body, err := json.Marshal(uploadResponse{
		ID:        id,
		RowCount:  rowCount,
		State:     state,
		ValueDate: valueDate.UTC().Format(time.DateOnly),
	})
	if err != nil {
		return nil, fmt.Errorf("marshal upload response: %w", err)
	}

	return body, nil
}

// discardRowWriter drops the rows of a replay.
type discardRowWriter struct{}

// WriteRow drops a row.
func (discardRowWriter) WriteRow(context.Context, int, string) error {
	return nil
}

// stagingWriter buffers the rows of a Transfer file and inserts them in batches.
type stagingWriter struct {
	count   int
	fileID  string
	items   TransferItemRepository
	pending []TransferItemStaging
}

// newStagingWriter creates a writer for the Transfer file.
func newStagingWriter(items TransferItemRepository, fileID string) *stagingWriter {
	return &stagingWriter{fileID: fileID, items: items}
}

// WriteRow adds a row and inserts the batch when it is full.
func (w *stagingWriter) WriteRow(ctx context.Context, rowNumber int, rawRow string) error {
	w.pending = append(w.pending, TransferItemStaging{RawRow: rawRow, RowNumber: rowNumber})
	w.count++

	if len(w.pending) < stagingBatchSize {
		return nil
	}

	return w.flush(ctx)
}

// flush inserts the buffered rows.
func (w *stagingWriter) flush(ctx context.Context) error {
	if len(w.pending) == 0 {
		return nil
	}

	if err := w.items.CreateMany(ctx, w.fileID, w.pending); err != nil {
		return err
	}

	w.pending = w.pending[:0]

	return nil
}

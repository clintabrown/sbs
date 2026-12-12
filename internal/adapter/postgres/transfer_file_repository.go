package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/clintabrown/sbs/internal/domain"
)

// TransferFileState is the state of a Transfer file.
type TransferFileState string

const (
	// TransferFileStateCompleted reports a file whose rows are all applied or rejected.
	TransferFileStateCompleted TransferFileState = "completed"
	// TransferFileStateFailed reports a file that stopped with an error.
	TransferFileStateFailed TransferFileState = "failed"
	// TransferFileStateProcessing reports a file that the worker applies.
	TransferFileStateProcessing TransferFileState = "processing"
	// TransferFileStateQueued reports a file that waits for the worker.
	TransferFileStateQueued TransferFileState = "queued"
)

// TransferFileRepository stores Transfer files.
type TransferFileRepository struct {
	db Querier
}

// NewTransferFileRepository creates a Transfer file repository.
func NewTransferFileRepository(db Querier) TransferFileRepository {
	return TransferFileRepository{db: db}
}

// TransferFile is a stored Transfer file.
type TransferFile struct {
	AcceptedCount int
	CheckpointRow int
	CompanyID     domain.CompanyID
	CreatedAt     time.Time
	FinishedAt    *time.Time
	ID            string
	RejectedCount int
	RowCount      int
	State         TransferFileState
	ValueDate     time.Time
}

// transferFileRow is the stored form of a Transfer file.
type transferFileRow struct {
	AcceptedCount int        `db:"accepted_count"`
	CheckpointRow int        `db:"checkpoint_row"`
	CompanyID     string     `db:"company_id"`
	CreatedAt     time.Time  `db:"created_at"`
	FinishedAt    *time.Time `db:"finished_at"`
	ID            string     `db:"id"`
	RejectedCount int        `db:"rejected_count"`
	RowCount      int        `db:"row_count"`
	State         string     `db:"state"`
	ValueDate     time.Time  `db:"value_date"`
}

// file returns the Transfer file for the row.
func (r transferFileRow) file() TransferFile {
	return TransferFile{
		AcceptedCount: r.AcceptedCount,
		CheckpointRow: r.CheckpointRow,
		CompanyID:     domain.CompanyID(r.CompanyID),
		CreatedAt:     r.CreatedAt,
		FinishedAt:    r.FinishedAt,
		ID:            r.ID,
		RejectedCount: r.RejectedCount,
		RowCount:      r.RowCount,
		State:         TransferFileState(r.State),
		ValueDate:     r.ValueDate,
	}
}

// ClaimNext marks the oldest queued Transfer file as processing and returns it.
// It uses FOR UPDATE SKIP LOCKED, so two workers never claim the same file.
func (r TransferFileRepository) ClaimNext(ctx context.Context) (TransferFile, error) {
	var row transferFileRow
	err := r.db.GetContext(ctx, &row,
		`UPDATE transfer_files
		SET state = 'processing', updated_at = now()
		WHERE id = (
			SELECT id
			FROM transfer_files
			WHERE state = 'queued'
			ORDER BY created_at, id
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING accepted_count, checkpoint_row, company_id, created_at, finished_at,
			id, rejected_count, row_count, state, value_date`,
	)
	if err != nil {
		return TransferFile{}, queryError(err, "claim next transfer file")
	}

	return row.file(), nil
}

// Create stores a new queued Transfer file.
func (r TransferFileRepository) Create(ctx context.Context, companyID domain.CompanyID, valueDate time.Time, rowCount int) (TransferFile, error) {
	var row transferFileRow
	err := r.db.GetContext(ctx, &row,
		`INSERT INTO transfer_files (company_id, value_date, row_count)
		VALUES ($1, $2, $3)
		RETURNING accepted_count, checkpoint_row, company_id, created_at, finished_at,
			id, rejected_count, row_count, state, value_date`,
		companyID.String(),
		valueDate,
		rowCount,
	)
	if err != nil {
		return TransferFile{}, fmt.Errorf("create transfer file: %w", err)
	}

	return row.file(), nil
}

// Finish marks a processing Transfer file as completed or failed.
// The counts of the file are the ones that the last chunk stored.
func (r TransferFileRepository) Finish(ctx context.Context, id string, state TransferFileState) error {
	if state != TransferFileStateCompleted && state != TransferFileStateFailed {
		return fmt.Errorf("finish transfer file %s with state %q: %w", id, state, ErrInvalidArgument)
	}

	result, err := r.db.ExecContext(ctx,
		`UPDATE transfer_files
		SET state = $2, finished_at = now(), updated_at = now()
		WHERE id = $1 AND state = 'processing'`,
		id,
		state,
	)
	if err != nil {
		return fmt.Errorf("finish transfer file %s: %w", id, err)
	}

	return requireChanged(result, fmt.Sprintf("finish transfer file %s", id))
}

// LockProgress returns a processing Transfer file and locks its row until the transaction ends.
// The worker reads the checkpoint and the counts from the locked row.
func (r TransferFileRepository) LockProgress(ctx context.Context, id string) (TransferFile, error) {
	var row transferFileRow
	err := r.db.GetContext(ctx, &row,
		`SELECT accepted_count, checkpoint_row, company_id, created_at, finished_at,
			id, rejected_count, row_count, state, value_date
		FROM transfer_files
		WHERE id = $1 AND state = 'processing'
		FOR UPDATE`,
		id,
	)
	if err != nil {
		return TransferFile{}, queryError(err, fmt.Sprintf("lock transfer file %s", id))
	}

	return row.file(), nil
}

// ExistsForCompany reports whether the Company has the Transfer file.
func (r TransferFileRepository) ExistsForCompany(ctx context.Context, companyID domain.CompanyID, id string) (bool, error) {
	var exists bool
	err := r.db.GetContext(ctx, &exists,
		`SELECT EXISTS (
			SELECT 1
			FROM transfer_files
			WHERE company_id = $1 AND id = $2
		)`,
		companyID.String(),
		id,
	)
	if err != nil {
		return false, fmt.Errorf("check transfer file %s for company %s: %w", id, companyID, err)
	}

	return exists, nil
}

// Get returns the Transfer file of the Company with the identifier.
func (r TransferFileRepository) Get(ctx context.Context, companyID domain.CompanyID, id string) (TransferFile, error) {
	var row transferFileRow
	err := r.db.GetContext(ctx, &row,
		`SELECT accepted_count, checkpoint_row, company_id, created_at, finished_at,
			id, rejected_count, row_count, state, value_date
		FROM transfer_files
		WHERE company_id = $1 AND id = $2`,
		companyID.String(),
		id,
	)
	if err != nil {
		return TransferFile{}, queryError(err, fmt.Sprintf("get transfer file %s", id))
	}

	return row.file(), nil
}

// RequeueProcessing returns every processing Transfer file to the queue.
// The worker keeps the checkpoint, so it resumes after the last applied row.
// A deployment runs one worker, so every processing file is interrupted.
func (r TransferFileRepository) RequeueProcessing(ctx context.Context) (int, error) {
	result, err := r.db.ExecContext(ctx,
		`UPDATE transfer_files
		SET state = 'queued', updated_at = now()
		WHERE state = 'processing'`,
	)
	if err != nil {
		return 0, fmt.Errorf("requeue processing transfer files: %w", err)
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("requeue processing transfer files: %w", err)
	}

	return int(changed), nil
}

// SetRowCount stores the number of staged rows of a queued Transfer file.
func (r TransferFileRepository) SetRowCount(ctx context.Context, id string, rowCount int) error {
	if rowCount < 0 {
		return fmt.Errorf("set row count of transfer file %s to %d: %w", id, rowCount, ErrInvalidArgument)
	}

	result, err := r.db.ExecContext(ctx,
		`UPDATE transfer_files
		SET row_count = $2, updated_at = now()
		WHERE id = $1 AND state = 'queued'`,
		id,
		rowCount,
	)
	if err != nil {
		return fmt.Errorf("set row count of transfer file %s: %w", id, err)
	}

	return requireChanged(result, fmt.Sprintf("set row count of transfer file %s", id))
}

// UpdateProgress stores the checkpoint and the counts of a processing Transfer file.
func (r TransferFileRepository) UpdateProgress(ctx context.Context, id string, checkpointRow, acceptedCount, rejectedCount int) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE transfer_files
		SET checkpoint_row = $2, accepted_count = $3, rejected_count = $4, updated_at = now()
		WHERE id = $1 AND state = 'processing'`,
		id,
		checkpointRow,
		acceptedCount,
		rejectedCount,
	)
	if err != nil {
		return fmt.Errorf("update progress of transfer file %s: %w", id, err)
	}

	return requireChanged(result, fmt.Sprintf("update progress of transfer file %s", id))
}

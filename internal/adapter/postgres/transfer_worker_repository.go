package postgres

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"

	"github.com/clintabrown/sbs/internal/app/transferworker"
	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
	"github.com/jmoiron/sqlx"
)

// transferRowFieldCount is the number of fields in a Transfer file row: from, to and amount.
const transferRowFieldCount = 3

// TransferWorkerRepository applies staged Transfer files to Accounts.
type TransferWorkerRepository struct {
	db *sqlx.DB
}

// NewTransferWorkerRepository creates a Transfer worker repository.
func NewTransferWorkerRepository(db *sqlx.DB) TransferWorkerRepository {
	return TransferWorkerRepository{db: db}
}

// mismatchRow is the stored form of an Account whose balance differs from its Ledger entries.
type mismatchRow struct {
	AccountNumber string `db:"account_number"`
	LedgerCents   int64  `db:"ledger_cents"`
	StoredCents   int64  `db:"stored_cents"`
}

// ClaimNext marks the oldest queued Transfer file as processing and returns it.
// It reports false when no file waits.
func (r TransferWorkerRepository) ClaimNext(ctx context.Context) (transferworker.File, bool, error) {
	file, err := NewTransferFileRepository(r.db).ClaimNext(ctx)
	if errors.Is(err, ErrNotFound) {
		return transferworker.File{}, false, nil
	}

	if err != nil {
		return transferworker.File{}, false, err
	}

	return workerFile(file), true, nil
}

// workerFile returns the worker view of a Transfer file.
func workerFile(file TransferFile) transferworker.File {
	return transferworker.File{
		AcceptedCount: file.AcceptedCount,
		CheckpointRow: file.CheckpointRow,
		CompanyID:     file.CompanyID,
		ID:            file.ID,
		RejectedCount: file.RejectedCount,
		RowCount:      file.RowCount,
	}
}

// Complete marks a Transfer file as completed.
func (r TransferWorkerRepository) Complete(ctx context.Context, fileID string) error {
	return NewTransferFileRepository(r.db).Finish(ctx, fileID, TransferFileStateCompleted)
}

// Fail marks a Transfer file as failed.
func (r TransferWorkerRepository) Fail(ctx context.Context, fileID string) error {
	return NewTransferFileRepository(r.db).Finish(ctx, fileID, TransferFileStateFailed)
}

// ProcessChunk applies one chunk of pending rows in file order.
// It locks the Transfer file, so it reads the stored checkpoint and counts.
// It records the row results, the checkpoint and the counts in one transaction.
func (r TransferWorkerRepository) ProcessChunk(ctx context.Context, fileID string, options transferworker.Options) (transferworker.Progress, error) {
	var progress transferworker.Progress

	err := WithTx(ctx, r.db, func(tx *sqlx.Tx) error {
		file, err := NewTransferFileRepository(tx).LockProgress(ctx, fileID)
		if err != nil {
			return err
		}

		items, err := NewTransferItemRepository(tx).ListPending(ctx, file.ID, file.CheckpointRow, options.ChunkSize)
		if err != nil {
			return err
		}

		progress = transferworker.Progress{
			Accepted:      file.AcceptedCount,
			CheckpointRow: file.CheckpointRow,
			Done:          len(items) < options.ChunkSize,
			Rejected:      file.RejectedCount,
		}

		if len(items) == 0 {
			return nil
		}

		for _, item := range items {
			if err := applyItem(ctx, tx, file.CompanyID, item, options, &progress); err != nil {
				return err
			}

			progress.CheckpointRow = item.RowNumber
		}

		return NewTransferFileRepository(tx).UpdateProgress(ctx, file.ID,
			progress.CheckpointRow, progress.Accepted, progress.Rejected)
	})
	if err != nil {
		return transferworker.Progress{}, wrapTransient(err)
	}

	return progress, nil
}

// Reconcile returns the changed Accounts whose stored balance differs from their Ledger entries.
func (r TransferWorkerRepository) Reconcile(ctx context.Context, fileID string) ([]transferworker.Mismatch, error) {
	var rows []mismatchRow
	err := r.db.SelectContext(ctx, &rows,
		`SELECT account.account_number,
			account.balance_cents AS stored_cents,
			coalesce(sum(CASE entry.side WHEN 'credit' THEN entry.amount_cents ELSE -entry.amount_cents END), 0) AS ledger_cents
		FROM accounts account
		JOIN ledger_entries entry ON entry.account_id = account.id
		WHERE account.id IN (
			SELECT DISTINCT changed.account_id
			FROM transfer_items item
			JOIN ledger_entries changed ON changed.book_transfer_id = item.book_transfer_id
			WHERE item.transfer_file_id = $1
		)
		GROUP BY account.id, account.account_number, account.balance_cents
		HAVING account.balance_cents <> coalesce(
			sum(CASE entry.side WHEN 'credit' THEN entry.amount_cents ELSE -entry.amount_cents END), 0
		)`,
		fileID,
	)
	if err != nil {
		return nil, fmt.Errorf("reconcile transfer file %s: %w", fileID, err)
	}

	mismatches := make([]transferworker.Mismatch, 0, len(rows))
	for _, row := range rows {
		mismatches = append(mismatches, transferworker.Mismatch{
			AccountNumber: domain.AccountNumber(row.AccountNumber),
			Ledger:        domain.Money(row.LedgerCents),
			Stored:        domain.Money(row.StoredCents),
		})
	}

	return mismatches, nil
}

// RequeueProcessing returns interrupted Transfer files to the queue.
func (r TransferWorkerRepository) RequeueProcessing(ctx context.Context) (int, error) {
	return NewTransferFileRepository(r.db).RequeueProcessing(ctx)
}

// applyItem applies one staged row and records its result.
func applyItem(ctx context.Context, tx *sqlx.Tx, companyID domain.CompanyID, item TransferItem, options transferworker.Options, progress *transferworker.Progress) error {
	transfer, err := parseTransfer(item.RawRow, options)
	if err != nil {
		reason, ok := domain.ReasonCodeFor(err)
		if !ok {
			return fmt.Errorf("parse transfer item %d of file %s: %w", item.RowNumber, item.TransferFileID, err)
		}

		return rejectItem(ctx, tx, item, reason, progress)
	}

	id, reason, err := applyBookTransfer(ctx, tx, companyID, transfer)
	if err != nil {
		return err
	}

	if reason != "" {
		return rejectItem(ctx, tx, item, reason, progress)
	}

	if err := NewTransferItemRepository(tx).MarkAccepted(ctx, item.TransferFileID, item.RowNumber, id); err != nil {
		return err
	}

	progress.Accepted++

	return nil
}

// applyBookTransfer applies one Book transfer and returns its ID or a row reason.
func applyBookTransfer(ctx context.Context, tx *sqlx.Tx, companyID domain.CompanyID, transfer domain.BookTransfer) (domain.BookTransferID, domain.ReasonCode, error) {
	accounts := NewAccountRepository(tx)

	from, to, reason, err := lockTransferAccounts(ctx, accounts, companyID, transfer)
	if err != nil || reason != "" {
		return "", reason, err
	}

	reason, err = checkTransfer(transfer, from, to)
	if err != nil || reason != "" {
		return "", reason, err
	}

	id, err := storeBookTransfer(ctx, tx, accounts, companyID, transfer, from, to)

	return id, "", err
}

// checkTransfer returns the reason when the accounts cannot take part in the transfer.
func checkTransfer(transfer domain.BookTransfer, from, to domain.Account) (domain.ReasonCode, error) {
	if err := transfer.CheckAgainst(from, to); err != nil {
		reason, ok := domain.ReasonCodeFor(err)
		if !ok {
			return "", fmt.Errorf("check transfer from %s to %s: %w", transfer.From(), transfer.To(), err)
		}

		return reason, nil
	}

	return "", nil
}

// lockTransferAccounts locks the sending Account of the Company and the receiving Account.
// It returns a reason when an Account is unknown.
func lockTransferAccounts(ctx context.Context, accounts AccountRepository, companyID domain.CompanyID, transfer domain.BookTransfer) (domain.Account, domain.Account, domain.ReasonCode, error) {
	from, err := accounts.LockForCompany(ctx, companyID, transfer.From())
	if errors.Is(err, ErrNotFound) {
		return domain.Account{}, domain.Account{}, domain.ReasonSourceAccountUnavailable, nil
	}

	if err != nil {
		return domain.Account{}, domain.Account{}, "", err
	}

	to, err := accounts.LockByNumber(ctx, transfer.To())
	if errors.Is(err, ErrNotFound) {
		return domain.Account{}, domain.Account{}, domain.ReasonDestinationAccountUnavailable, nil
	}

	if err != nil {
		return domain.Account{}, domain.Account{}, "", err
	}

	return from, to, "", nil
}

// parseTransfer returns the Book transfer of a raw row.
func parseTransfer(rawRow string, options transferworker.Options) (domain.BookTransfer, error) {
	fields, err := splitRow(rawRow)
	if err != nil {
		return domain.BookTransfer{}, err
	}

	return domain.ParseBookTransfer(fields[0], fields[1], fields[2], options.Minimum, options.Maximum)
}

// rejectItem records a rejected row with its reason.
func rejectItem(ctx context.Context, tx *sqlx.Tx, item TransferItem, reason domain.ReasonCode, progress *transferworker.Progress) error {
	if err := NewTransferItemRepository(tx).MarkRejected(ctx, item.TransferFileID, item.RowNumber, reason); err != nil {
		return err
	}

	progress.Rejected++

	return nil
}

// splitRow returns the fields of one raw CSV row.
func splitRow(rawRow string) ([]string, error) {
	fields, err := csv.NewReader(strings.NewReader(rawRow)).Read()
	if err != nil {
		return nil, fmt.Errorf("read transfer row: %w", err)
	}

	if len(fields) != transferRowFieldCount {
		return nil, fmt.Errorf("transfer row has %d fields: %w", len(fields), csvfile.ErrWrongFieldCount)
	}

	return fields, nil
}

// storeBookTransfer stores the Book transfer, its Ledger entries and the updated balances.
func storeBookTransfer(ctx context.Context, tx *sqlx.Tx, accounts AccountRepository, companyID domain.CompanyID, transfer domain.BookTransfer, from, to domain.Account) (domain.BookTransferID, error) {
	id, err := NewBookTransferRepository(tx).Create(ctx, companyID, transfer)
	if err != nil {
		return "", err
	}

	applied, err := transfer.Apply(id, from, to)
	if err != nil {
		return "", fmt.Errorf("apply transfer %s: %w", id, err)
	}

	if err := NewLedgerEntryRepository(tx).CreateMany(ctx, id, applied.Entries); err != nil {
		return "", err
	}

	if err := accounts.UpdateBalance(ctx, applied.From); err != nil {
		return "", err
	}

	if err := accounts.UpdateBalance(ctx, applied.To); err != nil {
		return "", err
	}

	return id, nil
}

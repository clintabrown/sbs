//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/app/transferworker"
	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
	"github.com/jmoiron/sqlx"
)

// stageProcessingTransferFile stores a processing Transfer file with one row for each raw row.
func stageProcessingTransferFile(t *testing.T, db *sqlx.DB, companyID domain.CompanyID, rows []string) TransferFile {
	t.Helper()

	ctx := context.Background()

	file, err := NewTransferFileRepository(db).Create(ctx, companyID, time.Now(), len(rows))
	mustNoError(t, "create transfer file", err)

	items := make([]TransferItemStaging, 0, len(rows))
	for index, raw := range rows {
		items = append(items, TransferItemStaging{RawRow: raw, RowNumber: index + 1})
	}

	mustNoError(t, "stage transfer items", NewTransferItemRepository(db).CreateMany(ctx, file.ID, items))

	_, err = db.ExecContext(ctx, `UPDATE transfer_files SET state = 'processing' WHERE id = $1`, file.ID)
	mustNoError(t, "mark transfer file processing", err)

	return file
}

// applyTransferFile applies every chunk of the file and returns the final progress.
func applyTransferFile(t *testing.T, repo TransferWorkerRepository, fileID string, options transferworker.Options) transferworker.Progress {
	t.Helper()

	ctx := context.Background()
	var progress transferworker.Progress

	for !progress.Done {
		next, err := repo.ProcessChunk(ctx, fileID, options)
		mustNoError(t, "ProcessChunk()", err)

		progress = next
	}

	return progress
}

func TestTransferWorkerRepository_ProcessChunk_AppliesRows(t *testing.T) {
	tests := []struct {
		args struct {
			chunkSize int
		}
		name string
		want struct {
			accepted    int
			checkpoint  int
			fromBalance domain.Money
			rejected    int
			toBalance   domain.Money
		}
	}{
		{
			name: "Applies every row in one chunk.",
			args: struct {
				chunkSize int
			}{chunkSize: 10},
			want: struct {
				accepted    int
				checkpoint  int
				fromBalance domain.Money
				rejected    int
				toBalance   domain.Money
			}{accepted: 1, checkpoint: 5, fromBalance: 900, rejected: 4, toBalance: 100},
		},
		{
			name: "Applies every row in several chunks.",
			args: struct {
				chunkSize int
			}{chunkSize: 3},
			want: struct {
				accepted    int
				checkpoint  int
				fromBalance domain.Money
				rejected    int
				toBalance   domain.Money
			}{accepted: 1, checkpoint: 5, fromBalance: 900, rejected: 4, toBalance: 100},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := testDB(t)
			ctx := context.Background()
			company := newCompany(t, db)
			from := newAccount(t, db, company.ID, 1000)
			to := newAccount(t, db, company.ID, 0)

			rows := []string{
				fmt.Sprintf("%s,%s,1.00", from.Number(), to.Number()),
				fmt.Sprintf("%s,%s,1.00", from.Number(), newAccountNumber(t)),
				fmt.Sprintf("%s,%s,2000.00", from.Number(), to.Number()),
				fmt.Sprintf("%s,%s,1.00", from.Number(), from.Number()),
				"123,456,1.00",
			}
			file := stageProcessingTransferFile(t, db, company.ID, rows)

			repo := NewTransferWorkerRepository(serviceDB(t))
			res := applyTransferFile(t, repo, file.ID, transferworker.Options{
				ChunkSize: tt.args.chunkSize,
				Maximum:   10_000_000_000,
				Minimum:   1,
			})

			mustEqual(t, "ProcessChunk() accepted", res.Accepted, tt.want.accepted)
			mustEqual(t, "ProcessChunk() rejected", res.Rejected, tt.want.rejected)
			mustEqual(t, "ProcessChunk() checkpoint", res.CheckpointRow, tt.want.checkpoint)
			mustEqual(t, "ProcessChunk() done", res.Done, true)

			assertTransferFileProgress(t, db, company.ID, file.ID, tt.want.accepted, tt.want.rejected, tt.want.checkpoint)
			assertAccountBalance(t, db, from.Number(), tt.want.fromBalance)
			assertAccountBalance(t, db, to.Number(), tt.want.toBalance)

			mustNoError(t, "Complete()", repo.Complete(ctx, file.ID))
			assertTransferFileState(t, db, company.ID, file.ID, TransferFileStateCompleted)
		})
	}
}

// assertTransferFileProgress checks the stored progress of a Transfer file.
func assertTransferFileProgress(t *testing.T, db *sqlx.DB, companyID domain.CompanyID, fileID string, accepted, rejected, checkpoint int) {
	t.Helper()

	file, err := NewTransferFileRepository(db).Get(context.Background(), companyID, fileID)
	mustNoError(t, "Get()", err)
	mustEqual(t, "Get() accepted count", file.AcceptedCount, accepted)
	mustEqual(t, "Get() rejected count", file.RejectedCount, rejected)
	mustEqual(t, "Get() checkpoint", file.CheckpointRow, checkpoint)
}

// assertTransferFileState checks the stored state of a Transfer file.
func assertTransferFileState(t *testing.T, db *sqlx.DB, companyID domain.CompanyID, fileID string, want TransferFileState) {
	t.Helper()

	file, err := NewTransferFileRepository(db).Get(context.Background(), companyID, fileID)
	mustNoError(t, "Get()", err)
	mustEqual(t, "Get() state", file.State, want)
}

// assertAccountBalance checks the stored balance of an Account.
func assertAccountBalance(t *testing.T, db *sqlx.DB, number domain.AccountNumber, want domain.Money) {
	t.Helper()

	account, err := NewAccountRepository(db).GetByNumber(context.Background(), number)
	mustNoError(t, "GetByNumber()", err)
	mustEqual(t, "GetByNumber() balance", account.Balance(), want)
}

// newClosedAccount stores a closed Account with a balance.
func newClosedAccount(t *testing.T, db *sqlx.DB, companyID domain.CompanyID) domain.Account {
	t.Helper()

	account, err := domain.NewAccount(companyID, newAccountNumber(t), domain.AccountStatusClosed, 100)
	mustNoError(t, "NewAccount()", err)
	mustNoError(t, "Create()", NewAccountRepository(db).Create(context.Background(), account))

	return account
}

func TestTransferWorkerRepository_ProcessChunk_RejectsMalformedRow(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	file := stageProcessingTransferFile(t, db, company.ID, []string{"only,two"})

	repo := NewTransferWorkerRepository(serviceDB(t))

	tests := []struct {
		name string
		want struct {
			err error
		}
	}{
		{
			name: "Returns the row error.",
			want: struct {
				err error
			}{err: csvfile.ErrWrongFieldCount},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := repo.ProcessChunk(ctx, file.ID, transferworker.Options{
				ChunkSize: 10,
				Maximum:   100,
				Minimum:   1,
			})
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("ProcessChunk() error = %v, want %v", err, tt.want.err)
			}

			assertTransferFileProgress(t, db, company.ID, file.ID, 0, 0, 0)

			item, err := NewTransferItemRepository(db).Get(ctx, file.ID, 1)
			mustNoError(t, "Get()", err)
			mustEqual(t, "Get() status", item.Status, TransferItemStatusPending)
		})
	}
}

func TestTransferWorkerRepository_Fail_MarksFileFailed(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	file := stageProcessingTransferFile(t, db, company.ID, nil)
	repo := NewTransferWorkerRepository(serviceDB(t))

	tests := []struct {
		name string
		want struct {
			accepted int
			rejected int
			state    TransferFileState
		}
	}{
		{
			name: "Marks the file failed with its counts.",
			want: struct {
				accepted int
				rejected int
				state    TransferFileState
			}{accepted: 0, rejected: 0, state: TransferFileStateFailed},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mustNoError(t, "Fail()", repo.Fail(ctx, file.ID))

			stored, err := NewTransferFileRepository(db).Get(ctx, company.ID, file.ID)
			mustNoError(t, "Get()", err)
			mustEqual(t, "Get() state", stored.State, tt.want.state)
			mustEqual(t, "Get() accepted count", stored.AcceptedCount, tt.want.accepted)
			mustEqual(t, "Get() rejected count", stored.RejectedCount, tt.want.rejected)
		})
	}
}

func TestTransferWorkerRepository_ProcessChunk_RecordsReasons(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	from := newAccount(t, db, company.ID, 1000)
	to := newAccount(t, db, company.ID, 0)
	closed := newClosedAccount(t, db, company.ID)

	file := stageProcessingTransferFile(t, db, company.ID, []string{
		fmt.Sprintf("%s,%s,1.00", from.Number(), to.Number()),
		fmt.Sprintf("%s,%s,1.00", from.Number(), newAccountNumber(t)),
		fmt.Sprintf("%s,%s,2000.00", from.Number(), to.Number()),
		fmt.Sprintf("%s,%s,1.00", from.Number(), from.Number()),
		"123,456,1.00",
		"1111234522226789,1212343433335665,not-an-amount",
		fmt.Sprintf("%s,%s,1.00", newAccountNumber(t), to.Number()),
		fmt.Sprintf("%s,%s,1.00", closed.Number(), to.Number()),
		fmt.Sprintf("%s,%s,1.00", from.Number(), closed.Number()),
		fmt.Sprintf("%s,%s,0.01", from.Number(), to.Number()),
		fmt.Sprintf("%s,%s,100000000.01", from.Number(), to.Number()),
	})

	repo := NewTransferWorkerRepository(serviceDB(t))
	applyTransferFile(t, repo, file.ID, transferworker.Options{
		ChunkSize: 10,
		Maximum:   10_000_000_000,
		Minimum:   2,
	})

	tests := []struct {
		args struct {
			rowNumber int
		}
		name string
		want struct {
			reason *domain.ReasonCode
			status TransferItemStatus
		}
	}{
		{
			name: "Accepts a valid row.",
			args: struct {
				rowNumber int
			}{rowNumber: 1},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{status: TransferItemStatusAccepted},
		},
		{
			name: "Rejects an unknown receiving account.",
			args: struct {
				rowNumber int
			}{rowNumber: 2},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonDestinationAccountUnavailable), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects an amount above the balance.",
			args: struct {
				rowNumber int
			}{rowNumber: 3},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonInsufficientFunds), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects the same sending and receiving account.",
			args: struct {
				rowNumber int
			}{rowNumber: 4},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonSameAccount), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects an invalid account number.",
			args: struct {
				rowNumber int
			}{rowNumber: 5},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonAccountNumberInvalid), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects an invalid amount.",
			args: struct {
				rowNumber int
			}{rowNumber: 6},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonAmountInvalid), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects an unknown sending account.",
			args: struct {
				rowNumber int
			}{rowNumber: 7},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonSourceAccountUnavailable), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects a closed sending account.",
			args: struct {
				rowNumber int
			}{rowNumber: 8},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonSourceAccountInactive), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects a closed receiving account.",
			args: struct {
				rowNumber int
			}{rowNumber: 9},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonDestinationAccountUnavailable), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects an amount below the minimum.",
			args: struct {
				rowNumber int
			}{rowNumber: 10},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonAmountTooSmall), status: TransferItemStatusRejected},
		},
		{
			name: "Rejects an amount above the maximum.",
			args: struct {
				rowNumber int
			}{rowNumber: 11},
			want: struct {
				reason *domain.ReasonCode
				status TransferItemStatus
			}{reason: reasonPtr(domain.ReasonAmountTooLarge), status: TransferItemStatusRejected},
		},
	}

	items := NewTransferItemRepository(db)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := items.Get(ctx, file.ID, tt.args.rowNumber)
			mustNoError(t, "Get()", err)

			mustEqual(t, "Get() status", res.Status, tt.want.status)
			if !equalReason(res.ReasonCode, tt.want.reason) {
				t.Errorf("Get() reason = %v, want %v", res.ReasonCode, tt.want.reason)
			}
		})
	}
}

// reasonPtr returns a pointer to the reason.
func reasonPtr(reason domain.ReasonCode) *domain.ReasonCode {
	return &reason
}

// equalReason reports whether two optional reasons are equal.
func equalReason(res, want *domain.ReasonCode) bool {
	if res == nil || want == nil {
		return res == want
	}

	return *res == *want
}

func TestTransferWorkerRepository_ProcessChunk_ResumesAtCheckpoint(t *testing.T) {
	tests := []struct {
		args struct {
			chunkSize int
		}
		name string
	}{
		{
			name: "Resumes a file after two rows.",
			args: struct {
				chunkSize int
			}{chunkSize: 2},
		},
		{
			name: "Resumes a file after three rows.",
			args: struct {
				chunkSize int
			}{chunkSize: 3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := testDB(t)
			ctx := context.Background()
			company := newCompany(t, db)
			from := newAccount(t, db, company.ID, 1000)
			to := newAccount(t, db, company.ID, 0)

			rows := make([]string, 0, 4)
			for range 4 {
				rows = append(rows, fmt.Sprintf("%s,%s,1.00", from.Number(), to.Number()))
			}
			file := stageProcessingTransferFile(t, db, company.ID, rows)

			repo := NewTransferWorkerRepository(serviceDB(t))
			options := transferworker.Options{ChunkSize: tt.args.chunkSize, Maximum: 10_000_000_000, Minimum: 1}

			first, err := repo.ProcessChunk(ctx, file.ID, options)
			mustNoError(t, "first ProcessChunk()", err)
			mustEqual(t, "first ProcessChunk() accepted", first.Accepted, tt.args.chunkSize)
			mustEqual(t, "first ProcessChunk() checkpoint", first.CheckpointRow, tt.args.chunkSize)
			mustEqual(t, "first ProcessChunk() done", first.Done, false)

			// A restarted worker reads the stored progress and continues after it.
			stored, err := NewTransferFileRepository(db).Get(ctx, company.ID, file.ID)
			mustNoError(t, "Get()", err)
			mustEqual(t, "Get() checkpoint", stored.CheckpointRow, tt.args.chunkSize)

			rest := applyTransferFile(t, repo, file.ID, options)
			mustEqual(t, "next ProcessChunk() accepted", rest.Accepted, 4)
			mustEqual(t, "next ProcessChunk() checkpoint", rest.CheckpointRow, 4)
			mustEqual(t, "next ProcessChunk() done", rest.Done, true)

			assertAccountBalance(t, db, from.Number(), 600)
			assertAccountBalance(t, db, to.Number(), 400)

			var transfers int
			mustNoError(t, "count book transfers", db.GetContext(ctx, &transfers,
				`SELECT count(*) FROM transfer_items WHERE transfer_file_id = $1 AND book_transfer_id IS NOT NULL`,
				file.ID,
			))
			mustEqual(t, "book transfers", transfers, len(rows))
		})
	}
}

func TestTransferWorkerRepository_Reconcile_ReportsMismatch(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	fromNumber := newAccountNumber(t)
	toNumber := newAccountNumber(t)

	mustNoError(t, "Load()", NewOpeningBalanceRepository(serviceDB(t)).Load(ctx, company.ID, []domain.OpeningBalance{
		mustOpeningBalance(t, fromNumber, 1000),
		mustOpeningBalance(t, toNumber, 0),
	}))

	file := stageProcessingTransferFile(t, db, company.ID, []string{
		fmt.Sprintf("%s,%s,1.00", fromNumber, toNumber),
	})

	repo := NewTransferWorkerRepository(serviceDB(t))
	applyTransferFile(t, repo, file.ID, transferworker.Options{
		ChunkSize: 10,
		Maximum:   10_000_000_000,
		Minimum:   1,
	})

	mismatches, err := repo.Reconcile(ctx, file.ID)
	mustNoError(t, "Reconcile()", err)
	mustEqual(t, "Reconcile() mismatches", len(mismatches), 0)

	_, err = db.ExecContext(ctx, `UPDATE accounts SET balance_cents = balance_cents + 1 WHERE account_number = $1`, fromNumber.String())
	mustNoError(t, "break balance", err)

	mismatches, err = repo.Reconcile(ctx, file.ID)
	mustNoError(t, "Reconcile()", err)
	mustEqual(t, "Reconcile() mismatches", len(mismatches), 1)
	mustEqual(t, "Reconcile() account", mismatches[0].AccountNumber, fromNumber)
	mustEqual(t, "Reconcile() stored", mismatches[0].Stored, 901)
	mustEqual(t, "Reconcile() ledger", mismatches[0].Ledger, 900)
}

func TestTransferWorkerRepository_ClaimNext_RecoversFile(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)

	_, err := NewTransferFileRepository(db).Create(ctx, company.ID, time.Now(), 0)
	mustNoError(t, "create transfer file", err)

	tests := []struct {
		name string
		want struct {
			claimed  bool
			requeued int
		}
	}{
		{
			name: "Claims a file and requeues it.",
			want: struct {
				claimed  bool
				requeued int
			}{claimed: true, requeued: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewTransferWorkerRepository(db)

			file, ok, err := repo.ClaimNext(ctx)
			mustNoError(t, "ClaimNext()", err)
			mustEqual(t, "ClaimNext() claimed", ok, tt.want.claimed)
			mustEqual(t, "ClaimNext() has an ID", file.ID != "", true)

			requeued, err := repo.RequeueProcessing(ctx)
			mustNoError(t, "RequeueProcessing()", err)
			if requeued < tt.want.requeued {
				t.Errorf("RequeueProcessing() = %d, want at least %d", requeued, tt.want.requeued)
			}
		})
	}
}

func TestTransferWorkerRepository_Reconcile_ReportsQueryError(t *testing.T) {
	closed := testDB(t)
	mustNoError(t, "close database", closed.Close())

	repo := NewTransferWorkerRepository(closed)

	tests := []struct {
		name string
		want struct {
			err bool
		}
	}{
		{
			name: "Returns the query error.",
			want: struct {
				err bool
			}{err: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := repo.Reconcile(context.Background(), "file-1")
			if tt.want.err != (err != nil) {
				t.Errorf("Reconcile() error = %v, wantErr %t", err, tt.want.err)
			}
		})
	}
}

func TestWorkerLock_Acquire_IsSingleton(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()

	tests := []struct {
		name string
		want struct {
			after  bool
			second error
		}
	}{
		{
			name: "Rejects a second worker and accepts one after release.",
			want: struct {
				after  bool
				second error
			}{after: true, second: ErrWorkerRunning},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first, err := AcquireWorkerLock(ctx, db)
			mustNoError(t, "first AcquireWorkerLock()", err)

			_, err = AcquireWorkerLock(ctx, db)
			if !errors.Is(err, tt.want.second) {
				t.Fatalf("second AcquireWorkerLock() error = %v, want %v", err, tt.want.second)
			}

			first.Release()

			next, err := AcquireWorkerLock(ctx, db)
			mustNoError(t, "next AcquireWorkerLock()", err)
			mustEqual(t, "next lock", next != nil, tt.want.after)
			next.Release()
		})
	}
}

func TestTransferFileRepository_LockProgress_ReturnsProcessingFile(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)

	tests := []struct {
		args struct {
			state TransferFileState
		}
		name string
		want struct {
			err error
		}
	}{
		{
			name: "Rejects a queued file.",
			args: struct {
				state TransferFileState
			}{state: TransferFileStateQueued},
			want: struct {
				err error
			}{err: ErrNotFound},
		},
		{
			name: "Returns a processing file.",
			args: struct {
				state TransferFileState
			}{state: TransferFileStateProcessing},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := db.BeginTxx(ctx, nil)
			mustNoError(t, "begin transaction", err)
			defer func() { _ = tx.Rollback() }()

			file, err := NewTransferFileRepository(tx).Create(ctx, company.ID, time.Now(), 0)
			mustNoError(t, "create transfer file", err)

			if tt.args.state != TransferFileStateQueued {
				_, err := tx.ExecContext(ctx,
					`UPDATE transfer_files SET state = $2 WHERE id = $1`,
					file.ID,
					string(tt.args.state),
				)
				mustNoError(t, "set state", err)
			}

			res, err := NewTransferFileRepository(tx).LockProgress(ctx, file.ID)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("LockProgress() error = %v, want %v", err, tt.want.err)
			}

			if tt.want.err == nil {
				mustEqual(t, "LockProgress() ID", res.ID, file.ID)
			}
		})
	}
}

func TestTransferFileRepository_RequeueProcessing_ReturnsInterruptedFiles(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()

	tx, err := db.BeginTxx(ctx, nil)
	mustNoError(t, "begin transaction", err)
	defer func() { _ = tx.Rollback() }()

	var before int
	mustNoError(t, "count processing files", tx.GetContext(ctx, &before,
		`SELECT count(*) FROM transfer_files WHERE state = 'processing'`,
	))

	company := newCompany(t, db)
	file, err := NewTransferFileRepository(tx).Create(ctx, company.ID, time.Now(), 0)
	mustNoError(t, "create transfer file", err)

	_, err = tx.ExecContext(ctx, `UPDATE transfer_files SET state = 'processing' WHERE id = $1`, file.ID)
	mustNoError(t, "mark processing", err)

	tests := []struct {
		name string
		want int
	}{
		{
			name: "Returns every interrupted file.",
			want: before + 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := NewTransferFileRepository(tx).RequeueProcessing(ctx)
			mustNoError(t, "RequeueProcessing()", err)
			mustEqual(t, "RequeueProcessing()", res, tt.want)
		})
	}
}

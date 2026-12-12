//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/app/transferfile"
	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

//nolint:gosec // test credential
const defaultTestDSN = "postgres://sbs:sbs@localhost:5432/sbs?sslmode=disable"

//nolint:gosec // test credential
const defaultServiceTestDSN = "postgres://sbs_service:sbs_service@localhost:5432/sbs?sslmode=disable"

// testSequence makes generated values unique within one test run.
var testSequence atomic.Int64

func testDB(t *testing.T) *sqlx.DB {
	t.Helper()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = defaultTestDSN
	}

	db, err := Open(context.Background(), dsn)
	mustNoError(t, "open test database", err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

func serviceDB(t *testing.T) *sqlx.DB {
	t.Helper()

	dsn := os.Getenv("SERVICE_DATABASE_URL")
	if dsn == "" {
		dsn = defaultServiceTestDSN
	}

	db, err := Open(context.Background(), dsn)
	mustNoError(t, "open service test database", err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

func newCompany(t *testing.T, db *sqlx.DB) Company {
	t.Helper()

	name := fmt.Sprintf("%s-%d-%d", t.Name(), time.Now().UnixNano(), testSequence.Add(1))
	company, err := NewCompanyRepository(db).Create(context.Background(), name)
	mustNoError(t, "create company", err)

	return company
}

func newAccountNumber(t *testing.T) domain.AccountNumber {
	t.Helper()

	var raw [8]byte
	_, err := rand.Read(raw[:])
	mustNoError(t, "read random account number", err)

	value := new(big.Int).SetBytes(raw[:]).Uint64() % 10_000_000_000_000_000
	number, err := domain.ParseAccountNumber(fmt.Sprintf("%016d", value))
	mustNoError(t, "parse account number", err)

	return number
}

func newAccount(t *testing.T, db *sqlx.DB, companyID domain.CompanyID, balance domain.Money) domain.Account {
	t.Helper()

	account, err := domain.OpenAccount(companyID, newAccountNumber(t), balance)
	mustNoError(t, "open account", err)
	mustNoError(t, "create account", NewAccountRepository(db).Create(context.Background(), account))

	return account
}

// mustBookTransfer returns a Book transfer or fails the test.
func mustBookTransfer(t *testing.T, from, to domain.AccountNumber, amount domain.Money) domain.BookTransfer {
	t.Helper()

	transfer, err := domain.NewBookTransfer(from, to, amount)
	mustNoError(t, "new book transfer", err)

	return transfer
}

// mustOpeningBalance returns an Opening balance or fails the test.
func mustOpeningBalance(t *testing.T, accountNumber domain.AccountNumber, amount domain.Money) domain.OpeningBalance {
	t.Helper()

	balance, err := domain.NewOpeningBalance(accountNumber, amount)
	mustNoError(t, "new opening balance", err)

	return balance
}

func mustNoError(t *testing.T, what string, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func mustEqual[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()

	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func mustSliceEqual[T comparable](t *testing.T, what string, got, want []T) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// mustPostgresErrorCode checks that err is a PostgreSQL error with the code.
func mustPostgresErrorCode(t *testing.T, what string, err error, want string) {
	t.Helper()

	var postgresError *pq.Error
	if !errors.As(err, &postgresError) {
		t.Fatalf("%s: error %v is not a PostgreSQL error", what, err)
	}

	mustEqual(t, what+" code", string(postgresError.Code), want)
}

// asServiceRole runs fn in a transaction as sbs_service and rolls the transaction back.
func asServiceRole(t *testing.T, db *sqlx.DB, fn func(ctx context.Context, tx *sqlx.Tx) error) error {
	t.Helper()

	ctx := context.Background()

	tx, err := db.BeginTxx(ctx, nil)
	mustNoError(t, "begin transaction", err)
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, "SET LOCAL ROLE sbs_service")
	mustNoError(t, "set service role", err)

	return fn(ctx, tx)
}

// serviceRoleStatement is a SQL statement and its parameters for a service-role test.
type serviceRoleStatement struct {
	params    []any
	statement string
}

func TestCompanyRepository_Create_ReturnsStoredCompany(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	repo := NewCompanyRepository(db)

	tests := []struct {
		args string
		name string
	}{
		{
			name: "Stores a company with its name.",
			args: fmt.Sprintf("Alpha Sales %d-%d", time.Now().UnixNano(), testSequence.Add(1)),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := repo.Create(context.Background(), tt.args)
			mustNoError(t, "Create()", err)
			mustEqual(t, "Create() name", res.Name, tt.args)

			found, err := repo.GetByName(context.Background(), tt.args)
			mustNoError(t, "GetByName()", err)
			mustEqual(t, "GetByName()", found, res)
		})
	}
}

func TestAccountRepository_Create_StoresAccount(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	repo := NewAccountRepository(db)

	tests := []struct {
		args struct {
			balance domain.Money
			status  domain.AccountStatus
		}
		name string
	}{
		{
			name: "Stores an active account with a balance.",
			args: struct {
				balance domain.Money
				status  domain.AccountStatus
			}{balance: 500, status: domain.AccountStatusActive},
		},
		{
			name: "Stores a closed account with no balance.",
			args: struct {
				balance domain.Money
				status  domain.AccountStatus
			}{balance: 0, status: domain.AccountStatusClosed},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			number := newAccountNumber(t)
			account, err := domain.NewAccount(company.ID, number, tt.args.status, tt.args.balance)
			mustNoError(t, "NewAccount()", err)
			mustNoError(t, "Create()", repo.Create(context.Background(), account))

			res, err := repo.GetByNumber(context.Background(), number)
			mustNoError(t, "GetByNumber()", err)
			mustEqual(t, "GetByNumber()", res, account)
		})
	}
}

func TestAccountRepository_ListByCompany_PagesByAccountNumber(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	repo := NewAccountRepository(db)

	sorted := []domain.AccountNumber{
		newAccount(t, db, company.ID, 100).Number(),
		newAccount(t, db, company.ID, 200).Number(),
		newAccount(t, db, company.ID, 300).Number(),
	}
	slices.Sort(sorted)

	tests := []struct {
		args struct {
			after domain.AccountNumber
			limit int
		}
		name string
		want []domain.AccountNumber
	}{
		{
			name: "Returns the first page.",
			args: struct {
				after domain.AccountNumber
				limit int
			}{limit: 2},
			want: sorted[:2],
		},
		{
			name: "Returns the next page after the cursor.",
			args: struct {
				after domain.AccountNumber
				limit int
			}{after: sorted[1], limit: 2},
			want: sorted[2:],
		},
		{
			name: "Returns every account.",
			args: struct {
				after domain.AccountNumber
				limit int
			}{limit: 10},
			want: sorted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := repo.ListByCompany(context.Background(), company.ID, tt.args.limit, tt.args.after)
			mustNoError(t, "ListByCompany()", err)

			numbers := make([]domain.AccountNumber, 0, len(res))
			for _, account := range res {
				numbers = append(numbers, account.Number())
			}

			mustSliceEqual(t, "ListByCompany() numbers", numbers, tt.want)
		})
	}
}

func TestAccountRepository_UpdateBalance_StoresBalance(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	repo := NewAccountRepository(db)

	tests := []struct {
		args struct {
			balance domain.Money
			debit   domain.Money
		}
		name string
		want domain.Money
	}{
		{
			name: "Stores a reduced balance.",
			args: struct {
				balance domain.Money
				debit   domain.Money
			}{balance: 500, debit: 200},
			want: 300,
		},
		{
			name: "Stores a zero balance.",
			args: struct {
				balance domain.Money
				debit   domain.Money
			}{balance: 500, debit: 500},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			account := newAccount(t, db, company.ID, tt.args.balance)
			mustNoError(t, "Debit()", account.Debit(tt.args.debit))
			mustNoError(t, "UpdateBalance()", repo.UpdateBalance(context.Background(), account))

			res, err := repo.GetByNumber(context.Background(), account.Number())
			mustNoError(t, "GetByNumber()", err)
			mustEqual(t, "GetByNumber() balance", res.Balance(), tt.want)
		})
	}
}

// transferWant is the expected state after one Book transfer.
type transferWant struct {
	from domain.Money
	to   domain.Money
}

func TestBookTransferRepository_Create_AppliesTransfer(t *testing.T) {
	t.Parallel()

	db := testDB(t)

	tests := []struct {
		args domain.Money
		name string
		want transferWant
	}{
		{
			name: "Moves part of the balance.",
			args: 300,
			want: transferWant{from: 700, to: 300},
		},
		{
			name: "Moves the whole balance.",
			args: 1000,
			want: transferWant{from: 0, to: 1000},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			company := newCompany(t, db)
			from := newAccount(t, db, company.ID, 1000)
			to := newAccount(t, db, company.ID, 0)

			transferID := applyTransfer(t, db, company.ID, from.Number(), to.Number(), tt.args)
			mustEqual(t, "book transfer ID", transferID != "", true)
			assertTransfer(t, db, from.Number(), to.Number(), tt.args, tt.want)
		})
	}
}

func applyTransfer(t *testing.T, db *sqlx.DB, companyID domain.CompanyID, from, to domain.AccountNumber, amount domain.Money) domain.BookTransferID {
	t.Helper()

	ctx := context.Background()
	transfer := mustBookTransfer(t, from, to, amount)

	var id domain.BookTransferID
	err := WithTx(ctx, db, func(tx *sqlx.Tx) error {
		return applyTransferTx(ctx, tx, companyID, transfer, &id)
	})
	mustNoError(t, "apply transfer", err)

	return id
}

func applyTransferTx(ctx context.Context, tx *sqlx.Tx, companyID domain.CompanyID, transfer domain.BookTransfer, id *domain.BookTransferID) error {
	accounts := NewAccountRepository(tx)

	from, err := accounts.LockForCompany(ctx, companyID, transfer.From())
	if err != nil {
		return err
	}

	to, err := accounts.LockForCompany(ctx, companyID, transfer.To())
	if err != nil {
		return err
	}

	*id, err = NewBookTransferRepository(tx).Create(ctx, companyID, transfer)
	if err != nil {
		return err
	}

	applied, err := transfer.Apply(*id, from, to)
	if err != nil {
		return err
	}

	if err := NewLedgerEntryRepository(tx).CreateMany(ctx, *id, applied.Entries); err != nil {
		return err
	}

	if err := accounts.UpdateBalance(ctx, applied.From); err != nil {
		return err
	}

	return accounts.UpdateBalance(ctx, applied.To)
}

// insertLedgerEntry stores one Ledger entry without the domain checks.
func insertLedgerEntry(ctx context.Context, tx *sqlx.Tx, transferID domain.BookTransferID, accountNumber domain.AccountNumber, side domain.Side, amount domain.Money) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO ledger_entries (transaction_type, book_transfer_id, account_id, side, amount_cents)
		SELECT 'book_transfer', $1, account.id, $2, $3
		FROM accounts account
		WHERE account.account_number = $4`,
		transferID.String(),
		string(side),
		amount.Cents(),
		accountNumber.String(),
	)

	return err
}

func assertTransfer(t *testing.T, db *sqlx.DB, fromNumber, toNumber domain.AccountNumber, amount domain.Money, want transferWant) {
	t.Helper()

	ctx := context.Background()
	accounts := NewAccountRepository(db)

	from, err := accounts.GetByNumber(ctx, fromNumber)
	mustNoError(t, "GetByNumber()", err)
	mustEqual(t, "from balance", from.Balance(), want.from)

	to, err := accounts.GetByNumber(ctx, toNumber)
	mustNoError(t, "GetByNumber()", err)
	mustEqual(t, "to balance", to.Balance(), want.to)

	entries := NewLedgerEntryRepository(db)
	fromSum, err := entries.SumByAccountNumber(ctx, fromNumber)
	mustNoError(t, "SumByAccountNumber()", err)
	mustEqual(t, "from ledger sum", fromSum, -amount)

	toSum, err := entries.SumByAccountNumber(ctx, toNumber)
	mustNoError(t, "SumByAccountNumber()", err)
	mustEqual(t, "to ledger sum", toSum, amount)
}

func TestLedger_BookTransfer_EnforcesMatchingEntries(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	from := newAccount(t, db, company.ID, 1000)
	to := newAccount(t, db, company.ID, 0)
	transfer := mustBookTransfer(t, from.Number(), to.Number(), 100)

	type ledgerArgs struct {
		run func(ctx context.Context, tx *sqlx.Tx) error
	}

	tests := []struct {
		name string
		args ledgerArgs
		want string
	}{
		{
			name: "Rejects a Book transfer without Ledger entries.",
			args: ledgerArgs{
				run: func(ctx context.Context, tx *sqlx.Tx) error {
					_, err := NewBookTransferRepository(tx).Create(ctx, company.ID, transfer)
					return err
				},
			},
			want: "23514",
		},
		{
			name: "Rejects a Book transfer with one Ledger entry.",
			args: ledgerArgs{
				run: func(ctx context.Context, tx *sqlx.Tx) error {
					id, err := NewBookTransferRepository(tx).Create(ctx, company.ID, transfer)
					if err != nil {
						return err
					}

					return insertLedgerEntry(ctx, tx, id, from.Number(), domain.SideDebit, 100)
				},
			},
			want: "23514",
		},
		{
			name: "Rejects a debit on the receiving Account.",
			args: ledgerArgs{
				run: func(ctx context.Context, tx *sqlx.Tx) error {
					id, err := NewBookTransferRepository(tx).Create(ctx, company.ID, transfer)
					if err != nil {
						return err
					}

					if err := insertLedgerEntry(ctx, tx, id, to.Number(), domain.SideDebit, 100); err != nil {
						return err
					}

					return insertLedgerEntry(ctx, tx, id, to.Number(), domain.SideCredit, 100)
				},
			},
			want: "23514",
		},
		{
			name: "Rejects a credit with a different amount.",
			args: ledgerArgs{
				run: func(ctx context.Context, tx *sqlx.Tx) error {
					id, err := NewBookTransferRepository(tx).Create(ctx, company.ID, transfer)
					if err != nil {
						return err
					}

					if err := insertLedgerEntry(ctx, tx, id, from.Number(), domain.SideDebit, 100); err != nil {
						return err
					}

					return insertLedgerEntry(ctx, tx, id, to.Number(), domain.SideCredit, 101)
				},
			},
			want: "23514",
		},
		{
			name: "Rejects a delete of a Ledger entry.",
			args: ledgerArgs{
				run: func(ctx context.Context, tx *sqlx.Tx) error {
					var id domain.BookTransferID
					if err := applyTransferTx(ctx, tx, company.ID, transfer, &id); err != nil {
						return err
					}

					_, err := tx.ExecContext(ctx,
						`DELETE FROM ledger_entries WHERE book_transfer_id = $1 AND side = 'debit'`,
						id.String(),
					)
					return err
				},
			},
			want: "23514",
		},
		{
			name: "Rejects an update of a Ledger entry.",
			args: ledgerArgs{
				run: func(ctx context.Context, tx *sqlx.Tx) error {
					var id domain.BookTransferID
					if err := applyTransferTx(ctx, tx, company.ID, transfer, &id); err != nil {
						return err
					}

					_, err := tx.ExecContext(ctx,
						`UPDATE ledger_entries SET amount_cents = amount_cents + 1 WHERE book_transfer_id = $1 AND side = 'credit'`,
						id.String(),
					)
					return err
				},
			},
			want: "23514",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := WithTx(context.Background(), db, func(tx *sqlx.Tx) error {
				return tt.args.run(context.Background(), tx)
			})
			mustPostgresErrorCode(t, "ledger invariant", err, tt.want)
		})
	}
}

func TestTransferFileRepository_ClaimNext_ReturnsQueuedFile(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)

	tx, err := db.BeginTxx(ctx, nil)
	mustNoError(t, "begin transaction", err)

	t.Cleanup(func() { _ = tx.Rollback() })

	// Hide queued files of other tests inside this transaction.
	_, err = tx.ExecContext(ctx, `UPDATE transfer_files SET state = 'processing' WHERE state = 'queued'`)
	mustNoError(t, "hide queued files", err)

	repo := NewTransferFileRepository(tx)
	first, err := repo.Create(ctx, company.ID, time.Now(), 2)
	mustNoError(t, "create first file", err)
	second, err := repo.Create(ctx, company.ID, time.Now(), 3)
	mustNoError(t, "create second file", err)

	claimed, err := repo.ClaimNext(ctx)
	mustNoError(t, "claim first file", err)
	mustEqual(t, "ClaimNext() state", claimed.State, TransferFileStateProcessing)

	other, err := repo.ClaimNext(ctx)
	mustNoError(t, "claim second file", err)
	mustEqual(t, "claimed files differ", claimed.ID != other.ID, true)
	mustEqual(t, "claimed files are the created files",
		fmt.Sprint(sortedPair(claimed.ID, other.ID)) == fmt.Sprint(sortedPair(first.ID, second.ID)),
		true,
	)

	_, err = repo.ClaimNext(ctx)
	mustEqual(t, "ClaimNext() error", errors.Is(err, ErrNotFound), true)

	mustNoError(t, "UpdateProgress()", repo.UpdateProgress(ctx, claimed.ID, 1, 1, 0))
	mustNoError(t, "Finish()", repo.Finish(ctx, claimed.ID, TransferFileStateCompleted))

	finished, err := repo.Get(ctx, company.ID, claimed.ID)
	mustNoError(t, "Get()", err)
	mustEqual(t, "Get() state", finished.State, TransferFileStateCompleted)
	mustEqual(t, "Get() checkpoint", finished.CheckpointRow, 1)
}

func sortedPair(first, second string) []string {
	pair := []string{first, second}
	slices.Sort(pair)

	return pair
}

func TestTransferItemRepository_CreateMany_RecordsResults(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	file, err := NewTransferFileRepository(db).Create(ctx, company.ID, time.Now(), 2)
	mustNoError(t, "create transfer file", err)

	from := newAccount(t, db, company.ID, 100)
	to := newAccount(t, db, company.ID, 0)
	transferID := applyTransfer(t, db, company.ID, from.Number(), to.Number(), 50)

	repo := NewTransferItemRepository(db)
	rows := []TransferItemStaging{
		{RawRow: "row one", RowNumber: 1},
		{RawRow: "row two", RowNumber: 2},
	}
	mustNoError(t, "CreateMany()", repo.CreateMany(ctx, file.ID, rows))

	pending, err := repo.ListPending(ctx, file.ID, 0, 10)
	mustNoError(t, "ListPending()", err)
	mustEqual(t, "ListPending() length", len(pending), len(rows))

	mustNoError(t, "MarkAccepted()", repo.MarkAccepted(ctx, file.ID, 1, transferID))
	mustNoError(t, "MarkRejected()", repo.MarkRejected(ctx, file.ID, 2, domain.ReasonInsufficientFunds))

	assertTransferItem(t, repo, file.ID, 1, TransferItemStatusAccepted, &transferID, nil)
	reason := domain.ReasonInsufficientFunds
	assertTransferItem(t, repo, file.ID, 2, TransferItemStatusRejected, nil, &reason)

	pending, err = repo.ListPending(ctx, file.ID, 0, 10)
	mustNoError(t, "ListPending()", err)
	mustEqual(t, "ListPending() length", len(pending), 0)
}

func assertTransferItem(t *testing.T, repo TransferItemRepository, fileID string, rowNumber int, status TransferItemStatus, transferID *domain.BookTransferID, reason *domain.ReasonCode) {
	t.Helper()

	res, err := repo.Get(context.Background(), fileID, rowNumber)
	mustNoError(t, "Get()", err)
	mustEqual(t, "Get() status", res.Status, status)
	mustEqual(t, "Get() transfer ID", reflect.DeepEqual(res.BookTransferID, transferID), true)
	mustEqual(t, "Get() reason", reflect.DeepEqual(res.ReasonCode, reason), true)
}

func TestAPITokenRepository_Create_StoresHashedToken(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	repo := NewAPITokenRepository(db)

	expiresAt := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	tokenHash := []byte(fmt.Sprintf("hash-%d-%d", time.Now().UnixNano(), testSequence.Add(1)))

	res, err := repo.Create(ctx, company.ID, tokenHash, "sbs_test", &expiresAt)
	mustNoError(t, "Create()", err)
	mustEqual(t, "Create() prefix", res.Prefix, "sbs_test")
	mustEqual(t, "Create() expiry", res.ExpiresAt != nil && res.ExpiresAt.Equal(expiresAt), true)

	found, err := repo.GetByHash(ctx, tokenHash)
	mustNoError(t, "GetByHash()", err)
	mustEqual(t, "GetByHash() ID", found.ID, res.ID)
	mustEqual(t, "GetByHash() company", found.CompanyID, company.ID)

	mustNoError(t, "Revoke()", repo.Revoke(ctx, res.ID))

	revoked, err := repo.GetByHash(ctx, tokenHash)
	mustNoError(t, "GetByHash()", err)
	mustEqual(t, "GetByHash() revoked", revoked.RevokedAt != nil, true)
}

func TestIdempotencyRepository_Create_StoresFirstResult(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	repo := NewIdempotencyRepository(db)

	key := "key-" + fmt.Sprint(testSequence.Add(1))
	requestHash := []byte("request-hash")

	mustNoError(t, "Create()", repo.Create(ctx, company.ID, key, requestHash))
	mustEqual(t, "Create() twice", errors.Is(repo.Create(ctx, company.ID, key, requestHash), ErrStateConflict), true)

	res, err := repo.Get(ctx, company.ID, key)
	mustNoError(t, "Get()", err)
	mustEqual(t, "Get() request hash", string(res.RequestHash), string(requestHash))

	body := []byte(`{"id":"file-1"}`)
	mustNoError(t, "SaveResponse()", repo.SaveResponse(ctx, company.ID, key, 202, body, nil))

	saved, err := repo.Get(ctx, company.ID, key)
	mustNoError(t, "Get()", err)
	mustEqual(t, "Get() response status", saved.ResponseStatus != nil && *saved.ResponseStatus == 202, true)

	var got, want any
	mustNoError(t, "unmarshal response body", json.Unmarshal(saved.ResponseBody, &got))
	mustNoError(t, "unmarshal want body", json.Unmarshal(body, &want))
	mustEqual(t, "Get() response body", reflect.DeepEqual(got, want), true)
}

func TestAccount_UpdateBalance_RejectsNegativeAsServiceRole(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	account := newAccount(t, db, company.ID, 100)

	tests := []struct {
		name string
		args struct {
			balance int64
		}
		want string
	}{
		{
			name: "Rejects a negative balance.",
			args: struct{ balance int64 }{balance: -1},
			want: "23514",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := asServiceRole(t, db, func(ctx context.Context, tx *sqlx.Tx) error {
				_, err := tx.ExecContext(ctx,
					`UPDATE accounts SET balance_cents = $1 WHERE account_number = $2`,
					tt.args.balance,
					account.Number().String(),
				)
				return err
			})
			mustPostgresErrorCode(t, "update balance", err, tt.want)
		})
	}
}

func TestLedgerHistory_Modify_IsDeniedAsServiceRole(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	from := newAccount(t, db, company.ID, 1000)
	to := newAccount(t, db, company.ID, 0)
	transferID := applyTransfer(t, db, company.ID, from.Number(), to.Number(), 100)

	var ledgerID int64
	err := db.GetContext(context.Background(), &ledgerID,
		`SELECT id FROM ledger_entries WHERE book_transfer_id = $1 ORDER BY id LIMIT 1`,
		transferID.String(),
	)
	mustNoError(t, "get ledger entry", err)

	tests := []struct {
		name string
		args serviceRoleStatement
		want string
	}{
		{
			name: "Rejects a ledger entry delete.",
			args: serviceRoleStatement{
				params:    []any{ledgerID},
				statement: `DELETE FROM ledger_entries WHERE id = $1`,
			},
			want: "42501",
		},
		{
			name: "Rejects a ledger entry update.",
			args: serviceRoleStatement{
				params:    []any{ledgerID},
				statement: `UPDATE ledger_entries SET amount_cents = amount_cents + 1 WHERE id = $1`,
			},
			want: "42501",
		},
		{
			name: "Rejects a book transfer delete.",
			args: serviceRoleStatement{
				params:    []any{transferID.String()},
				statement: `DELETE FROM book_transfers WHERE id = $1`,
			},
			want: "42501",
		},
		{
			name: "Rejects a book transfer update.",
			args: serviceRoleStatement{
				params:    []any{transferID.String()},
				statement: `UPDATE book_transfers SET amount_cents = amount_cents + 1 WHERE id = $1`,
			},
			want: "42501",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := asServiceRole(t, db, func(ctx context.Context, tx *sqlx.Tx) error {
				_, err := tx.ExecContext(ctx, tt.args.statement, tt.args.params...)
				return err
			})
			mustPostgresErrorCode(t, "modify ledger history", err, tt.want)
		})
	}
}

func TestSchema_Change_IsDeniedAsServiceRole(t *testing.T) {
	t.Parallel()

	db := testDB(t)

	tests := []struct {
		name string
		args struct {
			statement string
		}
		want string
	}{
		{
			name: "Rejects a table create.",
			args: struct{ statement string }{
				statement: `CREATE TABLE sbs_service_probe (id integer)`,
			},
			want: "42501",
		},
		{
			name: "Rejects a column add.",
			args: struct{ statement string }{
				statement: `ALTER TABLE accounts ADD COLUMN sbs_service_probe integer`,
			},
			want: "42501",
		},
		{
			name: "Rejects an index create.",
			args: struct{ statement string }{
				statement: `CREATE INDEX sbs_service_probe_idx ON accounts (account_number)`,
			},
			want: "42501",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := asServiceRole(t, db, func(ctx context.Context, tx *sqlx.Tx) error {
				_, err := tx.ExecContext(ctx, tt.args.statement)
				return err
			})
			mustPostgresErrorCode(t, "change schema", err, tt.want)
		})
	}
}

func TestRoles_Migrate_KeepsServiceRoleAndDropsMigrator(t *testing.T) {
	t.Parallel()

	db := testDB(t)

	tests := []struct {
		name string
		args string
		want bool
	}{
		{
			name: "Keeps the service role.",
			args: "sbs_service",
			want: true,
		},
		{
			name: "Drops the migrator role.",
			args: "sbs_migrator",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var res bool
			err := db.GetContext(context.Background(), &res,
				`SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`,
				tt.args,
			)
			mustNoError(t, "query role", err)
			mustEqual(t, "role exists", res, tt.want)
		})
	}
}

func TestServiceRole_Connect_UsesServiceRole(t *testing.T) {
	t.Parallel()

	db := serviceDB(t)

	tests := []struct {
		name string
		args string
		want string
	}{
		{
			name: "Connects as the service role.",
			args: `SELECT current_user`,
			want: "sbs_service",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var res string
			err := db.GetContext(context.Background(), &res, tt.args)
			mustNoError(t, "query", err)
			mustEqual(t, "current user", res, tt.want)
		})
	}
}

func TestOpeningBalanceRepository_Load_StoresAccounts(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	repo := NewOpeningBalanceRepository(serviceDB(t))

	tests := []struct {
		name string
		args []domain.OpeningBalance
		want map[domain.AccountNumber]domain.Money
	}{
		{
			name: "Stores every opening balance as an account.",
			args: []domain.OpeningBalance{
				mustOpeningBalance(t, newAccountNumber(t), 500000),
				mustOpeningBalance(t, newAccountNumber(t), 0),
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mustNoError(t, "Load()", repo.Load(context.Background(), company.ID, tt.args))

			accounts := NewAccountRepository(db)
			entries := NewLedgerEntryRepository(db)
			for _, balance := range tt.args {
				res, err := accounts.GetForCompany(context.Background(), company.ID, balance.AccountNumber())
				mustNoError(t, "GetForCompany()", err)
				mustEqual(t, "GetForCompany() balance", res.Balance(), balance.Amount())
				mustEqual(t, "GetForCompany() status", res.Status(), domain.AccountStatusActive)

				ledger, err := entries.ListByAccountNumber(context.Background(), balance.AccountNumber())
				mustNoError(t, "ListByAccountNumber()", err)
				mustEqual(t, "ListByAccountNumber() length", len(ledger), 1)
				mustEqual(t, "ListByAccountNumber() transaction type", ledger[0].TransactionType(), domain.TransactionTypeOpeningBalance)
				mustEqual(t, "ListByAccountNumber() side", ledger[0].Side(), domain.SideCredit)
				mustEqual(t, "ListByAccountNumber() amount", ledger[0].Amount(), balance.Amount())

				sum, err := entries.SumByAccountNumber(context.Background(), balance.AccountNumber())
				mustNoError(t, "SumByAccountNumber()", err)
				mustEqual(t, "SumByAccountNumber()", sum, balance.Amount())
			}
		})
	}
}

func TestLedger_TransactionType_EnforcesEntryShape(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)

	tests := []struct {
		name string
		run  func(ctx context.Context, tx *sqlx.Tx) error
		want string
	}{
		{
			name: "Rejects a Book transfer entry without a Book transfer.",
			run: func(ctx context.Context, tx *sqlx.Tx) error {
				account := newAccount(t, db, company.ID, 0)
				_, err := tx.ExecContext(ctx,
					`INSERT INTO ledger_entries (transaction_type, account_id, side, amount_cents)
					SELECT 'book_transfer', id, 'credit', 100
					FROM accounts
					WHERE account_number = $1`,
					account.Number().String(),
				)
				return err
			},
			want: "23514",
		},
		{
			name: "Rejects a Book transfer entry with a zero amount.",
			run: func(ctx context.Context, tx *sqlx.Tx) error {
				from := newAccount(t, db, company.ID, 1000)
				to := newAccount(t, db, company.ID, 0)
				transferID, err := NewBookTransferRepository(tx).Create(ctx, company.ID, mustBookTransfer(t, from.Number(), to.Number(), 100))
				if err != nil {
					return err
				}

				_, err = tx.ExecContext(ctx,
					`INSERT INTO ledger_entries (transaction_type, book_transfer_id, account_id, side, amount_cents)
					SELECT 'book_transfer', $1, id, 'debit', 0
					FROM accounts
					WHERE account_number = $2`,
					transferID.String(),
					from.Number().String(),
				)
				return err
			},
			want: "23514",
		},
		{
			name: "Rejects an Opening balance entry with a Book transfer.",
			run: func(ctx context.Context, tx *sqlx.Tx) error {
				from := newAccount(t, db, company.ID, 1000)
				to := newAccount(t, db, company.ID, 0)
				transferID := applyTransfer(t, db, company.ID, from.Number(), to.Number(), 100)
				account := newAccount(t, db, company.ID, 0)
				_, err := tx.ExecContext(ctx,
					`INSERT INTO ledger_entries (transaction_type, book_transfer_id, account_id, side, amount_cents)
					SELECT 'opening_balance', $1, id, 'credit', 100
					FROM accounts
					WHERE account_number = $2`,
					transferID.String(),
					account.Number().String(),
				)
				return err
			},
			want: "23514",
		},
		{
			name: "Rejects an Opening balance debit.",
			run: func(ctx context.Context, tx *sqlx.Tx) error {
				account := newAccount(t, db, company.ID, 0)
				_, err := tx.ExecContext(ctx,
					`INSERT INTO ledger_entries (transaction_type, account_id, side, amount_cents)
					SELECT 'opening_balance', id, 'debit', 100
					FROM accounts
					WHERE account_number = $1`,
					account.Number().String(),
				)
				return err
			},
			want: "23514",
		},
		{
			name: "Rejects an unknown transaction type.",
			run: func(ctx context.Context, tx *sqlx.Tx) error {
				account := newAccount(t, db, company.ID, 0)
				_, err := tx.ExecContext(ctx,
					`INSERT INTO ledger_entries (transaction_type, account_id, side, amount_cents)
					SELECT 'unknown', id, 'credit', 100
					FROM accounts
					WHERE account_number = $1`,
					account.Number().String(),
				)
				return err
			},
			want: "23514",
		},
		{
			name: "Accepts a zero Opening balance entry.",
			run: func(ctx context.Context, tx *sqlx.Tx) error {
				account := newAccount(t, db, company.ID, 0)
				_, err := tx.ExecContext(ctx,
					`INSERT INTO ledger_entries (transaction_type, account_id, side, amount_cents)
					SELECT 'opening_balance', id, 'credit', 0
					FROM accounts
					WHERE account_number = $1`,
					account.Number().String(),
				)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			tx, err := db.BeginTxx(ctx, nil)
			mustNoError(t, "begin transaction", err)
			defer func() { _ = tx.Rollback() }()

			err = tt.run(ctx, tx)
			if tt.want == "" {
				mustNoError(t, "insert ledger entry", err)
				return
			}

			mustPostgresErrorCode(t, "insert ledger entry", err, tt.want)
		})
	}
}

func TestOpeningBalanceRepository_Load_RejectsExistingAccount(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	repo := NewOpeningBalanceRepository(serviceDB(t))
	existing := mustOpeningBalance(t, newAccountNumber(t), 500000)
	mustNoError(t, "Load()", repo.Load(context.Background(), company.ID, []domain.OpeningBalance{existing}))

	tests := []struct {
		name string
		args []domain.OpeningBalance
		want error
	}{
		{
			name: "Returns an account exists error.",
			args: []domain.OpeningBalance{
				mustOpeningBalance(t, existing.AccountNumber(), 100),
			},
			want: domain.ErrAccountExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := repo.Load(context.Background(), company.ID, tt.args)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Load() error = %v, want %v", err, tt.want)
			}

			res, err := NewAccountRepository(db).GetForCompany(context.Background(), company.ID, existing.AccountNumber())
			mustNoError(t, "GetForCompany()", err)
			mustEqual(t, "GetForCompany() balance", res.Balance(), existing.Amount())
		})
	}
}

func TestOpeningBalanceRepository_Load_RollsBackOnDuplicate(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	repo := NewOpeningBalanceRepository(serviceDB(t))
	existing := mustOpeningBalance(t, newAccountNumber(t), 500000)
	mustNoError(t, "Load()", repo.Load(context.Background(), company.ID, []domain.OpeningBalance{existing}))

	tests := []struct {
		name string
		args []domain.OpeningBalance
		want error
	}{
		{
			name: "Stores no row when a later row is a duplicate.",
			args: []domain.OpeningBalance{
				mustOpeningBalance(t, newAccountNumber(t), 100),
				mustOpeningBalance(t, existing.AccountNumber(), 200),
			},
			want: ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := repo.Load(context.Background(), company.ID, tt.args)
			if !errors.Is(err, domain.ErrAccountExists) {
				t.Fatalf("Load() error = %v, want %v", err, domain.ErrAccountExists)
			}

			_, err = NewAccountRepository(db).GetForCompany(context.Background(), company.ID, tt.args[0].AccountNumber())
			if !errors.Is(err, tt.want) {
				t.Errorf("GetForCompany() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestOpeningBalanceRepository_Load_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	repo := NewOpeningBalanceRepository(serviceDB(t))

	tests := []struct {
		name string
		args []domain.OpeningBalance
		want error
	}{
		{
			name: "Rejects an empty file.",
			args: nil,
			want: ErrInvalidArgument,
		},
		{
			name: "Rejects an Opening balance without an account number.",
			args: []domain.OpeningBalance{
				{},
			},
			want: domain.ErrInvalidAccountNumber,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := repo.Load(context.Background(), company.ID, tt.args)
			if !errors.Is(err, tt.want) {
				t.Errorf("Load() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCompanyRepository_Get_ReturnsStoredCompany(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	repo := NewCompanyRepository(db)
	company := newCompany(t, db)

	tests := []struct {
		args domain.CompanyID
		name string
		want struct {
			company Company
			err     error
		}
	}{
		{
			name: "Returns the stored company.",
			args: company.ID,
			want: struct {
				company Company
				err     error
			}{company: company},
		},
		{
			name: "Reports an unknown company as not found.",
			args: domain.CompanyID("22222222-2222-4222-8222-222222222222"),
			want: struct {
				company Company
				err     error
			}{err: ErrNotFound},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := repo.Get(context.Background(), tt.args)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("Get() error = %v, want %v", err, tt.want.err)
			}
			mustEqual(t, "Get()", res, tt.want.company)
		})
	}
}

func TestReadiness_Ready_ChecksTheDatabase(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	closed := testDB(t)
	if err := closed.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	tests := []struct {
		args    *sqlx.DB
		name    string
		wantErr bool
	}{
		{
			name: "Accepts a migrated database.",
			args: db,
		},
		{
			name:    "Rejects a closed database.",
			args:    closed,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := NewReadiness(tt.args).Ready(context.Background())
			if tt.wantErr != (err != nil) {
				t.Errorf("Ready() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAccountRepository_LockByNumber_ReturnsAccount(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	account := newAccount(t, db, company.ID, 500)

	tests := []struct {
		args domain.AccountNumber
		name string
		want struct {
			account domain.Account
			err     error
		}
	}{
		{
			name: "Locks the account.",
			args: account.Number(),
			want: struct {
				account domain.Account
				err     error
			}{account: account},
		},
		{
			name: "Reports an unknown account as not found.",
			args: newAccountNumber(t),
			want: struct {
				account domain.Account
				err     error
			}{err: ErrNotFound},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var res domain.Account
			err := WithTx(context.Background(), db, func(tx *sqlx.Tx) error {
				var err error
				res, err = NewAccountRepository(tx).LockByNumber(context.Background(), tt.args)
				return err
			})
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("LockByNumber() error = %v, want %v", err, tt.want.err)
			}
			mustEqual(t, "LockByNumber()", res, tt.want.account)
		})
	}
}

func TestLedgerEntryRepository_ListByAccountNumber_ReturnsEntries(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	from := newAccount(t, db, company.ID, 1000)
	to := newAccount(t, db, company.ID, 0)
	applyTransfer(t, db, company.ID, from.Number(), to.Number(), 100)
	empty := newAccount(t, db, company.ID, 0)

	tests := []struct {
		args domain.AccountNumber
		name string
		want int
	}{
		{name: "Returns the debit entry.", args: from.Number(), want: 1},
		{name: "Returns the credit entry.", args: to.Number(), want: 1},
		{name: "Returns no entry for an account without transfers.", args: empty.Number(), want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := NewLedgerEntryRepository(db).ListByAccountNumber(context.Background(), tt.args)
			mustNoError(t, "ListByAccountNumber()", err)
			mustEqual(t, "ListByAccountNumber() length", len(res), tt.want)
		})
	}
}

func TestTransferItemRepository_ListByFile_ReturnsRows(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	file, err := NewTransferFileRepository(db).Create(ctx, company.ID, time.Now(), 2)
	mustNoError(t, "create transfer file", err)

	repo := NewTransferItemRepository(db)
	rows := []TransferItemStaging{
		{RawRow: "row one", RowNumber: 1},
		{RawRow: "row two", RowNumber: 2},
	}
	mustNoError(t, "CreateMany()", repo.CreateMany(ctx, file.ID, rows))

	tests := []struct {
		args struct {
			afterRow int
			limit    int
		}
		name string
		want struct {
			err  bool
			rows []int
		}
	}{
		{
			name: "Returns every row.",
			args: struct {
				afterRow int
				limit    int
			}{limit: 10},
			want: struct {
				err  bool
				rows []int
			}{rows: []int{1, 2}},
		},
		{
			name: "Returns the rows after the cursor.",
			args: struct {
				afterRow int
				limit    int
			}{afterRow: 1, limit: 10},
			want: struct {
				err  bool
				rows []int
			}{rows: []int{2}},
		},
		{
			name: "Returns one row for a limit of one.",
			args: struct {
				afterRow int
				limit    int
			}{limit: 1},
			want: struct {
				err  bool
				rows []int
			}{rows: []int{1}},
		},
		{
			name: "Rejects a zero limit.",
			args: struct {
				afterRow int
				limit    int
			}{limit: 0},
			want: struct {
				err  bool
				rows []int
			}{err: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := repo.ListByFile(ctx, file.ID, tt.args.afterRow, tt.args.limit)
			if tt.want.err {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("ListByFile() error = %v, want %v", err, ErrInvalidArgument)
				}
				return
			}
			mustNoError(t, "ListByFile()", err)

			numbers := make([]int, 0, len(res))
			for _, item := range res {
				numbers = append(numbers, item.RowNumber)
			}
			mustSliceEqual(t, "ListByFile() rows", numbers, tt.want.rows)
		})
	}
}

// uploadKey returns an Idempotency key that is unique within the test run.
func uploadKey() string {
	return fmt.Sprintf("upload-key-%d-%d", time.Now().UnixNano(), testSequence.Add(1))
}

// uploadRead returns a read function that writes rows and returns a fixed hash.
func uploadRead(rows []string, requestHash []byte, readErr error) func(transferfile.RowWriter) ([]byte, error) {
	return func(w transferfile.RowWriter) ([]byte, error) {
		for index, raw := range rows {
			if err := w.WriteRow(context.Background(), index+1, raw); err != nil {
				return nil, err
			}
		}

		if readErr != nil {
			return requestHash, readErr
		}

		return requestHash, nil
	}
}

// countTransferFiles returns the number of Transfer files of a Company.
func countTransferFiles(t *testing.T, db *sqlx.DB, companyID domain.CompanyID) int {
	t.Helper()

	var count int
	err := db.GetContext(context.Background(), &count,
		`SELECT count(*) FROM transfer_files WHERE company_id = $1`,
		companyID.String(),
	)
	mustNoError(t, "count transfer files", err)

	return count
}

func TestTransferUploadRepository_Upload_StagesFile(t *testing.T) {
	t.Parallel()

	valueDate := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		args struct {
			rows []string
		}
		fields struct {
			readErr error
		}
		name string
		want struct {
			err      error
			rowCount int
			state    TransferFileState
		}
	}{
		{
			name: "Stages every row and queues the file.",
			args: struct {
				rows []string
			}{rows: []string{
				"1111234522226789,1212343433335665,500.00",
				"3212343433335755,2222123433331212,1000.00",
			}},
			want: struct {
				err      error
				rowCount int
				state    TransferFileState
			}{rowCount: 2, state: TransferFileStateQueued},
		},
		{
			name: "Stores no file when the read fails.",
			args: struct {
				rows []string
			}{rows: []string{
				"1111234522226789,1212343433335665,500.00",
			}},
			fields: struct {
				readErr error
			}{readErr: ErrInvalidArgument},
			want: struct {
				err      error
				rowCount int
				state    TransferFileState
			}{err: ErrInvalidArgument},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := testDB(t)
			company := newCompany(t, db)
			repo := NewTransferUploadRepository(serviceDB(t))
			request := transferfile.Request{IdempotencyKey: uploadKey(), ValueDate: valueDate}

			res, err := repo.Upload(context.Background(), company.ID, request,
				uploadRead(tt.args.rows, []byte("request-hash"), tt.fields.readErr))
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("Upload() error = %v, want %v", err, tt.want.err)
			}

			if tt.want.err != nil {
				mustEqual(t, "Upload() file count", countTransferFiles(t, db, company.ID), 0)
				return
			}

			mustEqual(t, "Upload() status", res.Status, transferfile.StatusAccepted)
			mustEqual(t, "Upload() replayed", res.Replayed, false)
			mustEqual(t, "Upload() file count", countTransferFiles(t, db, company.ID), 1)

			file, err := NewTransferFileRepository(db).Get(context.Background(), company.ID, res.TransferFileID)
			mustNoError(t, "Get()", err)
			mustEqual(t, "Get() row count", file.RowCount, tt.want.rowCount)
			mustEqual(t, "Get() state", file.State, tt.want.state)

			items, err := NewTransferItemRepository(db).ListByFile(context.Background(), res.TransferFileID, 0, 10)
			mustNoError(t, "ListByFile()", err)
			mustEqual(t, "ListByFile() length", len(items), tt.want.rowCount)
			for index, item := range items {
				mustEqual(t, "ListByFile() raw row", item.RawRow, tt.args.rows[index])
				mustEqual(t, "ListByFile() row number", item.RowNumber, index+1)
			}
		})
	}
}

func TestTransferUploadRepository_Upload_HandlesIdempotency(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			firstHash string
			nextHash  string
		}
		name string
		want struct {
			conflict bool
			replayed bool
		}
	}{
		{
			name: "Replays the first result for the same content.",
			args: struct {
				firstHash string
				nextHash  string
			}{firstHash: "first-hash", nextHash: "first-hash"},
			want: struct {
				conflict bool
				replayed bool
			}{replayed: true},
		},
		{
			name: "Rejects the same key with different content.",
			args: struct {
				firstHash string
				nextHash  string
			}{firstHash: "first-hash", nextHash: "next-hash"},
			want: struct {
				conflict bool
				replayed bool
			}{conflict: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := testDB(t)
			company := newCompany(t, db)
			repo := NewTransferUploadRepository(serviceDB(t))
			request := transferfile.Request{
				IdempotencyKey: uploadKey(),
				ValueDate:      time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
			}
			rows := []string{"1111234522226789,1212343433335665,500.00"}

			first, err := repo.Upload(context.Background(), company.ID, request,
				uploadRead(rows, []byte(tt.args.firstHash), nil))
			mustNoError(t, "first Upload()", err)

			next, err := repo.Upload(context.Background(), company.ID, request,
				uploadRead(rows, []byte(tt.args.nextHash), nil))
			if tt.want.conflict {
				if !errors.Is(err, transferfile.ErrIdempotencyConflict) {
					t.Fatalf("Upload() error = %v, want %v", err, transferfile.ErrIdempotencyConflict)
				}
				return
			}

			mustNoError(t, "next Upload()", err)
			mustEqual(t, "Upload() replayed", next.Replayed, tt.want.replayed)
			mustEqual(t, "Upload() file ID", next.TransferFileID, first.TransferFileID)
			mustEqual(t, "Upload() file count", countTransferFiles(t, db, company.ID), 1)

			var firstBody, nextBody any
			mustNoError(t, "unmarshal first body", json.Unmarshal(first.Body, &firstBody))
			mustNoError(t, "unmarshal next body", json.Unmarshal(next.Body, &nextBody))
			mustEqual(t, "Upload() body", reflect.DeepEqual(nextBody, firstBody), true)
		})
	}
}

func TestTransferUploadRepository_Upload_StoresNoFileForMalformedFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			input string
		}
		name string
		want struct {
			err  error
			rows int
		}
	}{
		{
			name: "Returns the row number and stores no file.",
			args: struct {
				input string
			}{input: "1111234522226789,1212343433335665,500.00\nbad,row\n"},
			want: struct {
				err  error
				rows int
			}{err: csvfile.ErrWrongFieldCount},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := testDB(t)
			company := newCompany(t, db)
			service := transferfile.NewService(NewTransferUploadRepository(serviceDB(t)), 10)
			request := transferfile.Request{
				IdempotencyKey: uploadKey(),
				ValueDate:      time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
			}

			_, err := service.Upload(context.Background(), company.ID, request, strings.NewReader(tt.args.input))
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("Upload() error = %v, want %v", err, tt.want.err)
			}

			var fileErr *csvfile.Error
			if !errors.As(err, &fileErr) || fileErr.Row != 2 {
				t.Errorf("Upload() row error = %v, want row 2", err)
			}

			mustEqual(t, "Upload() file count", countTransferFiles(t, db, company.ID), tt.want.rows)
		})
	}
}

//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/app/accountread"
	"github.com/clintabrown/sbs/internal/app/transferread"
	"github.com/clintabrown/sbs/internal/domain"
)

func TestTransferReadRepository_Get_ReturnsFile(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)
	other := newCompany(t, db)

	file, err := NewTransferFileRepository(db).Create(ctx, company.ID, time.Now(), 2)
	mustNoError(t, "create transfer file", err)

	repo := NewTransferReadRepository(db)

	tests := []struct {
		args struct {
			companyID domain.CompanyID
		}
		name string
		want struct {
			err   error
			id    string
			state transferread.State
		}
	}{
		{
			name: "Returns the file of the Company.",
			args: struct {
				companyID domain.CompanyID
			}{companyID: company.ID},
			want: struct {
				err   error
				id    string
				state transferread.State
			}{id: file.ID, state: transferread.StateQueued},
		},
		{
			name: "Reports another Company's file as not found.",
			args: struct {
				companyID domain.CompanyID
			}{companyID: other.ID},
			want: struct {
				err   error
				id    string
				state transferread.State
			}{err: transferread.ErrNotFound},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := repo.Get(ctx, tt.args.companyID, file.ID)
			if tt.want.err != nil {
				if !errors.Is(err, tt.want.err) {
					t.Fatalf("Get() error = %v, want %v", err, tt.want.err)
				}
				return
			}
			mustNoError(t, "Get()", err)
			mustEqual(t, "Get() ID", res.ID, tt.want.id)
			mustEqual(t, "Get() state", res.State, tt.want.state)
		})
	}
}

func TestTransferReadRepository_ListItems_PagesByRow(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	ctx := context.Background()
	company := newCompany(t, db)

	file, err := NewTransferFileRepository(db).Create(ctx, company.ID, time.Now(), 3)
	mustNoError(t, "create transfer file", err)

	rows := []TransferItemStaging{
		{RawRow: "row one", RowNumber: 1},
		{RawRow: "row two", RowNumber: 2},
		{RawRow: "row three", RowNumber: 3},
	}
	mustNoError(t, "stage transfer items", NewTransferItemRepository(db).CreateMany(ctx, file.ID, rows))

	repo := NewTransferReadRepository(db)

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
			}{rows: []int{1, 2, 3}},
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
			}{rows: []int{2, 3}},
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

			res, err := repo.ListItems(ctx, file.ID, tt.args.afterRow, tt.args.limit)
			if tt.want.err {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("ListItems() error = %v, want %v", err, ErrInvalidArgument)
				}
				return
			}
			mustNoError(t, "ListItems()", err)

			numbers := make([]int, 0, len(res))
			for _, item := range res {
				numbers = append(numbers, item.RowNumber)
			}
			mustSliceEqual(t, "ListItems() rows", numbers, tt.want.rows)
		})
	}
}

func TestAccountReadRepository_GetForCompany_ReturnsAccount(t *testing.T) {
	t.Parallel()

	db := testDB(t)
	company := newCompany(t, db)
	other := newCompany(t, db)
	account := newAccount(t, db, company.ID, 100)

	repo := NewAccountReadRepository(db)

	tests := []struct {
		args struct {
			companyID domain.CompanyID
		}
		name string
		want struct {
			err    error
			number domain.AccountNumber
		}
	}{
		{
			name: "Returns the account of the Company.",
			args: struct {
				companyID domain.CompanyID
			}{companyID: company.ID},
			want: struct {
				err    error
				number domain.AccountNumber
			}{number: account.Number()},
		},
		{
			name: "Reports another Company's account as not found.",
			args: struct {
				companyID domain.CompanyID
			}{companyID: other.ID},
			want: struct {
				err    error
				number domain.AccountNumber
			}{err: accountread.ErrNotFound},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := repo.GetForCompany(context.Background(), tt.args.companyID, account.Number())
			if tt.want.err != nil {
				if !errors.Is(err, tt.want.err) {
					t.Fatalf("GetForCompany() error = %v, want %v", err, tt.want.err)
				}
				return
			}
			mustNoError(t, "GetForCompany()", err)
			mustEqual(t, "GetForCompany() number", res.Number(), tt.want.number)
		})
	}
}

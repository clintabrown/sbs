package transferread

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/domain"
)

const testCompanyID = domain.CompanyID("11111111-1111-4111-8111-111111111111")

// errStore is a failure of the store.
var errStore = errors.New("database is down")

// fileArgs is the request of one File test case.
type fileArgs struct {
	id string
}

// fileFields is the store state of one File test case.
type fileFields struct {
	err  error
	file File
}

// fileWant is the expected result of one File test case.
type fileWant struct {
	err  error
	file File
}

// resultsArgs is the request of one Results test case.
type resultsArgs struct {
	afterRow int
	limit    int
}

// resultsFields is the store state of one Results test case.
type resultsFields struct {
	exists    bool
	existsErr error
	items     []Item
	listErr   error
}

// resultsWant is the expected result of one Results test case.
type resultsWant struct {
	afterRow  int
	err       error
	hasMore   bool
	items     []Item
	limit     int
	listCalls int
}

// testFile returns a Transfer file for the tests.
func testFile() File {
	return File{
		AcceptedCount: 1,
		CreatedAt:     time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC),
		ID:            "11111111-1111-4111-8111-111111111111",
		RejectedCount: 1,
		RowCount:      2,
		State:         StateQueued,
		ValueDate:     time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
	}
}

// fakeStore records the calls of the service.
type fakeStore struct {
	afterRow  int
	exists    bool
	existsErr error
	file      File
	getErr    error
	items     []Item
	limit     int
	listCalls int
	listErr   error
}

func (f *fakeStore) ExistsForCompany(context.Context, domain.CompanyID, string) (bool, error) {
	return f.exists, f.existsErr
}

func (f *fakeStore) Get(context.Context, domain.CompanyID, string) (File, error) {
	return f.file, f.getErr
}

func (f *fakeStore) ListItems(_ context.Context, _ string, afterRow, limit int) ([]Item, error) {
	f.afterRow = afterRow
	f.limit = limit
	f.listCalls++

	return f.items, f.listErr
}

func TestService_File_ReturnsFile(t *testing.T) {
	t.Parallel()

	file := testFile()

	tests := []struct {
		args   fileArgs
		fields fileFields
		name   string
		want   fileWant
	}{
		{
			name:   "Returns the file.",
			args:   fileArgs{id: file.ID},
			fields: fileFields{file: file},
			want:   fileWant{file: file},
		},
		{
			name:   "Returns a not found error.",
			args:   fileArgs{id: file.ID},
			fields: fileFields{err: ErrNotFound},
			want:   fileWant{err: ErrNotFound},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := NewService(&fakeStore{file: tt.fields.file, getErr: tt.fields.err})

			res, err := service.File(context.Background(), testCompanyID, tt.args.id)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("File() error = %v, want %v", err, tt.want.err)
			}
			if res != tt.want.file {
				t.Errorf("File() = %v, want %v", res, tt.want.file)
			}
		})
	}
}

func TestService_Results_ReturnsPage(t *testing.T) {
	t.Parallel()

	first := Item{RawRow: "row one", RowNumber: 1, Status: StatusAccepted}
	second := Item{RawRow: "row two", RowNumber: 2, Status: StatusRejected}
	third := Item{RawRow: "row three", RowNumber: 3, Status: StatusPending}

	tests := []struct {
		args   resultsArgs
		fields resultsFields
		name   string
		want   resultsWant
	}{
		{
			name:   "Returns a page with more rows.",
			args:   resultsArgs{afterRow: 1, limit: 2},
			fields: resultsFields{exists: true, items: []Item{second, third, first}},
			want: resultsWant{
				afterRow:  1,
				hasMore:   true,
				items:     []Item{second, third},
				limit:     3,
				listCalls: 1,
			},
		},
		{
			name:   "Returns the last page.",
			args:   resultsArgs{limit: 2},
			fields: resultsFields{exists: true, items: []Item{first, second}},
			want: resultsWant{
				items:     []Item{first, second},
				limit:     3,
				listCalls: 1,
			},
		},
		{
			name: "Returns a not found error for another Company file.",
			args: resultsArgs{limit: 10},
			want: resultsWant{err: ErrNotFound},
		},
		{
			name: "Rejects a zero limit.",
			args: resultsArgs{limit: 0},
			want: resultsWant{err: ErrInvalidArgument},
		},
		{
			name: "Rejects a negative row.",
			args: resultsArgs{afterRow: -1, limit: 10},
			want: resultsWant{err: ErrInvalidArgument},
		},
		{
			name:   "Returns a store error.",
			args:   resultsArgs{limit: 10},
			fields: resultsFields{exists: true, listErr: errStore},
			want:   resultsWant{err: errStore, limit: 11, listCalls: 1},
		},
		{
			name:   "Returns a store error for the ownership check.",
			args:   resultsArgs{limit: 10},
			fields: resultsFields{existsErr: errStore},
			want:   resultsWant{err: errStore},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &fakeStore{
				exists:    tt.fields.exists,
				existsErr: tt.fields.existsErr,
				items:     tt.fields.items,
				listErr:   tt.fields.listErr,
			}
			service := NewService(store)

			res, err := service.Results(context.Background(), testCompanyID, testFile().ID, tt.args.limit, tt.args.afterRow)
			assertResults(t, res, err, store, tt.want)
		})
	}
}

// assertResults checks the result of a Results call.
func assertResults(t *testing.T, res ResultsPage, err error, store *fakeStore, want resultsWant) {
	t.Helper()

	if want.err != nil {
		assertResultsError(t, err, store, want)
		return
	}

	assertResultsPage(t, res, err, store, want)
}

// assertResultsError checks a failed Results call.
func assertResultsError(t *testing.T, err error, store *fakeStore, want resultsWant) {
	t.Helper()

	if !errors.Is(err, want.err) {
		t.Fatalf("Results() error = %v, want %v", err, want.err)
	}

	if store.listCalls != want.listCalls {
		t.Errorf("ListItems() calls = %d, want %d", store.listCalls, want.listCalls)
	}
}

// assertResultsPage checks a successful Results call.
func assertResultsPage(t *testing.T, res ResultsPage, err error, store *fakeStore, want resultsWant) {
	t.Helper()

	if err != nil {
		t.Fatalf("Results() error = %v, want nil", err)
	}

	if res.HasMore != want.hasMore {
		t.Errorf("Results() has more = %v, want %v", res.HasMore, want.hasMore)
	}

	if len(res.Items) != len(want.items) {
		t.Fatalf("Results() items = %d, want %d", len(res.Items), len(want.items))
	}

	for i := range res.Items {
		if res.Items[i].RowNumber != want.items[i].RowNumber {
			t.Errorf("Results() item %d row = %d, want %d", i, res.Items[i].RowNumber, want.items[i].RowNumber)
		}
	}

	if store.afterRow != want.afterRow {
		t.Errorf("ListItems() after row = %d, want %d", store.afterRow, want.afterRow)
	}

	if store.limit != want.limit {
		t.Errorf("ListItems() limit = %d, want %d", store.limit, want.limit)
	}
}

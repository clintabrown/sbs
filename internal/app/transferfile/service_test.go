package transferfile

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
)

const testCompanyID = domain.CompanyID("11111111-1111-4111-8111-111111111111")

// stagedRow is one row that the service wrote.
type stagedRow struct {
	Number int
	Raw    string
}

// uploadArgs is the input of one test case.
type uploadArgs struct {
	input     string
	valueDate time.Time
}

// uploadFields is the service and writer state of one test case.
type uploadFields struct {
	maxRows  int
	writeErr error
}

// uploadWant is the expected outcome of one test case.
type uploadWant struct {
	err  error
	row  int
	rows []stagedRow
}

// fakeStore runs the read function and records its rows.
type fakeStore struct {
	called    bool
	companyID domain.CompanyID
	hash      []byte
	request   Request
	rows      []stagedRow
	writeErr  error
}

func (f *fakeStore) Upload(_ context.Context, companyID domain.CompanyID, request Request, read func(RowWriter) ([]byte, error)) (Result, error) {
	f.called = true
	f.companyID = companyID
	f.request = request

	hash, err := read(&fakeRowWriter{rows: &f.rows, err: f.writeErr})
	f.hash = hash
	if err != nil {
		return Result{}, err
	}

	return Result{Status: StatusAccepted}, nil
}

// fakeRowWriter records rows and returns a fixed error.
type fakeRowWriter struct {
	err  error
	rows *[]stagedRow
}

func (w *fakeRowWriter) WriteRow(_ context.Context, rowNumber int, rawRow string) error {
	if w.err != nil {
		return w.err
	}

	*w.rows = append(*w.rows, stagedRow{Number: rowNumber, Raw: rawRow})

	return nil
}

func TestService_Upload_StagesRows(t *testing.T) {
	t.Parallel()

	valueDate := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		args   uploadArgs
		fields uploadFields
		name   string
		want   uploadWant
	}{
		{
			name: "Stages every row in file order.",
			args: uploadArgs{
				input:     "1111234522226789,1212343433335665,500.00\n3212343433335755,2222123433331212,1000.00\n",
				valueDate: valueDate,
			},
			fields: uploadFields{maxRows: 10},
			want: uploadWant{rows: []stagedRow{
				{Number: 1, Raw: "1111234522226789,1212343433335665,500.00"},
				{Number: 2, Raw: "3212343433335755,2222123433331212,1000.00"},
			}},
		},
		{
			name: "Returns the row number of a row with two fields.",
			args: uploadArgs{
				input:     "1111234522226789,1212343433335665,500.00\n1111234522226789,500.00\n",
				valueDate: valueDate,
			},
			fields: uploadFields{maxRows: 10},
			want: uploadWant{
				err: csvfile.ErrWrongFieldCount,
				row: 2,
				rows: []stagedRow{
					{Number: 1, Raw: "1111234522226789,1212343433335665,500.00"},
				},
			},
		},
		{
			name:   "Returns an empty file error.",
			args:   uploadArgs{input: "", valueDate: valueDate},
			fields: uploadFields{maxRows: 10},
			want:   uploadWant{err: csvfile.ErrEmptyFile},
		},
		{
			name: "Returns the writer error.",
			args: uploadArgs{
				input:     "1111234522226789,1212343433335665,500.00\n",
				valueDate: valueDate,
			},
			fields: uploadFields{maxRows: 10, writeErr: errors.New("database is down")},
			want:   uploadWant{err: errors.New("database is down")},
		},
		{
			name: "Rejects a file above the row limit.",
			args: uploadArgs{
				input:     "1111234522226789,1212343433335665,500.00\n3212343433335755,2222123433331212,1000.00\n",
				valueDate: valueDate,
			},
			fields: uploadFields{maxRows: 1},
			want: uploadWant{
				err: csvfile.ErrTooManyRows,
				row: 2,
				rows: []stagedRow{
					{Number: 1, Raw: "1111234522226789,1212343433335665,500.00"},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &fakeStore{writeErr: tt.fields.writeErr}
			service := NewService(store, tt.fields.maxRows)

			res, err := service.Upload(context.Background(), testCompanyID, Request{
				IdempotencyKey: "key",
				ValueDate:      tt.args.valueDate,
			}, strings.NewReader(tt.args.input))

			assertUpload(t, res, err, store, tt.want)
		})
	}
}

// assertUpload checks the outcome of one upload.
func assertUpload(t *testing.T, res Result, err error, store *fakeStore, want uploadWant) {
	t.Helper()

	assertUploadError(t, err, want.err)
	assertUploadStatus(t, res)
	assertUploadRow(t, err, want.row)

	if !reflect.DeepEqual(store.rows, want.rows) {
		t.Errorf("Upload() rows = %v, want %v", store.rows, want.rows)
	}

	if store.called && store.companyID != testCompanyID {
		t.Errorf("Upload() company = %s, want %s", store.companyID, testCompanyID)
	}
}

// assertUploadError checks the upload error.
func assertUploadError(t *testing.T, err, want error) {
	t.Helper()

	if want == nil {
		if err != nil {
			t.Fatalf("Upload() error = %v, want nil", err)
		}
		return
	}

	if err == nil {
		t.Fatalf("Upload() error = nil, want %v", want)
	}

	if !errors.Is(err, want) && err.Error() != want.Error() {
		t.Fatalf("Upload() error = %v, want %v", err, want)
	}
}

// assertUploadStatus checks the upload status.
func assertUploadStatus(t *testing.T, res Result) {
	t.Helper()

	if res.Status != 0 && res.Status != StatusAccepted {
		t.Errorf("Upload() status = %d, want %d", res.Status, StatusAccepted)
	}
}

// assertUploadRow checks the row number of a file error.
func assertUploadRow(t *testing.T, err error, want int) {
	t.Helper()

	var fileErr *csvfile.Error
	if errors.As(err, &fileErr) && fileErr.Row != want {
		t.Errorf("Upload() row = %d, want %d", fileErr.Row, want)
	}
}

func TestService_Upload_HashesValueDateAndContent(t *testing.T) {
	t.Parallel()

	const body = "1111234522226789,1212343433335665,500.00\n"
	first := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	second := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		args struct {
			firstDate  time.Time
			firstInput string
			nextDate   time.Time
			nextInput  string
		}
		name string
		want bool
	}{
		{
			name: "Returns the same hash for the same request.",
			args: struct {
				firstDate  time.Time
				firstInput string
				nextDate   time.Time
				nextInput  string
			}{firstDate: first, firstInput: body, nextDate: first, nextInput: body},
			want: true,
		},
		{
			name: "Returns a different hash for another Value date.",
			args: struct {
				firstDate  time.Time
				firstInput string
				nextDate   time.Time
				nextInput  string
			}{firstDate: first, firstInput: body, nextDate: second, nextInput: body},
			want: false,
		},
		{
			name: "Returns a different hash for other content.",
			args: struct {
				firstDate  time.Time
				firstInput string
				nextDate   time.Time
				nextInput  string
			}{firstDate: first, firstInput: body, nextDate: first, nextInput: body + body},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			firstStore := &fakeStore{}
			_, err := NewService(firstStore, 10).Upload(context.Background(), testCompanyID,
				Request{IdempotencyKey: "key", ValueDate: tt.args.firstDate}, strings.NewReader(tt.args.firstInput))
			if err != nil {
				t.Fatalf("Upload() error = %v, want nil", err)
			}

			nextStore := &fakeStore{}
			_, err = NewService(nextStore, 10).Upload(context.Background(), testCompanyID,
				Request{IdempotencyKey: "key", ValueDate: tt.args.nextDate}, strings.NewReader(tt.args.nextInput))
			if err != nil {
				t.Fatalf("Upload() error = %v, want nil", err)
			}

			res := string(firstStore.hash) == string(nextStore.hash)
			if res != tt.want {
				t.Errorf("hashes equal = %v, want %v", res, tt.want)
			}
		})
	}
}

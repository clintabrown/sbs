package postgres

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/app/transferworker"
	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
	"github.com/lib/pq"
)

func TestIsTransient_ClassifiesErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args error
		name string
		want struct {
			marked    bool
			transient bool
		}
	}{
		{
			name: "Rejects a nil error.",
			args: nil,
		},
		{
			name: "Accepts a deadline.",
			args: context.DeadlineExceeded,
			want: struct {
				marked    bool
				transient bool
			}{marked: true, transient: true},
		},
		{
			name: "Accepts a bad connection.",
			args: driver.ErrBadConn,
			want: struct {
				marked    bool
				transient bool
			}{marked: true, transient: true},
		},
		{
			name: "Accepts a serialization failure.",
			args: &pq.Error{Code: "40001"},
			want: struct {
				marked    bool
				transient bool
			}{marked: true, transient: true},
		},
		{
			name: "Accepts a wrapped deadlock.",
			args: fmt.Errorf("apply chunk: %w", &pq.Error{Code: "40P01"}),
			want: struct {
				marked    bool
				transient bool
			}{marked: true, transient: true},
		},
		{
			name: "Rejects a constraint violation.",
			args: &pq.Error{Code: "23514"},
			want: struct {
				marked    bool
				transient bool
			}{},
		},
		{
			name: "Rejects a cancellation.",
			args: context.Canceled,
			want: struct {
				marked    bool
				transient bool
			}{},
		},
		{
			name: "Rejects another error.",
			args: errors.New("row is malformed"),
			want: struct {
				marked    bool
				transient bool
			}{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := isTransient(tt.args); res != tt.want.transient {
				t.Errorf("isTransient() = %t, want %t", res, tt.want.transient)
			}

			if res := errors.Is(wrapTransient(tt.args), transferworker.ErrTransient); res != tt.want.marked {
				t.Errorf("wrapTransient() marked = %t, want %t", res, tt.want.marked)
			}
		})
	}
}

func TestWorkerFile_MapsFile(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	valueDate := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		args TransferFile
		name string
		want transferworker.File
	}{
		{
			name: "Maps every field of a Transfer file.",
			args: TransferFile{
				AcceptedCount: 2,
				CheckpointRow: 3,
				CompanyID:     domain.CompanyID("11111111-1111-4111-8111-111111111111"),
				CreatedAt:     createdAt,
				ID:            "file-1",
				RejectedCount: 1,
				RowCount:      3,
				State:         TransferFileStateProcessing,
				ValueDate:     valueDate,
			},
			want: transferworker.File{
				AcceptedCount: 2,
				CheckpointRow: 3,
				CompanyID:     domain.CompanyID("11111111-1111-4111-8111-111111111111"),
				ID:            "file-1",
				RejectedCount: 1,
				RowCount:      3,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := workerFile(tt.args)
			if res != tt.want {
				t.Errorf("workerFile() = %+v, want %+v", res, tt.want)
			}
		})
	}
}

func TestSplitRow_ReturnsFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args string
		name string
		want struct {
			fields []string
			err    error
			anyErr bool
		}
	}{
		{
			name: "Returns three plain fields.",
			args: "1111234522226789,1212343433335665,500.00",
			want: struct {
				fields []string
				err    error
				anyErr bool
			}{fields: []string{"1111234522226789", "1212343433335665", "500.00"}},
		},
		{
			name: "Returns quoted fields.",
			args: `"1111234522226789","1212343433335665","500.00"`,
			want: struct {
				fields []string
				err    error
				anyErr bool
			}{fields: []string{"1111234522226789", "1212343433335665", "500.00"}},
		},
		{
			name: "Rejects a row with two fields.",
			args: "1111234522226789,500.00",
			want: struct {
				fields []string
				err    error
				anyErr bool
			}{err: csvfile.ErrWrongFieldCount},
		},
		{
			name: "Rejects a malformed row.",
			args: `"1111234522226789,1212343433335665,500.00`,
			want: struct {
				fields []string
				err    error
				anyErr bool
			}{anyErr: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := splitRow(tt.args)

			if tt.want.anyErr {
				if err == nil {
					t.Fatal("splitRow() error = nil, want an error")
				}

				return
			}

			if !errors.Is(err, tt.want.err) {
				t.Fatalf("splitRow() error = %v, want %v", err, tt.want.err)
			}

			if len(res) != len(tt.want.fields) {
				t.Fatalf("splitRow() = %v, want %v", res, tt.want.fields)
			}

			for index := range tt.want.fields {
				if res[index] != tt.want.fields[index] {
					t.Errorf("splitRow()[%d] = %q, want %q", index, res[index], tt.want.fields[index])
				}
			}
		})
	}
}

package csvfile

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

// readRows returns every two column row in the input and the first error.
func readRows(input string, maxRows int) ([]Row, error) {
	return readRowsWithFields(input, maxRows, 2)
}

// readRowsWithFields returns every row with fields fields and the first error.
func readRowsWithFields(input string, maxRows, fields int) ([]Row, error) {
	reader := NewReader(strings.NewReader(input), maxRows, fields)

	var rows []Row
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}

		if err != nil {
			return rows, err
		}

		rows = append(rows, row)
	}
}

func TestReader_Read_ReturnsTwoColumnRows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			input   string
			maxRows int
		}
		name string
		want struct {
			err  error
			rows []Row
			row  int
		}
	}{
		{
			name: "Reads two rows with row numbers.",
			args: struct {
				input   string
				maxRows int
			}{input: "1111234522226789,5000.00\n1111234522221234,10000.00\n", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{rows: []Row{
				{Fields: []string{"1111234522226789", "5000.00"}, Number: 1, Raw: "1111234522226789,5000.00"},
				{Fields: []string{"1111234522221234", "10000.00"}, Number: 2, Raw: "1111234522221234,10000.00"},
			}},
		},
		{
			name: "Accepts a final row without a line ending.",
			args: struct {
				input   string
				maxRows int
			}{input: "1111234522226789,5000.00", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{rows: []Row{
				{Fields: []string{"1111234522226789", "5000.00"}, Number: 1, Raw: "1111234522226789,5000.00"},
			}},
		},
		{
			name: "Accepts CRLF line endings.",
			args: struct {
				input   string
				maxRows int
			}{input: "1111234522226789,5000.00\r\n", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{rows: []Row{
				{Fields: []string{"1111234522226789", "5000.00"}, Number: 1, Raw: "1111234522226789,5000.00"},
			}},
		},
		{
			name: "Rejects an empty file.",
			args: struct {
				input   string
				maxRows int
			}{input: "", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{err: ErrEmptyFile},
		},
		{
			name: "Rejects a blank row.",
			args: struct {
				input   string
				maxRows int
			}{input: "1111234522226789,5000.00\n\n1111234522221234,10000.00\n", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{err: ErrBlankRow, rows: []Row{
				{Fields: []string{"1111234522226789", "5000.00"}, Number: 1, Raw: "1111234522226789,5000.00"},
			}, row: 2},
		},
		{
			name: "Rejects a row with one field.",
			args: struct {
				input   string
				maxRows int
			}{input: "1111234522226789\n", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{err: ErrWrongFieldCount, row: 1},
		},
		{
			name: "Rejects a row with three fields.",
			args: struct {
				input   string
				maxRows int
			}{input: "1111234522226789,5000.00,extra\n", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{err: ErrWrongFieldCount, row: 1},
		},
		{
			name: "Rejects content that is not UTF-8.",
			args: struct {
				input   string
				maxRows int
			}{input: "\xff,5000.00\n", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{err: ErrInvalidEncoding, row: 1},
		},
		{
			name: "Rejects malformed CSV.",
			args: struct {
				input   string
				maxRows int
			}{input: "\"1111234522226789,5000.00\n", maxRows: 10},
			want: struct {
				err  error
				rows []Row
				row  int
			}{err: ErrMalformedRow, row: 1},
		},
		{
			name: "Rejects a file above the row limit.",
			args: struct {
				input   string
				maxRows int
			}{input: "1111234522226789,5000.00\n1111234522221234,10000.00\n", maxRows: 1},
			want: struct {
				err  error
				rows []Row
				row  int
			}{err: ErrTooManyRows, rows: []Row{
				{Fields: []string{"1111234522226789", "5000.00"}, Number: 1, Raw: "1111234522226789,5000.00"},
			}, row: 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := readRows(tt.args.input, tt.args.maxRows)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("readRows() error = %v, want %v", err, tt.want.err)
			}

			if !reflect.DeepEqual(res, tt.want.rows) {
				t.Errorf("readRows() = %v, want %v", res, tt.want.rows)
			}

			var fileErr *Error
			if errors.As(err, &fileErr) && fileErr.Row != tt.want.row {
				t.Errorf("readRows() row = %d, want %d", fileErr.Row, tt.want.row)
			}
		})
	}
}

func TestError_Error_IncludesRowNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args *Error
		name string
		want string
	}{
		{
			name: "Reports a file error without a row.",
			args: &Error{Err: ErrEmptyFile},
			want: "file is empty",
		},
		{
			name: "Reports the row number.",
			args: &Error{Err: ErrBlankRow, Row: 2},
			want: "row 2: row is blank",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := tt.args.Error(); res != tt.want {
				t.Errorf("Error() = %q, want %q", res, tt.want)
			}
		})
	}
}

func TestReader_Read_UsesConfiguredFieldCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			fields int
			input  string
		}
		name string
		want struct {
			err  error
			rows []Row
		}
	}{
		{
			name: "Reads a three column transfer row.",
			args: struct {
				fields int
				input  string
			}{fields: 3, input: "1111234522226789,1212343433335665,500.00\n"},
			want: struct {
				err  error
				rows []Row
			}{rows: []Row{
				{Fields: []string{"1111234522226789", "1212343433335665", "500.00"}, Number: 1, Raw: "1111234522226789,1212343433335665,500.00"},
			}},
		},
		{
			name: "Rejects a two column row when three are expected.",
			args: struct {
				fields int
				input  string
			}{fields: 3, input: "1111234522226789,500.00\n"},
			want: struct {
				err  error
				rows []Row
			}{err: ErrWrongFieldCount},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := readRowsWithFields(tt.args.input, 10, tt.args.fields)
			if !errors.Is(err, tt.want.err) {
				t.Fatalf("readRowsWithFields() error = %v, want %v", err, tt.want.err)
			}

			if !reflect.DeepEqual(res, tt.want.rows) {
				t.Errorf("readRowsWithFields() = %v, want %v", res, tt.want.rows)
			}
		})
	}
}

// errReader returns a fixed error on every read.
type errReader struct {
	err error
}

func (r errReader) Read([]byte) (int, error) {
	return 0, r.err
}

func TestReader_Read_ReturnsReadError(t *testing.T) {
	t.Parallel()

	boom := errors.New("disk is on fire")
	tests := []struct {
		args struct {
			err   error
			input string
		}
		name string
		want error
	}{
		{
			name: "Wraps the reader error without a row number.",
			args: struct {
				err   error
				input string
			}{err: boom, input: "1111234522226789,5000.00\n"},
			want: boom,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := NewReader(io.MultiReader(strings.NewReader(tt.args.input), errReader{err: tt.args.err}), 10, 2)

			var err error
			for err == nil {
				_, err = reader.Read()
			}

			if !errors.Is(err, tt.want) {
				t.Fatalf("Read() error = %v, want %v", err, tt.want)
			}

			var fileErr *Error
			if !errors.As(err, &fileErr) {
				t.Fatalf("Read() error = %v, want a csvfile.Error", err)
			}
			if fileErr.Row != 0 {
				t.Errorf("Read() row = %d, want 0", fileErr.Row)
			}
		})
	}
}

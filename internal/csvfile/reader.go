// Package csvfile streams the rows of a CSV file.
package csvfile

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

const (
	// initialBufferSize is the first buffer size of the line scanner.
	initialBufferSize = 64 * 1024
	// maxRowBytes is the largest row that the line scanner accepts.
	maxRowBytes = 1 << 20
)

var (
	// ErrBlankRow reports a row with no content.
	ErrBlankRow = errors.New("row is blank")
	// ErrEmptyFile reports a file with no rows.
	ErrEmptyFile = errors.New("file is empty")
	// ErrInvalidEncoding reports content that is not UTF-8 text.
	ErrInvalidEncoding = errors.New("content is not decodable text")
	// ErrMalformedRow reports a row that is not valid CSV.
	ErrMalformedRow = errors.New("row is not valid CSV")
	// ErrTooManyRows reports a file above the configured row limit.
	ErrTooManyRows = errors.New("file has too many rows")
	// ErrWrongFieldCount reports a row that does not have the expected number of fields.
	ErrWrongFieldCount = errors.New("row has the wrong number of fields")
)

// Error is a file-level rejection with the row number when one row caused it.
type Error struct {
	Err error
	Row int
}

// Error returns the error text with the row number.
func (e *Error) Error() string {
	if e.Row == 0 {
		return e.Err.Error()
	}

	return fmt.Sprintf("row %d: %s", e.Row, e.Err)
}

// Unwrap returns the underlying error.
func (e *Error) Unwrap() error {
	return e.Err
}

// Row is one row of a CSV file.
type Row struct {
	Fields []string
	Number int
	Raw    string
}

// Reader streams the rows of a CSV file.
// The file type sets the number of fields in each row: two for opening balances
// (account number and balance) and three for transfer files (from, to and amount).
type Reader struct {
	fields  int
	maxRows int
	read    int
	scanner *bufio.Scanner
}

// NewReader creates a Reader that accepts rows of fields fields and at most maxRows rows from r.
func NewReader(r io.Reader, maxRows, fields int) *Reader {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, initialBufferSize), maxRowBytes)

	return &Reader{fields: fields, maxRows: maxRows, scanner: scanner}
}

// Read returns the next row.
// It returns io.EOF after the last row.
func (r *Reader) Read() (Row, error) {
	if !r.scanner.Scan() {
		return Row{}, r.end()
	}

	line := r.scanner.Bytes()
	number := r.read + 1
	if r.read >= r.maxRows {
		return Row{}, &Error{Err: ErrTooManyRows, Row: number}
	}

	fields, err := parseLine(line, r.fields)
	if err != nil {
		return Row{}, &Error{Err: err, Row: number}
	}

	r.read++

	return Row{Fields: fields, Number: number, Raw: string(line)}, nil
}

// end returns the error at the end of the file.
func (r *Reader) end() error {
	if err := r.scanner.Err(); err != nil {
		return &Error{Err: fmt.Errorf("read file: %w", err)}
	}

	if r.read == 0 {
		return &Error{Err: ErrEmptyFile}
	}

	return io.EOF
}

// parseLine returns the fields of one line.
// It rejects a blank line, invalid text, malformed CSV and a wrong field count.
func parseLine(line []byte, fields int) ([]string, error) {
	if !utf8.Valid(line) {
		return nil, ErrInvalidEncoding
	}

	if len(bytes.TrimSpace(line)) == 0 {
		return nil, ErrBlankRow
	}

	reader := csv.NewReader(bytes.NewReader(line))
	reader.FieldsPerRecord = -1

	record, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMalformedRow, err)
	}

	if len(record) != fields {
		return nil, fmt.Errorf("%w: got %d, want %d", ErrWrongFieldCount, len(record), fields)
	}

	return record, nil
}

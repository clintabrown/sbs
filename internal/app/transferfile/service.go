// Package transferfile stages Transfer files for the worker.
package transferfile

import (
	"context"
	"crypto/sha256"
	"errors"
	"hash"
	"io"
	"time"

	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
)

const (
	// fieldCount is the number of fields in a Transfer file row: from, to and amount.
	fieldCount = 3
	// StatusAccepted is the HTTP status of a staged Transfer file.
	StatusAccepted = 202
)

var (
	// ErrIdempotencyConflict reports a key used with different request content.
	ErrIdempotencyConflict = errors.New("idempotency key was used with a different request")
	// ErrIdempotencyInProgress reports a key whose first request did not finish.
	ErrIdempotencyInProgress = errors.New("request with this idempotency key is in progress")
)

// Request is one upload request.
type Request struct {
	IdempotencyKey string
	ValueDate      time.Time
}

// Result is the stored outcome of an upload.
type Result struct {
	Body           []byte
	Replayed       bool
	Status         int
	TransferFileID string
}

// RowWriter receives the rows of a Transfer file.
type RowWriter interface {
	WriteRow(ctx context.Context, rowNumber int, rawRow string) error
}

// Store stages one Transfer file in one transaction.
// read parses the file, writes its rows to the writer and returns the request hash.
// The Store calls read with a discarding writer when the request is a replay.
type Store interface {
	Upload(ctx context.Context, companyID domain.CompanyID, request Request, read func(RowWriter) ([]byte, error)) (Result, error)
}

// Service stages Transfer files.
type Service struct {
	maxRows int
	store   Store
}

// NewService creates a Transfer file service.
func NewService(store Store, maxRows int) Service {
	return Service{maxRows: maxRows, store: store}
}

// Upload stages the Transfer file for the Company.
// It returns a csvfile.Error with the row number when a row is malformed.
func (s Service) Upload(ctx context.Context, companyID domain.CompanyID, request Request, file io.Reader) (Result, error) {
	return s.store.Upload(ctx, companyID, request, func(w RowWriter) ([]byte, error) {
		return s.read(ctx, file, w, request.ValueDate)
	})
}

// read parses the file and writes each row to the writer.
// It returns the hash of the Value date and the raw file content.
func (s Service) read(ctx context.Context, file io.Reader, w RowWriter, valueDate time.Time) ([]byte, error) {
	digest := sha256.New()
	writeValueDate(digest, valueDate)
	source := io.TeeReader(file, digest)

	rows := csvfile.NewReader(source, s.maxRows, fieldCount)
	for {
		row, err := rows.Read()
		if errors.Is(err, io.EOF) {
			return digest.Sum(nil), nil
		}

		if err != nil {
			// Hash the rest of the file, so a replay of a malformed file is a conflict.
			_, _ = io.Copy(io.Discard, source)
			return digest.Sum(nil), err
		}

		if err := w.WriteRow(ctx, row.Number, row.Raw); err != nil {
			return nil, err
		}
	}
}

// writeValueDate adds the Value date to the request hash.
func writeValueDate(digest hash.Hash, valueDate time.Time) {
	_, _ = digest.Write([]byte(valueDate.UTC().Format(time.DateOnly)))
	_, _ = digest.Write([]byte{'\n'})
}

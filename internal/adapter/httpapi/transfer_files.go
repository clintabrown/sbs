package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/clintabrown/sbs/internal/app/transferfile"
	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
)

// idempotencyKeyHeader names the mandatory upload request key.
const idempotencyKeyHeader = "Idempotency-Key"

// TransferFiles stages Transfer files for a Company.
type TransferFiles interface {
	Upload(ctx context.Context, companyID domain.CompanyID, request transferfile.Request, file io.Reader) (transferfile.Result, error)
}

// handleTransferFiles stages a Transfer file from a CSV request body.
func handleTransferFiles(uploader TransferFiles, maxUploadBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isCSV(r) {
			writeProblem(w, problem{
				Detail: "the request body must be text/csv",
				Status: http.StatusUnsupportedMediaType,
				Title:  "Unsupported media type",
			})
			return
		}

		request, ok := transferFileRequest(w, r)
		if !ok {
			return
		}

		body := http.MaxBytesReader(w, r.Body, maxUploadBytes)
		defer func() { _ = body.Close() }()

		result, err := uploader.Upload(r.Context(), companyIDFrom(r.Context()), request, body)
		if err != nil {
			writeTransferFileError(w, err)
			return
		}

		writeTransferFileResult(w, result)
	}
}

// transferFileRequest reads the request headers and the Value date.
func transferFileRequest(w http.ResponseWriter, r *http.Request) (transferfile.Request, bool) {
	key := strings.TrimSpace(r.Header.Get(idempotencyKeyHeader))
	if key == "" {
		writeProblem(w, problem{
			Detail: "the Idempotency-Key header is required",
			Status: http.StatusBadRequest,
			Title:  "Missing idempotency key",
		})
		return transferfile.Request{}, false
	}

	valueDate, err := time.Parse(time.DateOnly, r.URL.Query().Get("value_date"))
	if err != nil {
		writeProblem(w, problem{
			Detail: "value_date must be a date, for example 2026-12-11",
			Status: http.StatusBadRequest,
			Title:  "Invalid value date",
		})
		return transferfile.Request{}, false
	}

	return transferfile.Request{IdempotencyKey: key, ValueDate: valueDate}, true
}

// writeTransferFileResult writes an accepted upload or its replay.
func writeTransferFileResult(w http.ResponseWriter, result transferfile.Result) {
	w.Header().Set("Location", "/v0/transfer-files/"+result.TransferFileID)
	if result.Replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(result.Status)
	_, _ = w.Write(result.Body)
}

// writeTransferFileError writes the response for a failed upload.
func writeTransferFileError(w http.ResponseWriter, err error) {
	var maxBytesError *http.MaxBytesError

	if errors.As(err, &maxBytesError) {
		writeProblem(w, problem{
			Detail: "the file is above the maximum upload size",
			Status: http.StatusRequestEntityTooLarge,
			Title:  "File too large",
		})
		return
	}

	var fileError *csvfile.Error

	if errors.As(err, &fileError) {
		writeProblem(w, problem{
			Detail: fileError.Err.Error(),
			Row:    fileError.Row,
			Status: http.StatusUnprocessableEntity,
			Title:  "Invalid file",
		})
		return
	}

	if errors.Is(err, transferfile.ErrIdempotencyConflict) {
		writeProblem(w, problem{
			Detail: "the Idempotency-Key was used with different request content",
			Status: http.StatusConflict,
			Title:  "Idempotency key conflict",
		})
		return
	}

	if errors.Is(err, transferfile.ErrIdempotencyInProgress) {
		writeProblem(w, problem{
			Detail: "a request with this Idempotency-Key is in progress",
			Status: http.StatusConflict,
			Title:  "Idempotency key in progress",
		})
		return
	}

	writeProblem(w, problem{
		Status: http.StatusInternalServerError,
		Title:  "Internal error",
	})
}

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/clintabrown/sbs/internal/app/transferread"
	"github.com/clintabrown/sbs/internal/domain"
)

const (
	// retryAfterSeconds is the poll delay for a pending Transfer file.
	retryAfterSeconds = "5"
	// transferFileNotFound is the detail of a missing Transfer file.
	transferFileNotFound = "the transfer file does not exist"
	// uuidLength is the number of characters in a canonical UUID.
	uuidLength = 36
)

// TransferFileReader reads Transfer files and their results.
type TransferFileReader interface {
	File(ctx context.Context, companyID domain.CompanyID, id string) (transferread.File, error)
	Results(ctx context.Context, companyID domain.CompanyID, id string, limit, afterRow int) (transferread.ResultsPage, error)
}

// transferFileResponse is the status and summary of a Transfer file.
type transferFileResponse struct {
	AcceptedCount int        `json:"accepted_count"`
	CreatedAt     time.Time  `json:"created_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	ID            string     `json:"id"`
	RejectedCount int        `json:"rejected_count"`
	RowCount      int        `json:"row_count"`
	State         string     `json:"state"`
	ValueDate     string     `json:"value_date"`
}

// transferResultResponse is one row result of a Transfer file.
type transferResultResponse struct {
	BookTransferID *string `json:"book_transfer_id"`
	RawRow         string  `json:"raw_row"`
	ReasonCode     *string `json:"reason_code"`
	RowNumber      int     `json:"row_number"`
	Status         string  `json:"status"`
}

// transferResultsResponse is one page of row results.
type transferResultsResponse struct {
	Items      []transferResultResponse `json:"items"`
	NextCursor *string                  `json:"next_cursor"`
}

// handleTransferFile returns the status and summary of a Transfer file.
func handleTransferFile(reader TransferFileReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !isUUID(id) {
			writeNotFound(w, transferFileNotFound)
			return
		}

		file, err := reader.File(r.Context(), companyIDFrom(r.Context()), id)
		if err != nil {
			writeTransferReadError(w, err)
			return
		}

		if file.State == transferread.StateQueued || file.State == transferread.StateProcessing {
			w.Header().Set("Retry-After", retryAfterSeconds)
		}

		writeJSON(w, http.StatusOK, newTransferFileResponse(file))
	}
}

// handleTransferResults returns one page of row results of a Transfer file.
func handleTransferResults(reader TransferFileReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !isUUID(id) {
			writeNotFound(w, transferFileNotFound)
			return
		}

		limit, ok := pageLimit(w, r)
		if !ok {
			return
		}

		afterRow, ok := rowCursor(w, r)
		if !ok {
			return
		}

		page, err := reader.Results(r.Context(), companyIDFrom(r.Context()), id, limit, afterRow)
		if err != nil {
			writeTransferReadError(w, err)
			return
		}

		writeJSON(w, http.StatusOK, newTransferResultsResponse(page))
	}
}

// newTransferFileResponse returns the API form of a Transfer file.
func newTransferFileResponse(file transferread.File) transferFileResponse {
	return transferFileResponse{
		AcceptedCount: file.AcceptedCount,
		CreatedAt:     file.CreatedAt,
		FinishedAt:    file.FinishedAt,
		ID:            file.ID,
		RejectedCount: file.RejectedCount,
		RowCount:      file.RowCount,
		State:         string(file.State),
		ValueDate:     file.ValueDate.Format(time.DateOnly),
	}
}

// newTransferResultsResponse returns the API form of one page of row results.
func newTransferResultsResponse(page transferread.ResultsPage) transferResultsResponse {
	items := make([]transferResultResponse, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, newTransferResultResponse(item))
	}

	res := transferResultsResponse{Items: items}
	if page.HasMore && len(items) > 0 {
		res.NextCursor = cursorFor(strconv.Itoa(items[len(items)-1].RowNumber))
	}

	return res
}

// newTransferResultResponse returns the API form of one row result.
func newTransferResultResponse(item transferread.Item) transferResultResponse {
	res := transferResultResponse{
		RawRow:    item.RawRow,
		RowNumber: item.RowNumber,
		Status:    string(item.Status),
	}

	if item.BookTransferID != nil {
		id := item.BookTransferID.String()
		res.BookTransferID = &id
	}

	if item.ReasonCode != nil {
		code := string(*item.ReasonCode)
		res.ReasonCode = &code
	}

	return res
}

// writeTransferReadError writes the response for a failed Transfer file read.
func writeTransferReadError(w http.ResponseWriter, err error) {
	if errors.Is(err, transferread.ErrNotFound) {
		writeNotFound(w, transferFileNotFound)
		return
	}

	writeInternalError(w)
}

// isUUID reports whether raw is a canonical UUID.
func isUUID(raw string) bool {
	if len(raw) != uuidLength {
		return false
	}

	for i, r := range raw {
		if isUUIDSeparator(i) {
			if r != '-' {
				return false
			}
			continue
		}

		if !isHexDigit(r) {
			return false
		}
	}

	return true
}

// isHexDigit reports whether r is an ASCII hexadecimal digit.
func isHexDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

// isUUIDSeparator reports whether i is the position of a hyphen in a canonical UUID.
func isUUIDSeparator(i int) bool {
	switch i {
	case 8, 13, 18, 23:
		return true
	default:
		return false
	}
}

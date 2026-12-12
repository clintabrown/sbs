package httpapi

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/clintabrown/sbs/internal/app/openingbalance"
	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
)

const csvMediaType = "text/csv"

// OpeningBalanceLoader loads Opening balances for a Company.
type OpeningBalanceLoader interface {
	Load(ctx context.Context, companyID domain.CompanyID, file io.Reader) (openingbalance.Result, error)
}

// openingBalancesResponse is the body of a successful Opening balance load.
type openingBalancesResponse struct {
	Loaded int `json:"loaded"`
}

// handleOpeningBalances loads Opening balances from a CSV request body.
func handleOpeningBalances(loader OpeningBalanceLoader, maxUploadBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isCSV(r) {
			writeProblem(w, problem{
				Detail: "the request body must be text/csv",
				Status: http.StatusUnsupportedMediaType,
				Title:  "Unsupported media type",
			})
			return
		}

		body := http.MaxBytesReader(w, r.Body, maxUploadBytes)
		defer func() { _ = body.Close() }()

		result, err := loader.Load(r.Context(), companyIDFrom(r.Context()), body)
		if err != nil {
			writeOpeningBalanceError(w, err)
			return
		}

		writeJSON(w, http.StatusOK, openingBalancesResponse{Loaded: result.Loaded})
	}
}

// isCSV reports whether the request declares the CSV media type.
func isCSV(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == csvMediaType
}

// writeOpeningBalanceError writes the response for a failed Opening balance load.
func writeOpeningBalanceError(w http.ResponseWriter, err error) {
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

	if errors.Is(err, domain.ErrAccountExists) {
		writeProblem(w, problem{
			Detail: "an account in the file is already loaded",
			Status: http.StatusConflict,
			Title:  "Account already exists",
		})
		return
	}

	writeProblem(w, problem{
		Status: http.StatusInternalServerError,
		Title:  "Internal error",
	})
}

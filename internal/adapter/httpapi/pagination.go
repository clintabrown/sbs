package httpapi

import (
	"encoding/base64"
	"net/http"
	"strconv"

	"github.com/clintabrown/sbs/internal/domain"
)

const (
	// defaultPageLimit is the page size when the request has no limit.
	defaultPageLimit = 100
	// maxPageLimit is the largest page size that the API accepts.
	maxPageLimit = 1000
)

// pageLimit returns the limit of a page request.
// It writes a Problem Details response and reports false when the limit is invalid.
func pageLimit(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return defaultPageLimit, true
	}

	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 || limit > maxPageLimit {
		writeProblem(w, problem{
			Detail: "limit must be an integer from 1 to 1000",
			Status: http.StatusBadRequest,
			Title:  "Invalid limit",
		})
		return 0, false
	}

	return limit, true
}

// cursorFor returns the opaque cursor for a position.
func cursorFor(position string) *string {
	value := base64.RawURLEncoding.EncodeToString([]byte(position))
	return &value
}

// decodeCursor returns the position of an opaque cursor.
// It writes a Problem Details response and reports false when the cursor is invalid.
func decodeCursor(w http.ResponseWriter, raw string) (string, bool) {
	position, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(position) == 0 {
		writeProblem(w, problem{
			Detail: "cursor is not valid",
			Status: http.StatusBadRequest,
			Title:  "Invalid cursor",
		})
		return "", false
	}

	return string(position), true
}

// rowCursor returns the row number after which a results page starts.
// It writes a Problem Details response and reports false when the cursor is invalid.
func rowCursor(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("cursor")
	if raw == "" {
		return 0, true
	}

	position, ok := decodeCursor(w, raw)
	if !ok {
		return 0, false
	}

	row, err := strconv.Atoi(position)
	if err != nil || row < 0 {
		writeProblem(w, problem{
			Detail: "cursor is not valid",
			Status: http.StatusBadRequest,
			Title:  "Invalid cursor",
		})
		return 0, false
	}

	return row, true
}

// accountCursor returns the account number after which an accounts page starts.
// It writes a Problem Details response and reports false when the cursor is invalid.
func accountCursor(w http.ResponseWriter, r *http.Request) (domain.AccountNumber, bool) {
	raw := r.URL.Query().Get("cursor")
	if raw == "" {
		return "", true
	}

	position, ok := decodeCursor(w, raw)
	if !ok {
		return "", false
	}

	number, err := domain.ParseAccountNumber(position)
	if err != nil {
		writeProblem(w, problem{
			Detail: "cursor is not valid",
			Status: http.StatusBadRequest,
			Title:  "Invalid cursor",
		})
		return "", false
	}

	return number, true
}

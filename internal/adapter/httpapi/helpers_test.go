package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/clintabrown/sbs/internal/domain"
)

const (
	testCompanyID  = domain.CompanyID("11111111-1111-4111-8111-111111111111")
	testUploadSize = 1 << 20
)

// encodeTestCursor returns the opaque cursor for a position.
func encodeTestCursor(position string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(position))
}

// assertProblemTitle checks a Problem Details response title.
func assertProblemTitle(t *testing.T, resp *http.Response, title string) {
	t.Helper()

	var body problem
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode problem: %v", err)
	}

	if body.Title != title {
		t.Errorf("title = %q, want %q", body.Title, title)
	}
}

// assertJSONContentType checks the JSON content type of a response.
func assertJSONContentType(t *testing.T, resp *http.Response) {
	t.Helper()

	if res := resp.Header.Get("Content-Type"); res != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", res)
	}
}

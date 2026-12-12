package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/app/transferread"
	"github.com/clintabrown/sbs/internal/domain"
)

// testTransferFileID is a Transfer file identifier for the tests.
const testTransferFileID = "11111111-1111-4111-8111-111111111111"

// transferReadsArgs is the request of one test case.
type transferReadsArgs struct {
	path string
}

// transferReadsCase is one case of a Transfer file read test.
type transferReadsCase struct {
	args   transferReadsArgs
	fields transferReadsFields
	name   string
	want   transferReadsWant
}

// transferReadsFields is the reader state of one test case.
type transferReadsFields struct {
	file    transferread.File
	fileErr error
	page    transferread.ResultsPage
	pageErr error
}

// transferReadsWant is the expected response of one test case.
type transferReadsWant struct {
	accepted   int
	afterRow   int
	fileState  string
	items      []transferResultResponse
	limit      int
	nextCursor *string
	retryAfter string
	status     int
	title      string
}

// fakeTransferReads records the calls of the handlers.
type fakeTransferReads struct {
	afterRow     int
	file         transferread.File
	fileCalls    int
	fileErr      error
	fileID       string
	limit        int
	page         transferread.ResultsPage
	pageErr      error
	resultsCalls int
}

func (f *fakeTransferReads) File(_ context.Context, _ domain.CompanyID, id string) (transferread.File, error) {
	f.fileCalls++
	f.fileID = id

	return f.file, f.fileErr
}

func (f *fakeTransferReads) Results(_ context.Context, _ domain.CompanyID, id string, limit, afterRow int) (transferread.ResultsPage, error) {
	f.resultsCalls++
	f.fileID = id
	f.afterRow = afterRow
	f.limit = limit

	return f.page, f.pageErr
}

// newTransferReadsServer creates a test server for the Transfer file read endpoints.
func newTransferReadsServer(t *testing.T, reader TransferFileReader) *httptest.Server {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(Options{
		Addr:          ":0",
		Authenticator: fakeAuthenticator{companyID: testCompanyID},
		Logger:        logger,
		Readiness:     fakeReadiness{},
		TransferReads: reader,
	})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	return ts
}

// fakeTransferReadsFrom returns a fake reader with the state of a case.
func fakeTransferReadsFrom(fields transferReadsFields) *fakeTransferReads {
	return &fakeTransferReads{
		file:    fields.file,
		fileErr: fields.fileErr,
		page:    fields.page,
		pageErr: fields.pageErr,
	}
}

// doTransferReadsRequest sends a GET request to the Transfer file read endpoints.
func doTransferReadsRequest(t *testing.T, reader TransferFileReader, path string) *http.Response {
	t.Helper()

	ts := newTransferReadsServer(t, reader)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+path, nil) //nolint:gosec // test server URL
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer test")

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	return resp
}

// testTransferFile returns a queued Transfer file for the tests.
func testTransferFile() transferread.File {
	return transferread.File{
		AcceptedCount: 1,
		CreatedAt:     time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC),
		ID:            testTransferFileID,
		RejectedCount: 1,
		RowCount:      2,
		State:         transferread.StateQueued,
		ValueDate:     time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
	}
}

// testResultItems returns the domain and API forms of two row results.
func testResultItems() ([]transferread.Item, []transferResultResponse) {
	acceptedID := "22222222-2222-4222-8222-222222222222"
	acceptedTransfer := domain.BookTransferID(acceptedID)
	rejectedReason := domain.ReasonInsufficientFunds
	rejectedCode := string(rejectedReason)

	items := []transferread.Item{
		{
			BookTransferID: &acceptedTransfer,
			RawRow:         "1111234522226789,1212343433335665,1.00",
			RowNumber:      1,
			Status:         transferread.StatusAccepted,
		},
		{
			RawRow:     "1111234522226789,1212343433335665,2.00",
			ReasonCode: &rejectedReason,
			RowNumber:  2,
			Status:     transferread.StatusRejected,
		},
	}

	responses := []transferResultResponse{
		{
			BookTransferID: &acceptedID,
			RawRow:         "1111234522226789,1212343433335665,1.00",
			RowNumber:      1,
			Status:         "accepted",
		},
		{
			RawRow:     "1111234522226789,1212343433335665,2.00",
			ReasonCode: &rejectedCode,
			RowNumber:  2,
			Status:     "rejected",
		},
	}

	return items, responses
}

func TestHandleTransferFile_ReturnsFile(t *testing.T) {
	t.Parallel()

	finished := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	completed := testTransferFile()
	completed.State = transferread.StateCompleted
	completed.FinishedAt = &finished

	tests := []transferReadsCase{
		{
			name:   "Returns a queued file with a poll delay.",
			args:   transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID},
			fields: transferReadsFields{file: testTransferFile()},
			want: transferReadsWant{
				accepted:   1,
				fileState:  "queued",
				retryAfter: "5",
				status:     http.StatusOK,
			},
		},
		{
			name:   "Returns a completed file without a poll delay.",
			args:   transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID},
			fields: transferReadsFields{file: completed},
			want: transferReadsWant{
				accepted:  1,
				fileState: "completed",
				status:    http.StatusOK,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferFileResponse(t, resp, tt.want)

			if reader.fileCalls != 1 {
				t.Errorf("File() calls = %d, want 1", reader.fileCalls)
			}
			if reader.fileID != testTransferFileID {
				t.Errorf("File() id = %q, want %q", reader.fileID, testTransferFileID)
			}
		})
	}
}

func TestHandleTransferFile_WritesNotFound(t *testing.T) {
	t.Parallel()

	tests := []transferReadsCase{
		{
			name:   "Writes a not found problem.",
			args:   transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID},
			fields: transferReadsFields{fileErr: transferread.ErrNotFound},
			want: transferReadsWant{
				status: http.StatusNotFound,
				title:  "Not found",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferFileResponse(t, resp, tt.want)

			if reader.fileCalls != 1 {
				t.Errorf("File() calls = %d, want 1", reader.fileCalls)
			}
		})
	}
}

func TestHandleTransferFile_RejectsMalformedID(t *testing.T) {
	t.Parallel()

	tests := []transferReadsCase{
		{
			name: "Writes a not found problem.",
			args: transferReadsArgs{path: "/v0/transfer-files/not-a-uuid"},
			want: transferReadsWant{
				status: http.StatusNotFound,
				title:  "Not found",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferFileResponse(t, resp, tt.want)

			if reader.fileCalls != 0 {
				t.Errorf("File() calls = %d, want 0", reader.fileCalls)
			}
		})
	}
}

func TestHandleTransferFile_WritesInternalError(t *testing.T) {
	t.Parallel()

	tests := []transferReadsCase{
		{
			name:   "Writes an internal error problem.",
			args:   transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID},
			fields: transferReadsFields{fileErr: errors.New("database is down")},
			want: transferReadsWant{
				status: http.StatusInternalServerError,
				title:  "Internal error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferFileResponse(t, resp, tt.want)

			if reader.fileCalls != 1 {
				t.Errorf("File() calls = %d, want 1", reader.fileCalls)
			}
		})
	}
}

func TestHandleTransferResults_ReturnsPage(t *testing.T) {
	t.Parallel()

	items, responses := testResultItems()

	tests := []transferReadsCase{
		{
			name: "Returns a page with a next cursor.",
			args: transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID + "/results?limit=2"},
			fields: transferReadsFields{
				page: transferread.ResultsPage{HasMore: true, Items: items},
			},
			want: transferReadsWant{
				items:      responses,
				limit:      2,
				nextCursor: cursorFor("2"),
				status:     http.StatusOK,
			},
		},
		{
			name: "Returns a page after a cursor.",
			args: transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID + "/results?limit=5&cursor=" + encodeTestCursor("2")},
			fields: transferReadsFields{
				page: transferread.ResultsPage{Items: items[1:]},
			},
			want: transferReadsWant{
				afterRow: 2,
				items:    responses[1:],
				limit:    5,
				status:   http.StatusOK,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferResultsResponse(t, resp, tt.want)

			if reader.resultsCalls != 1 {
				t.Errorf("Results() calls = %d, want 1", reader.resultsCalls)
			}
			if reader.limit != tt.want.limit {
				t.Errorf("Results() limit = %d, want %d", reader.limit, tt.want.limit)
			}
			if reader.afterRow != tt.want.afterRow {
				t.Errorf("Results() after row = %d, want %d", reader.afterRow, tt.want.afterRow)
			}
			if reader.fileID != testTransferFileID {
				t.Errorf("Results() id = %q, want %q", reader.fileID, testTransferFileID)
			}
		})
	}
}

func TestHandleTransferResults_RejectsInvalidQuery(t *testing.T) {
	t.Parallel()

	tests := []transferReadsCase{
		{
			name: "Rejects a limit that is not a number.",
			args: transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID + "/results?limit=many"},
			want: transferReadsWant{
				status: http.StatusBadRequest,
				title:  "Invalid limit",
			},
		},
		{
			name: "Rejects a cursor that is not base64.",
			args: transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID + "/results?cursor=***"},
			want: transferReadsWant{
				status: http.StatusBadRequest,
				title:  "Invalid cursor",
			},
		},
		{
			name: "Rejects a cursor that is not a row number.",
			args: transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID + "/results?cursor=" + encodeTestCursor("row")},
			want: transferReadsWant{
				status: http.StatusBadRequest,
				title:  "Invalid cursor",
			},
		},
		{
			name: "Rejects a negative row cursor.",
			args: transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID + "/results?cursor=" + encodeTestCursor("-1")},
			want: transferReadsWant{
				status: http.StatusBadRequest,
				title:  "Invalid cursor",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferResultsResponse(t, resp, tt.want)

			if reader.resultsCalls != 0 {
				t.Errorf("Results() calls = %d, want 0", reader.resultsCalls)
			}
		})
	}
}

func TestHandleTransferResults_RejectsMalformedID(t *testing.T) {
	t.Parallel()

	tests := []transferReadsCase{
		{
			name: "Writes a not found problem.",
			args: transferReadsArgs{path: "/v0/transfer-files/not-a-uuid/results"},
			want: transferReadsWant{
				status: http.StatusNotFound,
				title:  "Not found",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferResultsResponse(t, resp, tt.want)

			if reader.resultsCalls != 0 {
				t.Errorf("Results() calls = %d, want 0", reader.resultsCalls)
			}
		})
	}
}

func TestHandleTransferResults_WritesNotFound(t *testing.T) {
	t.Parallel()

	tests := []transferReadsCase{
		{
			name: "Writes a not found problem.",
			args: transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID + "/results"},
			fields: transferReadsFields{
				pageErr: transferread.ErrNotFound,
			},
			want: transferReadsWant{
				status: http.StatusNotFound,
				title:  "Not found",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferResultsResponse(t, resp, tt.want)

			if reader.resultsCalls != 1 {
				t.Errorf("Results() calls = %d, want 1", reader.resultsCalls)
			}
		})
	}
}

func TestHandleTransferResults_WritesInternalError(t *testing.T) {
	t.Parallel()

	tests := []transferReadsCase{
		{
			name: "Writes an internal error problem.",
			args: transferReadsArgs{path: "/v0/transfer-files/" + testTransferFileID + "/results"},
			fields: transferReadsFields{
				pageErr: errors.New("database is down"),
			},
			want: transferReadsWant{
				status: http.StatusInternalServerError,
				title:  "Internal error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := fakeTransferReadsFrom(tt.fields)
			resp := doTransferReadsRequest(t, reader, tt.args.path)

			assertTransferResultsResponse(t, resp, tt.want)

			if reader.resultsCalls != 1 {
				t.Errorf("Results() calls = %d, want 1", reader.resultsCalls)
			}
		})
	}
}

// assertTransferFileResponse checks the status and the summary of a Transfer file response.
func assertTransferFileResponse(t *testing.T, resp *http.Response, want transferReadsWant) {
	t.Helper()

	if !assertTransferReadResponse(t, resp, want) {
		return
	}

	var body transferFileResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode file: %v", err)
	}

	if body.ID != testTransferFileID {
		t.Errorf("id = %q, want %q", body.ID, testTransferFileID)
	}

	if body.State != want.fileState {
		t.Errorf("state = %q, want %q", body.State, want.fileState)
	}

	if body.AcceptedCount != want.accepted {
		t.Errorf("accepted count = %d, want %d", body.AcceptedCount, want.accepted)
	}

	if body.ValueDate != "2026-12-11" {
		t.Errorf("value date = %q, want 2026-12-11", body.ValueDate)
	}
}

// assertTransferResultsResponse checks the status and the page of Transfer results.
func assertTransferResultsResponse(t *testing.T, resp *http.Response, want transferReadsWant) {
	t.Helper()

	if !assertTransferReadResponse(t, resp, want) {
		return
	}

	var body transferResultsResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode results: %v", err)
	}

	if !reflect.DeepEqual(body.Items, want.items) {
		t.Errorf("items = %v, want %v", body.Items, want.items)
	}

	if !reflect.DeepEqual(body.NextCursor, want.nextCursor) {
		t.Errorf("next cursor = %v, want %v", body.NextCursor, want.nextCursor)
	}
}

// assertTransferReadResponse checks the status, the poll delay and, for a problem, the title.
// It reports whether the response has a JSON body.
func assertTransferReadResponse(t *testing.T, resp *http.Response, want transferReadsWant) bool {
	t.Helper()

	if resp.StatusCode != want.status {
		t.Errorf("status = %d, want %d", resp.StatusCode, want.status)
	}

	if res := resp.Header.Get("Retry-After"); res != want.retryAfter {
		t.Errorf("Retry-After = %q, want %q", res, want.retryAfter)
	}

	if want.title != "" {
		assertProblemTitle(t, resp, want.title)
		return false
	}

	assertJSONContentType(t, resp)

	return true
}

func TestIsUUID_ReportsCanonicalUUID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args string
		name string
		want bool
	}{
		{
			name: "Accepts a canonical UUID.",
			args: "11111111-1111-4111-8111-111111111111",
			want: true,
		},
		{
			name: "Accepts uppercase hex digits.",
			args: "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA",
			want: true,
		},
		{
			name: "Rejects a short value.",
			args: "1234",
			want: false,
		},
		{
			name: "Rejects a wrong separator.",
			args: "11111111_1111-4111-8111-111111111111",
			want: false,
		},
		{
			name: "Rejects a non-hex character.",
			args: "11111111-1111-4111-8111-11111111111z",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if res := isUUID(tt.args); res != tt.want {
				t.Errorf("isUUID(%q) = %v, want %v", tt.args, res, tt.want)
			}
		})
	}
}

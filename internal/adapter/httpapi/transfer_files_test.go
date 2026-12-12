package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/app/transferfile"
	"github.com/clintabrown/sbs/internal/csvfile"
	"github.com/clintabrown/sbs/internal/domain"
)

// acceptedTransferFileBody is the API body of an accepted upload.
const acceptedTransferFileBody = `{"id":"file-1","row_count":2,"state":"queued","value_date":"2026-12-11"}`

// transferFilesArgs is the request of one test case.
type transferFilesArgs struct {
	body           string
	contentType    string
	idempotencyKey string
	path           string
	valueDate      string
}

// transferFilesCase is one case of a Transfer file upload test.
type transferFilesCase struct {
	args   transferFilesArgs
	fields transferFilesFields
	name   string
	want   transferFilesWant
}

// transferFilesFields is the uploader state of one test case.
type transferFilesFields struct {
	err    error
	result transferfile.Result
}

// transferFilesWant is the expected response of one test case.
type transferFilesWant struct {
	location string
	replayed bool
	row      int
	status   int
	title    string
}

// fakeTransferFiles records the upload and returns a fixed result.
type fakeTransferFiles struct {
	body      string
	called    bool
	companyID domain.CompanyID
	request   transferfile.Request
	result    transferfile.Result
	err       error
}

func (f *fakeTransferFiles) Upload(_ context.Context, companyID domain.CompanyID, request transferfile.Request, file io.Reader) (transferfile.Result, error) {
	f.called = true
	f.companyID = companyID
	f.request = request

	body, err := io.ReadAll(file)
	if err != nil {
		return transferfile.Result{}, err
	}
	f.body = string(body)

	return f.result, f.err
}

// newTransferFilesServer creates a test server for the Transfer file upload endpoint.
func newTransferFilesServer(t *testing.T, uploader TransferFiles) *httptest.Server {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(Options{
		Addr:           ":0",
		Authenticator:  fakeAuthenticator{companyID: testCompanyID},
		Logger:         logger,
		MaxUploadBytes: testUploadSize,
		Readiness:      fakeReadiness{},
		TransferFiles:  uploader,
	})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	return ts
}

// fakeTransferFilesFrom returns a fake uploader with the state of a case.
func fakeTransferFilesFrom(fields transferFilesFields) *fakeTransferFiles {
	return &fakeTransferFiles{err: fields.err, result: fields.result}
}

// doTransferFilesRequest sends one upload request and returns the response.
func doTransferFilesRequest(t *testing.T, uploader TransferFiles, args transferFilesArgs) *http.Response {
	t.Helper()

	ts := newTransferFilesServer(t, uploader)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, ts.URL+args.path, strings.NewReader(args.body)) //nolint:gosec // test server URL
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set("Content-Type", args.contentType)
	if args.idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", args.idempotencyKey)
	}

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", args.path, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	return resp
}

func TestHandleTransferFiles_StagesFile(t *testing.T) {
	t.Parallel()

	tests := []transferFilesCase{
		{
			name: "Stages a valid file.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=2026-12-11",
				valueDate:      "2026-12-11",
			},
			fields: transferFilesFields{result: transferfile.Result{
				Body:           []byte(acceptedTransferFileBody),
				Status:         http.StatusAccepted,
				TransferFileID: "file-1",
			}},
			want: transferFilesWant{
				location: "/v0/transfer-files/file-1",
				status:   http.StatusAccepted,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uploader := fakeTransferFilesFrom(tt.fields)
			resp := doTransferFilesRequest(t, uploader, tt.args)

			assertTransferFiles(t, resp, tt.want)
			assertUpload(t, uploader, tt.args)
		})
	}
}

func TestHandleTransferFiles_MarksReplay(t *testing.T) {
	t.Parallel()

	tests := []transferFilesCase{
		{
			name: "Marks a replayed upload.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=2026-12-11",
				valueDate:      "2026-12-11",
			},
			fields: transferFilesFields{result: transferfile.Result{
				Body:           []byte(acceptedTransferFileBody),
				Replayed:       true,
				Status:         http.StatusAccepted,
				TransferFileID: "file-1",
			}},
			want: transferFilesWant{
				location: "/v0/transfer-files/file-1",
				replayed: true,
				status:   http.StatusAccepted,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uploader := fakeTransferFilesFrom(tt.fields)
			resp := doTransferFilesRequest(t, uploader, tt.args)

			assertTransferFiles(t, resp, tt.want)
			assertUpload(t, uploader, tt.args)
		})
	}
}

func TestHandleTransferFiles_RejectsInvalidRequest(t *testing.T) {
	t.Parallel()

	tests := []transferFilesCase{
		{
			name: "Rejects a missing Idempotency-Key.",
			args: transferFilesArgs{
				body:        "1111234522226789,1212343433335665,500.00\n",
				contentType: "text/csv",
				path:        "/v0/transfer-files?value_date=2026-12-11",
			},
			want: transferFilesWant{
				status: http.StatusBadRequest,
				title:  "Missing idempotency key",
			},
		},
		{
			name: "Rejects a missing Value date.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files",
			},
			want: transferFilesWant{
				status: http.StatusBadRequest,
				title:  "Invalid value date",
			},
		},
		{
			name: "Rejects an invalid Value date.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=11-12-2026",
			},
			want: transferFilesWant{
				status: http.StatusBadRequest,
				title:  "Invalid value date",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uploader := fakeTransferFilesFrom(tt.fields)
			resp := doTransferFilesRequest(t, uploader, tt.args)

			assertTransferFiles(t, resp, tt.want)

			if uploader.called {
				t.Error("Upload() was called, want no call")
			}
		})
	}
}

func TestHandleTransferFiles_RejectsUnsupportedMediaType(t *testing.T) {
	t.Parallel()

	tests := []transferFilesCase{
		{
			name: "Rejects a JSON body.",
			args: transferFilesArgs{
				body:           "{}",
				contentType:    "application/json",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=2026-12-11",
			},
			want: transferFilesWant{
				status: http.StatusUnsupportedMediaType,
				title:  "Unsupported media type",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uploader := fakeTransferFilesFrom(tt.fields)
			resp := doTransferFilesRequest(t, uploader, tt.args)

			assertTransferFiles(t, resp, tt.want)

			if uploader.called {
				t.Error("Upload() was called, want no call")
			}
		})
	}
}

func TestHandleTransferFiles_RejectsOversizedFile(t *testing.T) {
	t.Parallel()

	tests := []transferFilesCase{
		{
			name: "Rejects a file above the upload limit.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=2026-12-11",
			},
			fields: transferFilesFields{err: &csvfile.Error{Err: &http.MaxBytesError{Limit: testUploadSize}}},
			want: transferFilesWant{
				status: http.StatusRequestEntityTooLarge,
				title:  "File too large",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uploader := fakeTransferFilesFrom(tt.fields)
			resp := doTransferFilesRequest(t, uploader, tt.args)

			assertTransferFiles(t, resp, tt.want)

			if !uploader.called {
				t.Error("Upload() was not called, want a call")
			}
		})
	}
}

func TestHandleTransferFiles_RejectsInvalidFile(t *testing.T) {
	t.Parallel()

	tests := []transferFilesCase{
		{
			name: "Returns the row number of an invalid row.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\nbad,row\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=2026-12-11",
			},
			fields: transferFilesFields{err: &csvfile.Error{Err: csvfile.ErrWrongFieldCount, Row: 2}},
			want: transferFilesWant{
				row:    2,
				status: http.StatusUnprocessableEntity,
				title:  "Invalid file",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uploader := fakeTransferFilesFrom(tt.fields)
			resp := doTransferFilesRequest(t, uploader, tt.args)

			assertTransferFiles(t, resp, tt.want)

			if !uploader.called {
				t.Error("Upload() was not called, want a call")
			}
		})
	}
}

func TestHandleTransferFiles_RejectsIdempotencyConflict(t *testing.T) {
	t.Parallel()

	tests := []transferFilesCase{
		{
			name: "Returns a conflict for a reused key.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=2026-12-11",
			},
			fields: transferFilesFields{err: transferfile.ErrIdempotencyConflict},
			want: transferFilesWant{
				status: http.StatusConflict,
				title:  "Idempotency key conflict",
			},
		},
		{
			name: "Returns a conflict for a key in progress.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=2026-12-11",
			},
			fields: transferFilesFields{err: transferfile.ErrIdempotencyInProgress},
			want: transferFilesWant{
				status: http.StatusConflict,
				title:  "Idempotency key in progress",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uploader := fakeTransferFilesFrom(tt.fields)
			resp := doTransferFilesRequest(t, uploader, tt.args)

			assertTransferFiles(t, resp, tt.want)

			if !uploader.called {
				t.Error("Upload() was not called, want a call")
			}
		})
	}
}

func TestHandleTransferFiles_WritesInternalError(t *testing.T) {
	t.Parallel()

	tests := []transferFilesCase{
		{
			name: "Returns an internal error for an unknown failure.",
			args: transferFilesArgs{
				body:           "1111234522226789,1212343433335665,500.00\n",
				contentType:    "text/csv",
				idempotencyKey: "key-1",
				path:           "/v0/transfer-files?value_date=2026-12-11",
			},
			fields: transferFilesFields{err: errors.New("database is down")},
			want: transferFilesWant{
				status: http.StatusInternalServerError,
				title:  "Internal error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uploader := fakeTransferFilesFrom(tt.fields)
			resp := doTransferFilesRequest(t, uploader, tt.args)

			assertTransferFiles(t, resp, tt.want)

			if !uploader.called {
				t.Error("Upload() was not called, want a call")
			}
		})
	}
}

// assertUpload checks the arguments of a successful Upload call.
func assertUpload(t *testing.T, uploader *fakeTransferFiles, args transferFilesArgs) {
	t.Helper()

	if !uploader.called {
		t.Fatal("Upload() was not called, want a call")
	}

	if uploader.companyID != testCompanyID {
		t.Errorf("Upload() company = %s, want %s", uploader.companyID, testCompanyID)
	}

	if uploader.request.IdempotencyKey != args.idempotencyKey {
		t.Errorf("Upload() idempotency key = %q, want %q", uploader.request.IdempotencyKey, args.idempotencyKey)
	}

	if uploader.body != args.body {
		t.Errorf("Upload() body = %q, want %q", uploader.body, args.body)
	}

	if args.valueDate != "" && uploader.request.ValueDate.Format(time.DateOnly) != args.valueDate {
		t.Errorf("Upload() value date = %s, want %s", uploader.request.ValueDate.Format(time.DateOnly), args.valueDate)
	}
}

// assertTransferFiles checks the response of a Transfer file upload.
func assertTransferFiles(t *testing.T, resp *http.Response, want transferFilesWant) {
	t.Helper()

	if resp.StatusCode != want.status {
		t.Errorf("status = %d, want %d", resp.StatusCode, want.status)
	}

	if res := resp.Header.Get("Location"); res != want.location {
		t.Errorf("Location = %q, want %q", res, want.location)
	}

	if res := resp.Header.Get("Idempotent-Replayed"); (res == "true") != want.replayed {
		t.Errorf("Idempotent-Replayed = %q, want replayed %v", res, want.replayed)
	}

	if want.status == http.StatusAccepted {
		if res := resp.Header.Get("Content-Type"); res != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", res)
		}
		return
	}

	var body problem
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode problem: %v", err)
	}

	if body.Row != want.row {
		t.Errorf("row = %d, want %d", body.Row, want.row)
	}
	if body.Title != want.title {
		t.Errorf("title = %q, want %q", body.Title, want.title)
	}
}

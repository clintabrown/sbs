package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// loggingArgs is the response of one logging test case.
type loggingArgs struct {
	body   string
	status int
}

// loggingFields is the logger state of one test case.
type loggingFields struct {
	noLogger bool
}

// loggingWant is the expected outcome of one test case.
type loggingWant struct {
	called  bool
	level   string
	records int
	status  int
}

func TestRequestLogger(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args   loggingArgs
		fields loggingFields
		name   string
		want   loggingWant
	}{
		{
			name: "Logs a written status.",
			args: loggingArgs{body: "ok", status: http.StatusCreated},
			want: loggingWant{called: true, level: "INFO", records: 1, status: http.StatusCreated},
		},
		{
			name: "Logs an implicit ok status.",
			args: loggingArgs{body: "ok"},
			want: loggingWant{called: true, level: "INFO", records: 1, status: http.StatusOK},
		},
		{
			name: "Logs a server error at the error level.",
			args: loggingArgs{status: http.StatusInternalServerError},
			want: loggingWant{called: true, level: "ERROR", records: 1, status: http.StatusInternalServerError},
		},
		{
			name:   "Serves the request without a logger.",
			args:   loggingArgs{status: http.StatusNoContent},
			fields: loggingFields{noLogger: true},
			want:   loggingWant{called: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer
			var called bool

			logger := testJSONLogger(&buffer, tt.fields)
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/v0/accounts", nil)
			rec := httptest.NewRecorder()

			requestLogger(logger, respond(tt.args, &called)).ServeHTTP(rec, req)

			if called != tt.want.called {
				t.Errorf("handler called = %t, want %t", called, tt.want.called)
			}

			checkRecords(t, tt.want, decodeRecords(t, buffer.Bytes()))
		})
	}
}

// testJSONLogger returns a JSON logger over buffer, or nil when the case has no logger.
func testJSONLogger(buffer *bytes.Buffer, fields loggingFields) *slog.Logger {
	if fields.noLogger {
		return nil
	}

	return slog.New(slog.NewJSONHandler(buffer, nil))
}

// respond returns a handler that writes the response of a test case.
func respond(args loggingArgs, called *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*called = true

		if args.status != 0 {
			w.WriteHeader(args.status)
		}

		if args.body != "" {
			_, _ = w.Write([]byte(args.body))
		}
	})
}

// checkRecords compares the decoded log records with the expectation.
func checkRecords(t *testing.T, want loggingWant, records []map[string]any) {
	t.Helper()

	if len(records) != want.records {
		t.Fatalf("records = %d, want %d", len(records), want.records)
	}

	if want.records == 0 {
		return
	}

	record := records[0]

	if record["level"] != want.level {
		t.Errorf("level = %v, want %s", record["level"], want.level)
	}

	if record["status"] != float64(want.status) {
		t.Errorf("status = %v, want %d", record["status"], want.status)
	}

	if record["method"] != http.MethodGet {
		t.Errorf("method = %v, want %s", record["method"], http.MethodGet)
	}

	if record["path"] != "/v0/accounts" {
		t.Errorf("path = %v, want %s", record["path"], "/v0/accounts")
	}
}

// decodeRecords decodes each JSON log record of a buffer.
func decodeRecords(t *testing.T, data []byte) []map[string]any {
	t.Helper()

	var records []map[string]any

	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		if len(line) == 0 {
			continue
		}

		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatalf("decode record %q: %v", line, err)
		}

		records = append(records, record)
	}

	return records
}

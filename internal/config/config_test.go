package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

const (
	testDSN     = "postgres://sbs:sbs@localhost:5432/sbs" //nolint:gosec // test credential
	overrideDSN = "postgres://user:pass@db:5432/sbs"      //nolint:gosec // test credential
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadFrom_valid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		env  map[string]string
		name string
		want Config
	}{
		{
			name: "defaults",
			env:  map[string]string{"DATABASE_URL": testDSN},
			want: Config{
				HTTPAddr:           DefaultHTTPAddr,
				DatabaseURL:        testDSN,
				LogLevel:           slog.LevelInfo,
				ShutdownTimeout:    DefaultShutdownTimeout,
				MaxUploadBytes:     DefaultMaxUploadBytes,
				MaxFileRows:        DefaultMaxFileRows,
				ChunkSize:          DefaultChunkSize,
				MinTransferCents:   DefaultMinTransferCents,
				MaxTransferCents:   DefaultMaxTransferCents,
				RateLimitPerMinute: DefaultRateLimitPerMinute,
				RateLimitBurst:     DefaultRateLimitBurst,
				UploadsPerMinute:   DefaultUploadsPerMinute,
			},
		},
		{
			name: "overrides",
			env: map[string]string{
				"DATABASE_URL":          overrideDSN,
				"HTTP_ADDR":             "127.0.0.1:9090",
				"LOG_LEVEL":             "debug",
				"SHUTDOWN_TIMEOUT":      "30s",
				"MAX_UPLOAD_BYTES":      "1024",
				"MAX_FILE_ROWS":         "500",
				"CHUNK_SIZE":            "100",
				"MIN_TRANSFER_CENTS":    "10",
				"MAX_TRANSFER_CENTS":    "1000",
				"RATE_LIMIT_PER_MINUTE": "10",
				"RATE_LIMIT_BURST":      "2",
				"UPLOADS_PER_MINUTE":    "1",
			},
			want: Config{
				HTTPAddr:           "127.0.0.1:9090",
				DatabaseURL:        overrideDSN,
				LogLevel:           slog.LevelDebug,
				ShutdownTimeout:    30 * time.Second,
				MaxUploadBytes:     1024,
				MaxFileRows:        500,
				ChunkSize:          100,
				MinTransferCents:   10,
				MaxTransferCents:   1000,
				RateLimitPerMinute: 10,
				RateLimitBurst:     2,
				UploadsPerMinute:   1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := LoadFrom(env(tt.env))
			if err != nil {
				t.Fatalf("LoadFrom() error = %v", err)
			}
			if res != tt.want {
				t.Errorf("LoadFrom() = %+v, want %+v", res, tt.want)
			}
		})
	}
}

func TestLoadFrom_invalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		env  map[string]string
		name string
		want string
	}{
		{
			name: "missing database url",
			env:  map[string]string{},
			want: "DATABASE_URL is required",
		},
		{
			name: "database url with wrong scheme",
			env:  map[string]string{"DATABASE_URL": "mysql://localhost/sbs"},
			want: "scheme must be postgres",
		},
		{
			name: "database url without host",
			env:  map[string]string{"DATABASE_URL": "postgres:///sbs"},
			want: "host is required",
		},
		{
			name: "http address without port",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "HTTP_ADDR": "8080"},
			want: "HTTP_ADDR",
		},
		{
			name: "log level unknown",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "LOG_LEVEL": "loud"},
			want: "unknown level",
		},
		{
			name: "integer invalid",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "MAX_FILE_ROWS": "many"},
			want: "MAX_FILE_ROWS",
		},
		{
			name: "duration invalid",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "SHUTDOWN_TIMEOUT": "soon"},
			want: "SHUTDOWN_TIMEOUT",
		},
		{
			name: "shutdown timeout not positive",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "SHUTDOWN_TIMEOUT": "-1s"},
			want: "SHUTDOWN_TIMEOUT must be positive",
		},
		{
			name: "chunk larger than file limit",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "MAX_FILE_ROWS": "10", "CHUNK_SIZE": "100"},
			want: "CHUNK_SIZE",
		},
		{
			name: "max below min transfer",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "MIN_TRANSFER_CENTS": "100", "MAX_TRANSFER_CENTS": "10"},
			want: "MAX_TRANSFER_CENTS",
		},
		{
			name: "min transfer zero",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "MIN_TRANSFER_CENTS": "0"},
			want: "MIN_TRANSFER_CENTS",
		},
		{
			name: "tls cert without key",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "TLS_CERT_FILE": "cert.pem"},
			want: "TLS_CERT_FILE and TLS_KEY_FILE",
		},
		{
			name: "tls key without cert",
			env:  map[string]string{"DATABASE_URL": "postgres://localhost/sbs", "TLS_KEY_FILE": "key.pem"},
			want: "TLS_CERT_FILE and TLS_KEY_FILE",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := LoadFrom(env(tt.env))
			if err == nil {
				t.Fatal("LoadFrom() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("LoadFrom() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestLoadFrom_LogLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args string
		name string
		want slog.Level
	}{
		{name: "Defaults to info.", args: "", want: slog.LevelInfo},
		{name: "Reads debug in any case.", args: "DEBUG", want: slog.LevelDebug},
		{name: "Reads info.", args: "info", want: slog.LevelInfo},
		{name: "Reads warn.", args: "warn", want: slog.LevelWarn},
		{name: "Reads error.", args: "error", want: slog.LevelError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := LoadFrom(env(map[string]string{"DATABASE_URL": testDSN, "LOG_LEVEL": tt.args}))
			if err != nil {
				t.Fatalf("LoadFrom() error = %v", err)
			}

			if res.LogLevel != tt.want {
				t.Errorf("LoadFrom() log level = %v, want %v", res.LogLevel, tt.want)
			}
		})
	}
}

func TestLoadFrom_RejectsInvalidLimits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		env  map[string]string
		name string
		want string
	}{
		{
			name: "Rejects a zero upload size.",
			env:  map[string]string{"MAX_UPLOAD_BYTES": "0"},
			want: "MAX_UPLOAD_BYTES must be positive",
		},
		{
			name: "Rejects a zero file row limit.",
			env:  map[string]string{"MAX_FILE_ROWS": "0"},
			want: "MAX_FILE_ROWS must be positive",
		},
		{
			name: "Rejects a zero rate limit.",
			env:  map[string]string{"RATE_LIMIT_PER_MINUTE": "0"},
			want: "RATE_LIMIT_PER_MINUTE must be positive",
		},
		{
			name: "Rejects a zero burst.",
			env:  map[string]string{"RATE_LIMIT_BURST": "0"},
			want: "RATE_LIMIT_BURST must be positive",
		},
		{
			name: "Rejects a zero upload rate.",
			env:  map[string]string{"UPLOADS_PER_MINUTE": "0"},
			want: "UPLOADS_PER_MINUTE must be positive",
		},
		{
			name: "Rejects an invalid amount.",
			env:  map[string]string{"MIN_TRANSFER_CENTS": "lots"},
			want: "MIN_TRANSFER_CENTS",
		},
		{
			name: "Rejects a database URL that does not parse.",
			env:  map[string]string{"DATABASE_URL": "postgres://[::1"},
			want: "DATABASE_URL",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			values := map[string]string{"DATABASE_URL": testDSN}
			for key, value := range tt.env {
				values[key] = value
			}

			_, err := LoadFrom(env(values))
			if err == nil {
				t.Fatal("LoadFrom() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("LoadFrom() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestLoadAdminFrom(t *testing.T) {
	t.Parallel()

	tests := []struct {
		env  map[string]string
		name string
		want struct {
			config AdminConfig
			err    string
		}
	}{
		{
			name: "Loads the admin database URL.",
			env:  map[string]string{"DATABASE_ADMIN_URL": testDSN},
			want: struct {
				config AdminConfig
				err    string
			}{config: AdminConfig{DatabaseURL: testDSN}},
		},
		{
			name: "Rejects a missing admin database URL.",
			env:  map[string]string{},
			want: struct {
				config AdminConfig
				err    string
			}{err: "DATABASE_ADMIN_URL is required"},
		},
		{
			name: "Rejects an admin URL with the wrong scheme.",
			env:  map[string]string{"DATABASE_ADMIN_URL": "mysql://localhost/sbs"},
			want: struct {
				config AdminConfig
				err    string
			}{err: "scheme must be postgres"},
		},
		{
			name: "Rejects an admin URL without a host.",
			env:  map[string]string{"DATABASE_ADMIN_URL": "postgres:///sbs"},
			want: struct {
				config AdminConfig
				err    string
			}{err: "host is required"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := LoadAdminFrom(env(tt.env))
			if tt.want.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.want.err) {
					t.Fatalf("LoadAdminFrom() error = %v, want it to contain %q", err, tt.want.err)
				}
				return
			}

			if err != nil {
				t.Fatalf("LoadAdminFrom() error = %v", err)
			}
			if res != tt.want.config {
				t.Errorf("LoadAdminFrom() = %+v, want %+v", res, tt.want.config)
			}
		})
	}
}

func TestLoad_ReadsTheEnvironment(t *testing.T) {
	t.Setenv("DATABASE_URL", testDSN)

	res, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if res.DatabaseURL != testDSN {
		t.Errorf("Load() database URL = %q, want %q", res.DatabaseURL, testDSN)
	}
}

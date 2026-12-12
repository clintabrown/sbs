// Package config loads and validates the service configuration.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Default values for the settings.
const (
	DefaultHTTPAddr           = ":8080"
	DefaultLogLevel           = "info"
	DefaultShutdownTimeout    = 10 * time.Second
	DefaultMaxUploadBytes     = 100 << 20 // 100 MiB
	DefaultMaxFileRows        = 1_000_000
	DefaultChunkSize          = 10_000
	DefaultMinTransferCents   = 1
	DefaultMaxTransferCents   = 10_000_000_000 // AUD 100,000,000.00
	DefaultRateLimitPerMinute = 60
	DefaultRateLimitBurst     = 20
	DefaultUploadsPerMinute   = 6
)

// Config holds the validated service settings.
type Config struct {
	ChunkSize          int
	DatabaseURL        string
	HTTPAddr           string
	LogLevel           slog.Level
	MaxFileRows        int
	MaxTransferCents   int64
	MaxUploadBytes     int64
	MinTransferCents   int64
	RateLimitBurst     int
	RateLimitPerMinute int
	ShutdownTimeout    time.Duration
	TLSCertFile        string
	TLSKeyFile         string
	UploadsPerMinute   int
}

// AdminConfig holds the configuration of the token command.
type AdminConfig struct {
	DatabaseURL string
}

// LoadAdmin reads the token command configuration from the environment.
func LoadAdmin() (AdminConfig, error) {
	return LoadAdminFrom(os.Getenv)
}

// LoadAdminFrom reads the token command configuration with getenv and validates it.
func LoadAdminFrom(getenv func(string) string) (AdminConfig, error) {
	raw := getenv("DATABASE_ADMIN_URL")

	if problems := validateDatabaseURL("DATABASE_ADMIN_URL", raw); len(problems) > 0 {
		return AdminConfig{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}

	return AdminConfig{DatabaseURL: raw}, nil
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads the configuration with getenv and validates it.
func LoadFrom(getenv func(string) string) (Config, error) {
	p := &parser{getenv: getenv}

	cfg := Config{
		HTTPAddr:           p.string("HTTP_ADDR", DefaultHTTPAddr),
		DatabaseURL:        p.string("DATABASE_URL", ""),
		LogLevel:           p.logLevel("LOG_LEVEL", slog.LevelInfo),
		ShutdownTimeout:    p.duration("SHUTDOWN_TIMEOUT", DefaultShutdownTimeout),
		MaxUploadBytes:     p.int64("MAX_UPLOAD_BYTES", DefaultMaxUploadBytes),
		MaxFileRows:        p.int("MAX_FILE_ROWS", DefaultMaxFileRows),
		ChunkSize:          p.int("CHUNK_SIZE", DefaultChunkSize),
		MinTransferCents:   p.int64("MIN_TRANSFER_CENTS", DefaultMinTransferCents),
		MaxTransferCents:   p.int64("MAX_TRANSFER_CENTS", DefaultMaxTransferCents),
		RateLimitPerMinute: p.int("RATE_LIMIT_PER_MINUTE", DefaultRateLimitPerMinute),
		RateLimitBurst:     p.int("RATE_LIMIT_BURST", DefaultRateLimitBurst),
		UploadsPerMinute:   p.int("UPLOADS_PER_MINUTE", DefaultUploadsPerMinute),
		TLSCertFile:        p.string("TLS_CERT_FILE", ""),
		TLSKeyFile:         p.string("TLS_KEY_FILE", ""),
	}

	p.problems = append(p.problems, cfg.validate()...)
	if len(p.problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(p.problems...))
	}
	return cfg, nil
}

func (c Config) validate() []error {
	problems := c.validateAddress()
	problems = append(problems, c.validateDatabaseURL()...)
	problems = append(problems, c.validateProcessing()...)
	problems = append(problems, c.validateMoney()...)
	problems = append(problems, c.validateRateLimits()...)
	problems = append(problems, c.validateTLS()...)
	return problems
}

func (c Config) validateAddress() []error {
	if _, _, err := net.SplitHostPort(c.HTTPAddr); err != nil {
		return []error{fmt.Errorf("HTTP_ADDR %q: %w", c.HTTPAddr, err)}
	}
	return nil
}

func (c Config) validateProcessing() []error {
	var problems []error
	if c.ShutdownTimeout <= 0 {
		problems = append(problems, errors.New("SHUTDOWN_TIMEOUT must be positive"))
	}
	if c.MaxUploadBytes <= 0 {
		problems = append(problems, errors.New("MAX_UPLOAD_BYTES must be positive"))
	}
	if c.MaxFileRows <= 0 {
		problems = append(problems, errors.New("MAX_FILE_ROWS must be positive"))
	}
	if c.ChunkSize <= 0 || c.ChunkSize > c.MaxFileRows {
		problems = append(problems, errors.New("CHUNK_SIZE must be positive and not greater than MAX_FILE_ROWS"))
	}
	return problems
}

func (c Config) validateMoney() []error {
	var problems []error
	if c.MinTransferCents < 1 {
		problems = append(problems, errors.New("MIN_TRANSFER_CENTS must be at least 1"))
	}
	if c.MaxTransferCents < c.MinTransferCents {
		problems = append(problems, errors.New("MAX_TRANSFER_CENTS must not be less than MIN_TRANSFER_CENTS"))
	}
	return problems
}

func (c Config) validateRateLimits() []error {
	var problems []error
	if c.RateLimitPerMinute <= 0 {
		problems = append(problems, errors.New("RATE_LIMIT_PER_MINUTE must be positive"))
	}
	if c.RateLimitBurst <= 0 {
		problems = append(problems, errors.New("RATE_LIMIT_BURST must be positive"))
	}
	if c.UploadsPerMinute <= 0 {
		problems = append(problems, errors.New("UPLOADS_PER_MINUTE must be positive"))
	}
	return problems
}

func (c Config) validateTLS() []error {
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return []error{errors.New("TLS_CERT_FILE and TLS_KEY_FILE must be set together")}
	}
	return nil
}

func (c Config) validateDatabaseURL() []error {
	return validateDatabaseURL("DATABASE_URL", c.DatabaseURL)
}

// validateDatabaseURL checks a PostgreSQL connection string.
func validateDatabaseURL(key, raw string) []error {
	if raw == "" {
		return []error{fmt.Errorf("%s is required", key)}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return []error{fmt.Errorf("%s: %w", key, err)}
	}
	switch {
	case u.Scheme != "postgres" && u.Scheme != "postgresql":
		return []error{fmt.Errorf("%s: scheme must be postgres or postgresql, got %q", key, u.Scheme)}
	case u.Host == "":
		return []error{fmt.Errorf("%s: host is required", key)}
	}
	return nil
}

// parser reads raw values and records every problem it finds.
type parser struct {
	getenv   func(string) string
	problems []error
}

func (p *parser) string(key, def string) string {
	if v := p.getenv(key); v != "" {
		return v
	}
	return def
}

func (p *parser) int(key string, def int) int {
	raw := p.getenv(key)
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		p.problems = append(p.problems, fmt.Errorf("%s: %w", key, err))
		return def
	}
	return v
}

func (p *parser) int64(key string, def int64) int64 {
	raw := p.getenv(key)
	if raw == "" {
		return def
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		p.problems = append(p.problems, fmt.Errorf("%s: %w", key, err))
		return def
	}
	return v
}

func (p *parser) duration(key string, def time.Duration) time.Duration {
	raw := p.getenv(key)
	if raw == "" {
		return def
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		p.problems = append(p.problems, fmt.Errorf("%s: %w", key, err))
		return def
	}
	return v
}

func (p *parser) logLevel(key string, def slog.Level) slog.Level {
	raw := p.getenv(key)
	if raw == "" {
		return def
	}
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		p.problems = append(p.problems, fmt.Errorf("%s: unknown level %q, want debug, info, warn or error", key, raw))
		return def
	}
}

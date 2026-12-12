// Package observability configures logging.
package observability

import (
	"log/slog"
	"os"
)

// NewLogger creates a JSON logger at the given level.
func NewLogger(level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}

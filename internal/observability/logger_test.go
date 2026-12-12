package observability

import (
	"context"
	"log/slog"
	"testing"
)

func TestNewLogger_KeepsTheConfiguredLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args slog.Level
		name string
	}{
		{name: "Enables debug.", args: slog.LevelDebug},
		{name: "Enables info.", args: slog.LevelInfo},
		{name: "Enables warn.", args: slog.LevelWarn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := NewLogger(tt.args)
			if res == nil {
				t.Fatal("NewLogger() = nil, want a logger")
			}

			if !res.Enabled(context.Background(), tt.args) {
				t.Errorf("NewLogger(%v) does not enable %v", tt.args, tt.args)
			}
		})
	}
}

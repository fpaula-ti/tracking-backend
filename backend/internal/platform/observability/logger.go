package observability

import (
	"io"
	"log/slog"
	"strings"
)

var (
	defaultService = "api"
	defaultEnv     = "development"
)

// Options configures the application logger.
type Options struct {
	Service      string
	Environment  string
	LogLevel     string
	SampleRate   float64
	IsProduction bool
}

// NewLogger builds the root slog.Logger with JSON envelope and INFO sampling in production.
func NewLogger(w io.Writer, opts Options) *slog.Logger {
	if opts.Service != "" {
		defaultService = opts.Service
	}
	if opts.Environment != "" {
		defaultEnv = opts.Environment
	}

	level := parseLevel(opts.LogLevel)
	inner := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{Key: "ts", Value: a.Value}
			}
			return a
		},
	})
	handler := slog.Handler(inner)
	if opts.IsProduction {
		handler = newSamplingHandler(inner, opts.SampleRate, true)
	}
	return slog.New(handler)
}

func parseLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "info", "":
		return slog.LevelInfo
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

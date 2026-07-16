package observability

import "log/slog"

// ErrorFields builds the standardized error sub-object for log envelopes.
func ErrorFields(code, kind, detail string) slog.Attr {
	return slog.Group("error",
		slog.String("code", code),
		slog.String("kind", kind),
		slog.String("detail", detail),
	)
}

// ContextFields builds the optional context sub-object from key-value pairs.
// keys must be strings; values are passed through to slog.Any.
func ContextFields(pairs ...any) slog.Attr {
	attrs := make([]any, 0, len(pairs))
	attrs = append(attrs, pairs...)
	return slog.Group("context", attrs...)
}

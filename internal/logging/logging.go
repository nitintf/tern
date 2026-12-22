// Package logging sets up the structured logger every binary uses.
//
// There is no global logger: main builds one with New and passes it
// down. Log with the *Context methods (InfoContext, ErrorContext...)
// inside a request, and the line carries the request's ID automatically.
package logging

import (
	"context"
	"io"
	"log/slog"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httplog/v3"
)

// Schema returns the field names for log lines: OpenTelemetry's, so log
// tools understand them. In a terminal it is trimmed to the essentials.
func Schema(json bool) *httplog.Schema {
	return httplog.SchemaOTEL.Concise(!json)
}

// New returns a logger that writes to w. JSON is for staging and
// production, where log tools index the fields; text is for terminals.
func New(w io.Writer, json bool, level slog.Level) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level, ReplaceAttr: Schema(json).ReplaceAttr}
	var h slog.Handler
	if json {
		h = slog.NewJSONHandler(w, opts)
	} else {
		h = slog.NewTextHandler(w, opts)
	}
	return slog.New(contextHandler{h})
}

// contextHandler adds the request ID from the context to every line
// logged with a *Context method during a request.
type contextHandler struct{ slog.Handler }

func (h contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := middleware.GetReqID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return contextHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{h.Handler.WithGroup(name)}
}

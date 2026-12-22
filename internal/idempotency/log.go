package idempotency

import "log/slog"

func httplogAttr(key string) slog.Attr { return slog.String("idempotency.key", key) }

func httplogErr(err error) slog.Attr { return slog.String("idempotency.error", err.Error()) }

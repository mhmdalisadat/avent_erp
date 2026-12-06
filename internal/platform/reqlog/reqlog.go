// Package reqlog stores a request-scoped *slog.Logger in context.
// Split from logx to avoid import cycles with auth/httpx.
package reqlog

import (
	"context"
	"log/slog"
)

type ctxKey struct{}

func From(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return slog.Default()
	}
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

func With(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

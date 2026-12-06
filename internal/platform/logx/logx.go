// Package logx provides request-scoped structured logging helpers.
package logx

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/reqlog"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type metaKey struct{}

type requestMeta struct {
	UserID string
}

// Setup configures the process-wide slog default logger.
func Setup(appEnv string) {
	env := strings.ToLower(appEnv)
	level := slog.LevelInfo
	if env == "development" || env == "dev" || env == "" {
		level = slog.LevelDebug
	}

	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if env == "production" || env == "prod" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(handler))
}

// From returns the request logger, or slog.Default().
func From(ctx context.Context) *slog.Logger {
	return reqlog.From(ctx)
}

// Middleware attaches a request-scoped logger (request_id, method, path, optional org).
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := middleware.GetReqID(r.Context())
		meta := &requestMeta{}

		attrs := []any{
			"request_id", reqID,
			"method", r.Method,
			"path", r.URL.Path,
		}
		if orgID := chi.URLParam(r, "orgID"); orgID != "" {
			attrs = append(attrs, "org_id", orgID)
		}

		logger := slog.Default().With(attrs...)
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		ctx := reqlog.With(r.Context(), logger)
		ctx = context.WithValue(ctx, metaKey{}, meta)
		next.ServeHTTP(ww, r.WithContext(ctx))

		completed := logger
		if meta.UserID != "" {
			completed = logger.With("user_id", meta.UserID)
		}
		completed.Info("request completed",
			"status", ww.Status(),
			"bytes", ww.BytesWritten(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

// EnrichUser adds user_id to the request logger and access-log metadata (after auth).
func EnrichUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if uid, ok := auth.UserIDFromContext(ctx); ok {
			if meta, ok := ctx.Value(metaKey{}).(*requestMeta); ok && meta != nil {
				meta.UserID = uid
			}
			ctx = reqlog.With(ctx, reqlog.From(ctx).With("user_id", uid))
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Recoverer logs panics with stack and returns a bilingual 500 via writeInternal.
func Recoverer(writeInternal func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					err, ok := rec.(error)
					if !ok {
						err = fmtError(rec)
					}
					reqlog.From(r.Context()).Error("panic recovered",
						"err", err,
						"stack", stackTrace(),
					)
					writeInternal(w, r, err)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

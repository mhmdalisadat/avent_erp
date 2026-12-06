package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/avent_erp/internal/platform/httpx"
)

type ctxKey struct{}

func UserIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(ctxKey{}).(string)
	return v, ok && v != ""
}

func withUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, ctxKey{}, userID)
}

// WithUserID stores the acting user. The shop API-key middleware uses it so invoice
// posting runs as the key's creator.
func WithUserID(ctx context.Context, userID string) context.Context {
	return withUserID(ctx, userID)
}

// RequireUserID extracts the authenticated user id or writes 401.
func RequireUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	uid, ok := UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteFail(w, http.StatusUnauthorized, "UNAUTHORIZED",
			"unauthorized",
			"احراز هویت نشده‌اید",
		)
		return "", false
	}
	return uid, true
}

// Middleware validates Bearer JWT and stores user id in request context.
func Middleware(tm *TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			const prefix = "Bearer "
			if !strings.HasPrefix(header, prefix) {
				httpx.WriteFail(w, http.StatusUnauthorized, "MISSING_TOKEN",
					"missing bearer token",
					"توکن احراز هویت ارسال نشده است",
				)
				return
			}
			claims, err := tm.Parse(header[len(prefix):])
			if err != nil {
				httpx.WriteFail(w, http.StatusUnauthorized, "INVALID_TOKEN",
					"invalid token",
					"توکن نامعتبر است",
				)
				return
			}
			next.ServeHTTP(w, r.WithContext(withUserID(r.Context(), claims.UserID)))
		})
	}
}

package middlewares

import (
	"context"
	"expense-tracker/internal/src/httpx"
	"net/http"
	"strings"
)

type tokenParser interface {
	ParseAccessToken(tokenStr string) (int64, error)
}

// custom type for storing userID (to avoid context key collisions)
type userIDKey struct{}

func Auth(parser tokenParser) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ") // to get Bearer <token>
			if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
				unauthorized(w, "missing or malformed Authorization header")
				return
			}

			userID, err := parser.ParseAccessToken(token)
			if err != nil {
				unauthorized(w, "invalid or expired token")
				return
			}

			ctx := context.WithValue(r.Context(), userIDKey{}, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Return logged-in user's ID stored in context (by Auth)
func UserID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey{}).(int64)
	return id, ok
}

func unauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpx.Error(w, http.StatusUnauthorized, message)
}

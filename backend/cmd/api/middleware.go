package main

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
)

// Middleware is a function that wraps a handler with extra behaviour and returns
// a new handler: func(next http.Handler) http.Handler. It runs code before (and
// optionally after) calling next. Auth, logging and request ids are all middleware.

// accessTokenParser is what the auth middleware needs from *auth.TokenIssuer.
type accessTokenParser interface {
	ParseAccessToken(token string) (int64, error)
}

// ctxKey is unexported, so no other package can create a key that collides with ours.
// Using a plain string like "userID" as a context key is a classic mistake for that reason.
type ctxKey int

const userIDKey ctxKey = 0

// requireAuth rejects requests without a valid access token. For valid ones it stores
// the user id in the request's context, where handlers read it with userIDFrom.
func requireAuth(tokens accessTokenParser) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Expected header: "Authorization: Bearer <token>".
			// strings.CutPrefix returns the rest and whether the prefix was there.
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || token == "" {
				unauthorized(w)
				return
			}

			userID, err := tokens.ParseAccessToken(token)
			if err != nil {
				// Debug, not Error: expired tokens are normal (every 15 minutes per user).
				slog.Debug("rejected access token", "err", err)
				unauthorized(w)
				return
			}

			// Contexts are immutable: WithValue returns a new one, and r.WithContext
			// a new request carrying it. The original request is untouched.
			ctx := context.WithValue(r.Context(), userIDKey, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// userIDFrom returns the user id that requireAuth stored. ok is false if the
// handler was mounted without requireAuth, which is a programming error.
func userIDFrom(ctx context.Context) (int64, bool) {
	// The ".(int64)" is a type assertion: context values are stored as `any`.
	// The two-value form returns ok=false instead of panicking if the type is wrong.
	id, ok := ctx.Value(userIDKey).(int64)
	return id, ok
}

func unauthorized(w http.ResponseWriter) {
	// WWW-Authenticate tells the client which scheme to use (required by the HTTP spec for 401).
	w.Header().Set("WWW-Authenticate", `Bearer realm="pulse"`)
	writeError(w, http.StatusUnauthorized, "unauthorized", "Missing or invalid access token.")
}

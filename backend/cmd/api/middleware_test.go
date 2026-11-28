package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeParser accepts exactly one token string.
type fakeParser struct{}

func (fakeParser) ParseAccessToken(token string) (int64, error) {
	if token == "good-token" {
		return 42, nil
	}
	return 0, errors.New("bad token")
}

func TestRequireAuth(t *testing.T) {
	tests := []struct {
		name       string
		header     string // value of the Authorization header; "" means not sent
		wantStatus int
		wantUserID int64
	}{
		{name: "valid token", header: "Bearer good-token", wantStatus: http.StatusOK, wantUserID: 42},
		{name: "no header", header: "", wantStatus: http.StatusUnauthorized},
		{name: "invalid token", header: "Bearer bad-token", wantStatus: http.StatusUnauthorized},
		{name: "wrong scheme", header: "Basic dXNlcjpwYXNz", wantStatus: http.StatusUnauthorized},
		{name: "bearer with no token", header: "Bearer ", wantStatus: http.StatusUnauthorized},
		{name: "lowercase scheme", header: "bearer good-token", wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The "next" handler records whether it ran and what user id it saw.
			var reached bool
			var gotID int64
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached = true
				gotID, _ = userIDFrom(r.Context())
			})

			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()

			requireAuth(fakeParser{})(next).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK {
				if !reached || gotID != tt.wantUserID {
					t.Errorf("next reached = %v with user %d, want true with %d", reached, gotID, tt.wantUserID)
				}
				return
			}
			if reached {
				t.Error("next handler ran for an unauthorized request")
			}
			if rec.Header().Get("WWW-Authenticate") == "" {
				t.Error("401 without a WWW-Authenticate header")
			}
		})
	}
}

func TestUserIDFromEmptyContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if _, ok := userIDFrom(req.Context()); ok {
		t.Error("ok = true for a context without a user id")
	}
}

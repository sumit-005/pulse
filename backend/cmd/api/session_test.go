package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sumit-005/pulse/backend/internal/auth"
	"github.com/sumit-005/pulse/backend/internal/db"
	"github.com/sumit-005/pulse/backend/internal/store"
)

// ---- Refresh ----

type fakeRefreshStore struct {
	userID  int64
	err     error
	gotOld  []byte
	gotNew  []byte
	gotCall bool
}

func (f *fakeRefreshStore) RotateRefreshToken(ctx context.Context, oldHash, newHash []byte, exp time.Time) (int64, error) {
	f.gotCall, f.gotOld, f.gotNew = true, oldHash, newHash
	return f.userID, f.err
}

func TestHandleRefresh(t *testing.T) {
	tokens, err := auth.NewTokenIssuer([]byte(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		cookie      string // "" means no cookie sent
		storeErr    error
		wantStatus  int
		wantCleared bool // response deletes the cookie
	}{
		{name: "valid cookie", cookie: "old-token", wantStatus: http.StatusOK},
		{name: "no cookie", cookie: "", wantStatus: http.StatusUnauthorized},
		{name: "unknown or expired", cookie: "old-token", storeErr: store.ErrInvalidRefreshToken, wantStatus: http.StatusUnauthorized, wantCleared: true},
		{name: "reused token", cookie: "old-token", storeErr: store.ErrRefreshTokenReused, wantStatus: http.StatusUnauthorized, wantCleared: true},
		{name: "database down", cookie: "old-token", storeErr: errors.New("conn refused"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeRefreshStore{userID: 9, err: tt.storeErr}
			req := httptest.NewRequest(http.MethodPost, "/auth/refresh", nil)
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: tt.cookie})
			}
			rec := httptest.NewRecorder()

			handleRefresh(fake, tokens, true)(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tt.wantStatus, rec.Body)
			}
			cookies := rec.Result().Cookies()

			if tt.wantStatus != http.StatusOK {
				cleared := len(cookies) == 1 && cookies[0].MaxAge < 0
				if cleared != tt.wantCleared {
					t.Errorf("cookie cleared = %v, want %v (cookies: %v)", cleared, tt.wantCleared, cookies)
				}
				return
			}

			// Success: the store got the hash of the cookie (never the cookie itself)...
			if !bytes.Equal(fake.gotOld, auth.HashRefreshToken("old-token")) {
				t.Error("store did not receive the hash of the old cookie")
			}
			// ...a new cookie was set whose hash is what the store saved...
			if len(cookies) != 1 || cookies[0].Value == "old-token" || !bytes.Equal(fake.gotNew, auth.HashRefreshToken(cookies[0].Value)) {
				t.Errorf("new cookie missing, unchanged, or not matching the stored hash: %v", cookies)
			}
			// ...and the new access token belongs to the store's user.
			var resp tokenResponse
			if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if id, err := tokens.ParseAccessToken(resp.AccessToken); err != nil || id != 9 {
				t.Errorf("access token user = %d, err = %v; want 9", id, err)
			}
		})
	}
}

// ---- Logout ----

type fakeLogoutStore struct {
	err     error
	gotHash []byte
}

func (f *fakeLogoutStore) RevokeRefreshToken(ctx context.Context, hash []byte) error {
	f.gotHash = hash
	return f.err
}

func TestHandleLogout(t *testing.T) {
	tests := []struct {
		name       string
		cookie     string
		storeErr   error
		wantStatus int
		wantRevoke bool
	}{
		{name: "with cookie", cookie: "tok", wantStatus: http.StatusNoContent, wantRevoke: true},
		{name: "no cookie is still fine", cookie: "", wantStatus: http.StatusNoContent},
		{name: "database down", cookie: "tok", storeErr: errors.New("down"), wantStatus: http.StatusInternalServerError, wantRevoke: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeLogoutStore{err: tt.storeErr}
			req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: tt.cookie})
			}
			rec := httptest.NewRecorder()

			handleLogout(fake, true)(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if revoked := fake.gotHash != nil; revoked != tt.wantRevoke {
				t.Errorf("revoked = %v, want %v", revoked, tt.wantRevoke)
			}
			if tt.wantRevoke && !bytes.Equal(fake.gotHash, auth.HashRefreshToken(tt.cookie)) {
				t.Error("revoked the wrong hash")
			}
			if tt.wantStatus == http.StatusNoContent {
				c := rec.Result().Cookies()
				if len(c) != 1 || c[0].MaxAge >= 0 {
					t.Errorf("cookie not cleared: %v", c)
				}
			}
		})
	}
}

// ---- Me ----

type fakeMeStore struct {
	me  store.Me
	err error
}

func (f fakeMeStore) GetMe(ctx context.Context, userID int64) (store.Me, error) {
	return f.me, f.err
}

func TestHandleMe(t *testing.T) {
	me := store.Me{
		User: db.GetUserByIDRow{ID: 42, Email: "sumit@example.com", Name: "Sumit"},
		Organizations: []db.ListOrganizationsForUserRow{
			{ID: 7, Name: "Sumit's organization", Role: "owner"},
		},
	}

	tests := []struct {
		name       string
		withUser   bool // whether the context carries a user id (as requireAuth would set)
		store      fakeMeStore
		wantStatus int
	}{
		{name: "logged in", withUser: true, store: fakeMeStore{me: me}, wantStatus: http.StatusOK},
		{name: "user deleted", withUser: true, store: fakeMeStore{err: store.ErrNotFound}, wantStatus: http.StatusUnauthorized},
		{name: "database down", withUser: true, store: fakeMeStore{err: errors.New("down")}, wantStatus: http.StatusInternalServerError},
		{name: "mounted without requireAuth", withUser: false, store: fakeMeStore{me: me}, wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			if tt.withUser {
				req = req.WithContext(context.WithValue(req.Context(), userIDKey, int64(42)))
			}
			rec := httptest.NewRecorder()

			handleMe(tt.store)(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			var resp meResponse
			if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if resp.User.ID != 42 || len(resp.Organizations) != 1 || resp.Organizations[0].Role != "owner" {
				t.Errorf("unexpected body: %+v", resp)
			}
		})
	}
}

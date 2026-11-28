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

// fakeAccounts records what it was called with and returns a canned result.
type fakeAccounts struct {
	err    error
	called bool
	got    store.CreateAccountParams
}

func (f *fakeAccounts) CreateAccount(ctx context.Context, p store.CreateAccountParams) (store.Account, error) {
	f.called = true
	f.got = p
	if f.err != nil {
		return store.Account{}, f.err
	}
	return store.Account{
		User:         db.CreateUserRow{ID: 1, Email: p.Email, Name: p.Name},
		Organization: db.Organization{ID: 7, Name: p.OrganizationName},
	}, nil
}

func TestHandleSignup(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		storeErr   error
		wantStatus int
		wantCode   string // error code in the response; "" for success
		wantField  string // a field expected in validation errors
		wantStored bool   // whether the store should have been called
	}{
		{
			name:       "valid signup",
			body:       `{"email":" sumit@example.com ","password":"secret123","name":"Sumit"}`,
			wantStatus: http.StatusCreated,
			wantStored: true,
		},
		{
			name:       "not JSON",
			body:       `email=sumit@example.com`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_json",
		},
		{
			name:       "unknown field",
			body:       `{"emial":"sumit@example.com","password":"secret123"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_json",
		},
		{
			name:       "missing email",
			body:       `{"password":"secret123"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "email",
		},
		{
			name:       "bad email",
			body:       `{"email":"not-an-email","password":"secret123"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "email",
		},
		{
			name:       "short password",
			body:       `{"email":"sumit@example.com","password":"short"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "password",
		},
		{
			name:       "password over 72 bytes",
			body:       `{"email":"sumit@example.com","password":"` + strings.Repeat("a", 73) + `"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "password",
		},
		{
			name:       "email already taken",
			body:       `{"email":"sumit@example.com","password":"secret123"}`,
			storeErr:   store.ErrEmailTaken,
			wantStatus: http.StatusConflict,
			wantCode:   "email_taken",
			wantStored: true,
		},
		{
			name:       "database failure",
			body:       `{"email":"sumit@example.com","password":"secret123"}`,
			storeErr:   errors.New("connection reset"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal",
			wantStored: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeAccounts{err: tt.storeErr}
			req := httptest.NewRequest(http.MethodPost, "/auth/signup", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()

			handleSignup(fake)(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if fake.called != tt.wantStored {
				t.Errorf("store called = %v, want %v", fake.called, tt.wantStored)
			}

			if tt.wantCode == "" {
				var resp signupResponse
				if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
					t.Fatalf("decode success body: %v", err)
				}
				if resp.User.Email != "sumit@example.com" {
					t.Errorf("email = %q, want trimmed sumit@example.com", resp.User.Email)
				}
				if resp.Organization.Name != "Sumit's organization" {
					t.Errorf("org name = %q", resp.Organization.Name)
				}
				if fake.got.PasswordHash == "" || fake.got.PasswordHash == "secret123" {
					t.Error("store received an empty or unhashed password")
				}
				if strings.Contains(rec.Body.String(), "password") {
					t.Error("response body mentions password")
				}
				return
			}

			var errResp errorResponse
			if err := json.NewDecoder(rec.Body).Decode(&errResp); err != nil {
				t.Fatalf("decode error body: %v", err)
			}
			if errResp.Error.Code != tt.wantCode {
				t.Errorf("error code = %q, want %q", errResp.Error.Code, tt.wantCode)
			}
			if tt.wantField != "" {
				if _, ok := errResp.Error.Fields[tt.wantField]; !ok {
					t.Errorf("fields = %v, want an entry for %q", errResp.Error.Fields, tt.wantField)
				}
			}
		})
	}
}

func TestDefaultOrgName(t *testing.T) {
	tests := []struct{ name, email, want string }{
		{"Sumit", "s@x.com", "Sumit's organization"},
		{"", "sumit@x.com", "sumit's organization"},
	}
	for _, tt := range tests {
		if got := defaultOrgName(tt.name, tt.email); got != tt.want {
			t.Errorf("defaultOrgName(%q, %q) = %q, want %q", tt.name, tt.email, got, tt.want)
		}
	}
}

// ---- Login ----

type fakeLoginStore struct {
	user         db.User
	getErr       error
	storeErr     error
	storedUserID int64
	storedHash   []byte
}

func (f *fakeLoginStore) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	if f.getErr != nil {
		return db.User{}, f.getErr
	}
	return f.user, nil
}

func (f *fakeLoginStore) CreateRefreshToken(ctx context.Context, userID int64, hash []byte, expiresAt time.Time) error {
	f.storedUserID = userID
	f.storedHash = hash
	return f.storeErr
}

func TestHandleLogin(t *testing.T) {
	// One real bcrypt hash shared by all cases: hashing is slow on purpose.
	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	user := db.User{ID: 5, Email: "sumit@example.com", PasswordHash: hash, Name: "Sumit"}

	tokens, err := auth.NewTokenIssuer([]byte(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		body       string
		getErr     error
		storeErr   error
		wantStatus int
		wantCode   string
	}{
		{name: "correct password", body: `{"email":"sumit@example.com","password":"secret123"}`, wantStatus: http.StatusOK},
		{name: "wrong password", body: `{"email":"sumit@example.com","password":"nope12345"}`, wantStatus: http.StatusUnauthorized, wantCode: "invalid_credentials"},
		{name: "unknown email", body: `{"email":"ghost@example.com","password":"secret123"}`, getErr: store.ErrNotFound, wantStatus: http.StatusUnauthorized, wantCode: "invalid_credentials"},
		{name: "missing password", body: `{"email":"sumit@example.com"}`, wantStatus: http.StatusUnprocessableEntity, wantCode: "validation_failed"},
		{name: "not JSON", body: `{`, wantStatus: http.StatusBadRequest, wantCode: "invalid_json"},
		{name: "database down", body: `{"email":"sumit@example.com","password":"secret123"}`, getErr: errors.New("conn refused"), wantStatus: http.StatusInternalServerError, wantCode: "internal"},
		{name: "refresh token not saved", body: `{"email":"sumit@example.com","password":"secret123"}`, storeErr: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantCode: "internal"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeLoginStore{user: user, getErr: tt.getErr, storeErr: tt.storeErr}
			req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()

			handleLogin(fake, tokens, true)(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tt.wantStatus, rec.Body)
			}

			if tt.wantCode != "" {
				var errResp errorResponse
				if err := json.NewDecoder(rec.Body).Decode(&errResp); err != nil {
					t.Fatalf("decode error body: %v", err)
				}
				if errResp.Error.Code != tt.wantCode {
					t.Errorf("code = %q, want %q", errResp.Error.Code, tt.wantCode)
				}
				if len(rec.Result().Cookies()) != 0 {
					t.Error("a failed login must not set a cookie")
				}
				return
			}

			// Success: the access token must belong to user 5.
			var resp loginResponse
			if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			gotID, err := tokens.ParseAccessToken(resp.AccessToken)
			if err != nil || gotID != 5 {
				t.Errorf("access token user = %d, err = %v; want 5", gotID, err)
			}

			// The refresh cookie must be locked down, and its hash saved in the store.
			cookies := rec.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != refreshCookieName {
				t.Fatalf("cookies = %v, want one %s cookie", cookies, refreshCookieName)
			}
			c := cookies[0]
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
				t.Errorf("cookie flags: HttpOnly=%v Secure=%v SameSite=%v", c.HttpOnly, c.Secure, c.SameSite)
			}
			if fake.storedUserID != 5 || !bytes.Equal(fake.storedHash, auth.HashRefreshToken(c.Value)) {
				t.Error("stored refresh token hash doesn't match the cookie")
			}
		})
	}
}

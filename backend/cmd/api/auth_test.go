package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

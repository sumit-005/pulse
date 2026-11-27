package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/sumit-005/pulse/backend/internal/auth"
	"github.com/sumit-005/pulse/backend/internal/store"
)

// accountCreator is all the signup handler needs from the data layer.
// *store.Store satisfies it; tests pass a fake.
type accountCreator interface {
	CreateAccount(ctx context.Context, p store.CreateAccountParams) (store.Account, error)
}

// signupRequest is what the client sends. The struct tags map JSON keys to fields.
type signupRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

// signupResponse is written field by field on purpose: returning db structs directly
// would make every future column (like password_hash) part of the public API.
type signupResponse struct {
	User         userJSON         `json:"user"`
	Organization organizationJSON `json:"organization"`
}

type userJSON struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

type organizationJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

const minPasswordLen = 8

// validate trims the input in place and returns a map of field -> problem.
// An empty map means the request is valid.
func (r *signupRequest) validate() map[string]string {
	r.Email = strings.TrimSpace(r.Email)
	r.Name = strings.TrimSpace(r.Name)
	// The password is NOT trimmed: spaces are legitimate password characters.

	problems := map[string]string{}

	if r.Email == "" {
		problems["email"] = "Email is required."
	} else if addr, err := mail.ParseAddress(r.Email); err != nil || addr.Address != r.Email {
		// The second check rejects inputs like "Sumit <s@x.com>", which ParseAddress accepts.
		problems["email"] = "Enter a valid email address."
	}

	switch {
	case len(r.Password) < minPasswordLen:
		problems["password"] = "Password must be at least 8 characters."
	case len(r.Password) > auth.MaxPasswordBytes:
		problems["password"] = "Password must be at most 72 bytes."
	}

	if len(r.Name) > 100 {
		problems["name"] = "Name must be at most 100 characters."
	}
	return problems
}

func handleSignup(accounts accountCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Cap the body at 1 MB so a client can't make us read gigabytes.
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

		var req signupRequest
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields() // a typo like "emial" becomes a 400, not a silent empty field
		if err := dec.Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON.")
			return
		}

		if problems := req.validate(); len(problems) > 0 {
			writeValidationError(w, problems)
			return
		}

		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			slog.Error("signup: hash password", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		account, err := accounts.CreateAccount(r.Context(), store.CreateAccountParams{
			Email:            req.Email,
			PasswordHash:     hash,
			Name:             req.Name,
			OrganizationName: defaultOrgName(req.Name, req.Email),
		})
		switch {
		case errors.Is(err, store.ErrEmailTaken):
			writeError(w, http.StatusConflict, "email_taken", "An account with this email already exists.")
			return
		case err != nil:
			slog.Error("signup: create account", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		writeJSON(w, http.StatusCreated, signupResponse{
			User: userJSON{
				ID:        account.User.ID,
				Email:     account.User.Email,
				Name:      account.User.Name,
				CreatedAt: account.User.CreatedAt,
			},
			Organization: organizationJSON{
				ID:   account.Organization.ID,
				Name: account.Organization.Name,
			},
		})
	}
}

// defaultOrgName gives every new user a starting organization they can rename later.
func defaultOrgName(name, email string) string {
	if name != "" {
		return name + "'s organization"
	}
	local, _, _ := strings.Cut(email, "@")
	return local + "'s organization"
}

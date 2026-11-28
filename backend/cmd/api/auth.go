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
	"github.com/sumit-005/pulse/backend/internal/db"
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

// ---- Login ----

// loginStore is what the login handler needs from the data layer.
type loginStore interface {
	GetUserByEmail(ctx context.Context, email string) (db.User, error)
	CreateRefreshToken(ctx context.Context, userID int64, tokenHash []byte, expiresAt time.Time) error
}

// accessTokenIssuer is what login needs from *auth.TokenIssuer.
type accessTokenIssuer interface {
	IssueAccessToken(userID int64) (string, time.Time, error)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	AccessToken string    `json:"accessToken"`
	TokenType   string    `json:"tokenType"` // always "Bearer": how to send it back
	ExpiresAt   time.Time `json:"expiresAt"`
	User        userJSON  `json:"user"`
}

const refreshCookieName = "pulse_refresh"

func handleLogin(users loginStore, tokens accessTokenIssuer, secureCookies bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

		var req loginRequest
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON.")
			return
		}
		req.Email = strings.TrimSpace(req.Email)
		if req.Email == "" || req.Password == "" {
			writeValidationError(w, map[string]string{"credentials": "Email and password are required."})
			return
		}

		// One message for both "no such email" and "wrong password", so the
		// response never reveals whether an email has an account.
		invalid := func() {
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password.")
		}

		user, err := users.GetUserByEmail(r.Context(), req.Email)
		switch {
		case errors.Is(err, store.ErrNotFound):
			auth.WasteTime(req.Password) // same response time as a wrong password
			invalid()
			return
		case err != nil:
			slog.Error("login: get user", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		ok, err := auth.CheckPassword(user.PasswordHash, req.Password)
		if err != nil {
			slog.Error("login: check password", "err", err, "user_id", user.ID)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		if !ok {
			invalid()
			return
		}

		accessToken, accessExpires, err := tokens.IssueAccessToken(user.ID)
		if err != nil {
			slog.Error("login: issue access token", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		refreshToken, refreshHash, err := auth.NewRefreshToken()
		if err != nil {
			slog.Error("login: new refresh token", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		refreshExpires := time.Now().Add(auth.RefreshTokenTTL)
		if err := users.CreateRefreshToken(r.Context(), user.ID, refreshHash, refreshExpires); err != nil {
			slog.Error("login: store refresh token", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		// The cookie must be set before writeJSON calls WriteHeader.
		setRefreshCookie(w, refreshToken, refreshExpires, secureCookies)

		writeJSON(w, http.StatusOK, loginResponse{
			AccessToken: accessToken,
			TokenType:   "Bearer",
			ExpiresAt:   accessExpires,
			User: userJSON{
				ID:        user.ID,
				Email:     user.Email,
				Name:      user.Name,
				CreatedAt: user.CreatedAt,
			},
		})
	}
}

// setRefreshCookie puts the refresh token in a locked-down cookie.
func setRefreshCookie(w http.ResponseWriter, token string, expires time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:    refreshCookieName,
		Value:   token,
		Path:    "/",
		Expires: expires,
		// HttpOnly: JavaScript can't read it, so an XSS bug can't steal it.
		HttpOnly: true,
		// Secure: only sent over HTTPS. Browsers treat http://localhost as secure.
		Secure: secure,
		// Strict: never sent on requests started by other sites (CSRF protection).
		SameSite: http.SameSiteStrictMode,
	})
}

// clearRefreshCookie tells the browser to delete the cookie. A cookie is deleted by
// sending one with the same name and path and MaxAge < 0 (Go writes "Max-Age=0").
func clearRefreshCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// ---- Refresh ----

type refreshStore interface {
	RotateRefreshToken(ctx context.Context, oldHash, newHash []byte, newExpiresAt time.Time) (int64, error)
}

type tokenResponse struct {
	AccessToken string    `json:"accessToken"`
	TokenType   string    `json:"tokenType"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// handleRefresh exchanges the refresh cookie for a new access token and a new refresh
// cookie. The dashboard calls it when the access token expires, and on page load
// (the access token lives in memory, so a reload loses it).
func handleRefresh(sessions refreshStore, tokens accessTokenIssuer, secureCookies bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(refreshCookieName)
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "invalid_refresh_token", "Please log in again.")
			return
		}

		newToken, newHash, err := auth.NewRefreshToken()
		if err != nil {
			slog.Error("refresh: new refresh token", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		newExpires := time.Now().Add(auth.RefreshTokenTTL)

		userID, err := sessions.RotateRefreshToken(r.Context(), auth.HashRefreshToken(cookie.Value), newHash, newExpires)
		switch {
		case errors.Is(err, store.ErrRefreshTokenReused):
			// Worth a warning: this is what a stolen token looks like.
			slog.Warn("refresh token reused; all sessions for the user revoked")
			clearRefreshCookie(w, secureCookies)
			writeError(w, http.StatusUnauthorized, "invalid_refresh_token", "Please log in again.")
			return
		case errors.Is(err, store.ErrInvalidRefreshToken):
			clearRefreshCookie(w, secureCookies)
			writeError(w, http.StatusUnauthorized, "invalid_refresh_token", "Please log in again.")
			return
		case err != nil:
			slog.Error("refresh: rotate token", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		accessToken, accessExpires, err := tokens.IssueAccessToken(userID)
		if err != nil {
			slog.Error("refresh: issue access token", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		setRefreshCookie(w, newToken, newExpires, secureCookies)
		writeJSON(w, http.StatusOK, tokenResponse{
			AccessToken: accessToken,
			TokenType:   "Bearer",
			ExpiresAt:   accessExpires,
		})
	}
}

// ---- Logout ----

type logoutStore interface {
	RevokeRefreshToken(ctx context.Context, tokenHash []byte) error
}

// handleLogout revokes the refresh token and deletes the cookie. It always answers 204,
// even with no cookie: logging out twice is not an error (the operation is idempotent).
// The access token stays valid until it expires (at most 15 minutes); the dashboard
// simply forgets it.
func handleLogout(sessions logoutStore, secureCookies bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(refreshCookieName); err == nil && cookie.Value != "" {
			if err := sessions.RevokeRefreshToken(r.Context(), auth.HashRefreshToken(cookie.Value)); err != nil {
				slog.Error("logout: revoke token", "err", err)
				writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
				return
			}
		}
		clearRefreshCookie(w, secureCookies)
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- Me ----

type meStore interface {
	GetMe(ctx context.Context, userID int64) (store.Me, error)
}

type meResponse struct {
	User          userJSON            `json:"user"`
	Organizations []membershipOrgJSON `json:"organizations"`
}

type membershipOrgJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// handleMe returns the logged-in user. It must be mounted behind requireAuth.
func handleMe(users meStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := userIDFrom(r.Context())
		if !ok {
			// Only happens if someone forgets requireAuth in the router: a bug, not a client error.
			slog.Error("me: no user id in context; is requireAuth missing?")
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		me, err := users.GetMe(r.Context(), userID)
		switch {
		case errors.Is(err, store.ErrNotFound):
			// Valid token, but the account has since been deleted.
			unauthorized(w)
			return
		case err != nil:
			slog.Error("me: load user", "err", err, "user_id", userID)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}

		// make with length 0 and capacity len(...): JSON shows [] rather than null
		// when there are none, and append never has to grow the slice.
		orgs := make([]membershipOrgJSON, 0, len(me.Organizations))
		for _, o := range me.Organizations {
			orgs = append(orgs, membershipOrgJSON{ID: o.ID, Name: o.Name, Role: o.Role})
		}

		writeJSON(w, http.StatusOK, meResponse{
			User: userJSON{
				ID:        me.User.ID,
				Email:     me.User.Email,
				Name:      me.User.Name,
				CreatedAt: me.User.CreatedAt,
			},
			Organizations: orgs,
		})
	}
}

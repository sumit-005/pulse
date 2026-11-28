package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Two kinds of token, with different jobs:
//
//   - Access token: a signed JWT the browser sends on every API request
//     (Authorization: Bearer <token>). The server checks the signature and expiry
//     without touching the database, which is fast. The catch: it can't be revoked
//     before it expires, so it lives only 15 minutes.
//   - Refresh token: a random string in an httpOnly cookie, stored (hashed) in the
//     database. Used only to get a new access token. Because it is in the database,
//     it can be revoked (logout) at any time. It lives 30 days.

const (
	AccessTokenTTL  = 15 * time.Minute
	RefreshTokenTTL = 30 * 24 * time.Hour
	issuer          = "pulse"
	minSecretBytes  = 32
)

// ErrInvalidToken covers every reason a token is rejected (bad signature, expired,
// wrong algorithm...). Callers only need to know "not valid"; the details go to logs.
var ErrInvalidToken = errors.New("invalid token")

// TokenIssuer signs and verifies access tokens.
type TokenIssuer struct {
	secret []byte
	now    func() time.Time // a field instead of calling time.Now directly, so tests can control time
}

// NewTokenIssuer requires a secret of at least 32 bytes: HS256 is only as strong as its key.
func NewTokenIssuer(secret []byte) (*TokenIssuer, error) {
	if len(secret) < minSecretBytes {
		return nil, fmt.Errorf("jwt secret must be at least %d bytes, got %d", minSecretBytes, len(secret))
	}
	return &TokenIssuer{secret: secret, now: time.Now}, nil
}

// IssueAccessToken returns a signed JWT for userID and when it expires.
func (t *TokenIssuer) IssueAccessToken(userID int64) (string, time.Time, error) {
	now := t.now()
	expiresAt := now.Add(AccessTokenTTL)
	claims := jwt.RegisteredClaims{
		Issuer:    issuer,
		Subject:   strconv.FormatInt(userID, 10), // JWT "sub" is a string by spec
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, expiresAt, nil
}

// ParseAccessToken verifies token and returns the user ID inside it.
func (t *TokenIssuer) ParseAccessToken(token string) (int64, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return t.secret, nil },
		// Accept ONLY HS256. Without this, a classic attack sends a token with
		// "alg": "none" (no signature) or a different algorithm and gets it accepted.
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now),
	)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: bad subject", ErrInvalidToken)
	}
	return userID, nil
}

// NewRefreshToken returns a random token for the cookie and its SHA-256 hash for the database.
func NewRefreshToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	// crypto/rand, never math/rand: math/rand is predictable, which is fatal for secrets.
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("generate refresh token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b) // URL-safe, fits in a cookie
	return token, HashRefreshToken(token), nil
}

// HashRefreshToken is how a cookie value is looked up in the database.
func HashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

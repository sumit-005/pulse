package auth

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var testSecret = []byte(strings.Repeat("s", 32))

func TestNewTokenIssuerRejectsShortSecret(t *testing.T) {
	if _, err := NewTokenIssuer([]byte("too-short")); err == nil {
		t.Fatal("expected an error for a short secret")
	}
}

func TestAccessTokenRoundTrip(t *testing.T) {
	ti, err := NewTokenIssuer(testSecret)
	if err != nil {
		t.Fatal(err)
	}
	token, expiresAt, err := ti.IssueAccessToken(42)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}
	if got := time.Until(expiresAt); got <= 14*time.Minute || got > AccessTokenTTL {
		t.Errorf("expires in %v, want about %v", got, AccessTokenTTL)
	}

	userID, err := ti.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("ParseAccessToken: %v", err)
	}
	if userID != 42 {
		t.Errorf("userID = %d, want 42", userID)
	}
}

func TestParseAccessTokenRejects(t *testing.T) {
	ti, _ := NewTokenIssuer(testSecret)
	valid, _, _ := ti.IssueAccessToken(42)

	// Issued 16 minutes "ago" by moving the issuer's clock back.
	past, _ := NewTokenIssuer(testSecret)
	past.now = func() time.Time { return time.Now().Add(-16 * time.Minute) }
	expired, _, _ := past.IssueAccessToken(42)

	other, _ := NewTokenIssuer([]byte(strings.Repeat("x", 32)))
	wrongSecret, _, _ := other.IssueAccessToken(42)

	// Same secret, but HS512 instead of HS256: must still be rejected.
	wrongAlg, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.RegisteredClaims{
		Issuer: issuer, Subject: "42",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(testSecret)

	tests := []struct {
		name  string
		token string
	}{
		{"expired", expired},
		{"wrong secret", wrongSecret},
		{"wrong algorithm", wrongAlg},
		{"tampered", valid[:len(valid)-2] + "xx"},
		{"garbage", "not.a.jwt"},
		{"empty", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ti.ParseAccessToken(tt.token)
			if !errors.Is(err, ErrInvalidToken) {
				t.Errorf("err = %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestNewRefreshToken(t *testing.T) {
	a, hashA, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := NewRefreshToken()
	if a == b {
		t.Error("two refresh tokens are identical")
	}
	if !bytes.Equal(hashA, HashRefreshToken(a)) {
		t.Error("returned hash does not match HashRefreshToken(token)")
	}
}

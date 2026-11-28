// Package auth holds password hashing and (later) token handling.
package auth

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// bcrypt only looks at the first 72 bytes of a password and silently ignores the rest,
// so "aaaa...(72)...X" and "aaaa...(72)...Y" would hash the same. Validation rejects
// longer passwords up front instead of letting that happen quietly.
const MaxPasswordBytes = 72

// cost is bcrypt's work factor: each +1 doubles the time to hash (and to brute-force).
// 12 takes roughly 200-300 ms on a laptop: fine for a login, painful for an attacker.
const cost = 12

// HashPassword returns a bcrypt hash of password. The hash includes a random salt,
// so hashing the same password twice gives two different strings.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// dummyHash is a real cost-12 bcrypt hash of a throwaway string. See WasteTime.
const dummyHash = "$2a$12$1.fQLmYBAXITo2BK2lYkbeP/XUwPVZkWAzak1.6bndEPtCoivZEJ2"

// WasteTime does a bcrypt comparison that always fails, taking as long as a real one.
// Login calls it when the email doesn't exist. Without it, "unknown email" answers in
// ~1 ms while "wrong password" takes ~250 ms, and an attacker could time the responses
// to learn which emails have accounts (user enumeration).
func WasteTime(password string) {
	_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte(password))
}

// CheckPassword reports whether password matches hash.
// A mismatch is (false, nil); only a broken hash is an error.
func CheckPassword(hash, password string) (bool, error) {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, bcrypt.ErrMismatchedHashAndPassword):
		return false, nil
	default:
		return false, fmt.Errorf("check password: %w", err)
	}
}

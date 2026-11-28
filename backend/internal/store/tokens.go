package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sumit-005/pulse/backend/internal/db"
)

var (
	// ErrInvalidRefreshToken: unknown or expired. The user simply has to log in again.
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	// ErrRefreshTokenReused: a token that was already used came back. Only one party
	// should ever hold a given token, so two uses mean it was probably stolen.
	ErrRefreshTokenReused = errors.New("refresh token reused")
)

// RotateRefreshToken swaps a refresh token for a new one and returns the user it belongs to.
//
// Rotation means every refresh token works exactly once. The flow, in one transaction:
//  1. Find the old token by its hash and lock the row (FOR UPDATE).
//  2. Unknown or expired → ErrInvalidRefreshToken.
//  3. Already revoked → someone is replaying an old token. Revoke ALL of the user's
//     tokens (log out everywhere) and return ErrRefreshTokenReused.
//  4. Otherwise revoke the old token and store the new one.
//
// The payoff of step 3: if an attacker steals a cookie and uses it, the real user's next
// refresh presents the same token again, which trips the alarm and logs the attacker out too.
func (s *Store) RotateRefreshToken(ctx context.Context, oldHash, newHash []byte, newExpiresAt time.Time) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)

	old, err := q.GetRefreshTokenForUpdate(ctx, oldHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrInvalidRefreshToken
	}
	if err != nil {
		return 0, fmt.Errorf("get refresh token: %w", err)
	}

	// RevokedAt is nullable in the table, so sqlc gives it a Valid flag: Valid means "not NULL".
	if old.RevokedAt.Valid {
		if err := q.RevokeAllRefreshTokensForUser(ctx, old.UserID); err != nil {
			return 0, fmt.Errorf("revoke all tokens: %w", err)
		}
		// Commit, so the "log out everywhere" sticks even though we return an error.
		if err := tx.Commit(ctx); err != nil {
			return 0, fmt.Errorf("commit revoke all: %w", err)
		}
		return 0, ErrRefreshTokenReused
	}

	if !time.Now().Before(old.ExpiresAt) {
		return 0, ErrInvalidRefreshToken
	}

	if err := q.RevokeRefreshToken(ctx, old.ID); err != nil {
		return 0, fmt.Errorf("revoke old token: %w", err)
	}
	err = q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID:    old.UserID,
		TokenHash: newHash,
		ExpiresAt: newExpiresAt,
	})
	if err != nil {
		return 0, fmt.Errorf("create new token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return old.UserID, nil
}

// RevokeRefreshToken is logout: the token stops working immediately.
// Unknown or already revoked tokens are not an error, so logout is safe to repeat.
func (s *Store) RevokeRefreshToken(ctx context.Context, tokenHash []byte) error {
	if err := s.q.RevokeRefreshTokenByHash(ctx, tokenHash); err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

// Me is the logged-in user plus the organizations they belong to.
type Me struct {
	User          db.GetUserByIDRow
	Organizations []db.ListOrganizationsForUserRow
}

// GetMe loads the user and their organizations. ErrNotFound if the user was deleted
// after their access token was issued.
func (s *Store) GetMe(ctx context.Context, userID int64) (Me, error) {
	user, err := s.q.GetUserByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Me{}, ErrNotFound
	}
	if err != nil {
		return Me{}, fmt.Errorf("get user: %w", err)
	}
	orgs, err := s.q.ListOrganizationsForUser(ctx, userID)
	if err != nil {
		return Me{}, fmt.Errorf("list organizations: %w", err)
	}
	return Me{User: user, Organizations: orgs}, nil
}

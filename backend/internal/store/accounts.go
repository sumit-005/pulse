// Package store is the app's data layer: operations that need more than one
// sqlc query, such as work that must happen in a single transaction.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sumit-005/pulse/backend/internal/db"
)

// ErrEmailTaken is a sentinel error: callers check for it with errors.Is
// and turn it into a 409 response, without knowing anything about Postgres.
var ErrEmailTaken = errors.New("email already registered")

// Store wraps the pool and the sqlc queries.
type Store struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, q: db.New(pool)}
}

type CreateAccountParams struct {
	Email            string
	PasswordHash     string
	Name             string
	OrganizationName string
}

type Account struct {
	User         db.CreateUserRow
	Organization db.Organization
}

// CreateAccount creates a user, their organization and the owner membership
// in one transaction: either all three rows exist afterwards, or none do.
// Without the transaction, a crash between steps could leave a user with no organization.
func (s *Store) CreateAccount(ctx context.Context, p CreateAccountParams) (Account, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("begin tx: %w", err)
	}
	// Rollback after a successful Commit is a no-op, so deferring it is safe and
	// guarantees cleanup on every early return below. Its error is ignored on purpose:
	// on the success path it is always ErrTxClosed.
	defer func() { _ = tx.Rollback(ctx) }()

	// Same generated queries, but running inside the transaction.
	q := s.q.WithTx(tx)

	user, err := q.CreateUser(ctx, db.CreateUserParams{
		Email:        p.Email,
		PasswordHash: p.PasswordHash,
		Name:         p.Name,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return Account{}, ErrEmailTaken
		}
		return Account{}, fmt.Errorf("create user: %w", err)
	}

	org, err := q.CreateOrganization(ctx, p.OrganizationName)
	if err != nil {
		return Account{}, fmt.Errorf("create organization: %w", err)
	}

	err = q.CreateMembership(ctx, db.CreateMembershipParams{
		UserID:         user.ID,
		OrganizationID: org.ID,
		Role:           "owner",
	})
	if err != nil {
		return Account{}, fmt.Errorf("create membership: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Account{}, fmt.Errorf("commit: %w", err)
	}
	return Account{User: user, Organization: org}, nil
}

// isUniqueViolation reports whether err is Postgres error 23505 (unique_violation).
// errors.As digs through any %w wrapping to find a *pgconn.PgError.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// ErrNotFound means the row asked for doesn't exist. Callers check it with errors.Is
// instead of depending on pgx.ErrNoRows, so the HTTP layer never imports pgx.
var ErrNotFound = errors.New("not found")

// GetUserByEmail returns the user including password_hash, for login only.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	user, err := s.q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.User{}, ErrNotFound
	}
	if err != nil {
		return db.User{}, fmt.Errorf("get user by email: %w", err)
	}
	return user, nil
}

// CreateRefreshToken stores the hash of a refresh token for userID.
func (s *Store) CreateRefreshToken(ctx context.Context, userID int64, tokenHash []byte, expiresAt time.Time) error {
	err := s.q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return fmt.Errorf("create refresh token: %w", err)
	}
	return nil
}

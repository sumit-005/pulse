-- name: CreateUser :one
-- Returns the new user without password_hash: callers after signup never need it.
INSERT INTO users (email, password_hash, name)
VALUES ($1, $2, $3)
RETURNING id, email, name, created_at, updated_at;

-- name: GetUserByEmail :one
-- Used only by login, which must compare the password hash.
SELECT id, email, password_hash, name, created_at, updated_at
FROM users
WHERE email = $1;

-- name: GetUserByID :one
-- Used by the auth middleware on every request: no password_hash.
SELECT id, email, name, created_at, updated_at
FROM users
WHERE id = $1;

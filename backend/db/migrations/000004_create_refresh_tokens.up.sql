-- A refresh token lets the browser get a new access token without logging in again.
-- Only a SHA-256 hash of the token is stored: if this table leaks, the hashes
-- can't be used as cookies. (A fast hash is fine here, unlike passwords: the token
-- is 32 random bytes, far too many possibilities to guess.)
CREATE TABLE refresh_tokens (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    -- NULL while the token is valid; set when it is used up or the user logs out.
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- "Revoke all of this user's tokens" (log out everywhere) looks up by user_id.
CREATE INDEX refresh_tokens_user_id_idx ON refresh_tokens (user_id);

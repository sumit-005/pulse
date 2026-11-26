-- citext = case-insensitive text. Comparisons and the UNIQUE index
-- treat Sumit@x.com and sumit@x.com as the same email.
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         citext      NOT NULL UNIQUE,
    -- Only the bcrypt hash is stored, never the password itself.
    password_hash text        NOT NULL,
    name          text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

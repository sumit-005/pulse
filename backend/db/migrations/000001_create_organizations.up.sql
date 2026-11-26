-- An organization owns monitors, status pages and members.
-- Every user gets one at signup; teams arrive in Phase 2.
CREATE TABLE organizations (
    -- Identity column: Postgres generates the number. "ALWAYS" means
    -- the app can't insert its own id by mistake.
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       text        NOT NULL CHECK (length(trim(name)) > 0),
    -- timestamptz stores an absolute instant (UTC inside);
    -- plain timestamp has no time zone and silently drifts across servers.
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

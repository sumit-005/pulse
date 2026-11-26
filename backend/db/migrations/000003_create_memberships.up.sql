-- Joins users to organizations (many-to-many) and says what they may do.
-- Phase 1 only creates 'owner' rows; Phase 2 adds invites for the other roles.
-- Having the table now means no data migration when teams arrive.
CREATE TABLE memberships (
    user_id         bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    organization_id bigint      NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    role            text        NOT NULL CHECK (role IN ('owner', 'admin', 'viewer')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- A user is in an organization at most once.
    PRIMARY KEY (user_id, organization_id)
);

-- The primary key index starts with user_id, so "orgs for this user" is fast.
-- "Members of this org" needs its own index.
CREATE INDEX memberships_organization_id_idx ON memberships (organization_id);

-- name: CreateMembership :exec
INSERT INTO memberships (user_id, organization_id, role)
VALUES ($1, $2, $3);

-- name: ListOrganizationsForUser :many
SELECT o.id, o.name, m.role, o.created_at
FROM organizations o
JOIN memberships m ON m.organization_id = o.id
WHERE m.user_id = $1
ORDER BY o.created_at;

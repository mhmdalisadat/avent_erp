-- name: CreateOrganization :one
INSERT INTO organizations (name, created_by_user_id)
VALUES ($1, $2)
RETURNING *;

-- name: GetOrganizationByID :one
SELECT * FROM organizations WHERE id = $1;

-- name: UpdateOrganization :one
UPDATE organizations
SET name = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListOrganizationsByUserID :many
SELECT o.*
FROM organizations o
JOIN memberships m ON m.organization_id = o.id
WHERE m.user_id = $1 AND m.is_active = TRUE
ORDER BY o.created_at DESC;

-- name: CreateMembership :one
INSERT INTO memberships (user_id, organization_id, role)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListMembershipsByOrgID :many
SELECT * FROM memberships
WHERE organization_id = $1 AND is_active = TRUE
ORDER BY created_at;

-- name: GetMembership :one
SELECT * FROM memberships
WHERE user_id = $1 AND organization_id = $2 AND is_active = TRUE;

-- name: InsertIntegrationKey :one
INSERT INTO integration_keys (
    organization_id, source, name, key_prefix, key_hash, created_by_user_id
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListIntegrationKeysByOrg :many
SELECT * FROM integration_keys
WHERE organization_id = $1
ORDER BY created_at DESC;

-- name: GetIntegrationKeyByID :one
SELECT * FROM integration_keys WHERE id = $1;

-- name: GetActiveShopKeyByHash :one
SELECT * FROM integration_keys
WHERE key_hash = $1 AND source = 'shop' AND revoked_at IS NULL;

-- name: TouchIntegrationKey :exec
UPDATE integration_keys SET last_used_at = now() WHERE id = $1;

-- name: RevokeIntegrationKey :one
UPDATE integration_keys
SET revoked_at = COALESCE(revoked_at, now())
WHERE id = $1
RETURNING *;

-- name: GetIntegrationLink :one
SELECT * FROM integration_links
WHERE organization_id = $1 AND source = $2 AND entity = $3 AND external_id = $4;

-- name: InsertIntegrationLink :one
INSERT INTO integration_links (organization_id, source, entity, external_id, local_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: DeleteIntegrationLink :exec
DELETE FROM integration_links
WHERE organization_id = $1 AND source = $2 AND entity = $3 AND external_id = $4;

-- Serialize one external id (org + entity + id) so two shop workers cannot both create it.
-- name: LockIntegration :exec
SELECT pg_advisory_xact_lock(hashtext('integration'), hashtext(sqlc.arg(lock_key)::text));

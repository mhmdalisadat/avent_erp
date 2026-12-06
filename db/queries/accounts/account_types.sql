-- name: CreateAccountCustomType :one
INSERT INTO account_custom_types (organization_id, name, base_type, nature)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetAccountCustomTypeByID :one
SELECT * FROM account_custom_types WHERE id = $1;

-- name: ListAccountCustomTypesByOrgID :many
SELECT
    t.*,
    (SELECT count(*) FROM accounts a WHERE a.custom_type_id = t.id)::bigint AS usage_count
FROM account_custom_types t
WHERE t.organization_id = $1
ORDER BY t.base_type, t.name;

-- name: UpdateAccountCustomType :one
UPDATE account_custom_types
SET name = sqlc.arg(name), base_type = sqlc.arg(base_type), nature = sqlc.arg(nature), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: CountAccountsByCustomType :one
SELECT count(*)::bigint AS count
FROM accounts
WHERE custom_type_id = $1;

-- name: DeleteAccountCustomType :execrows
DELETE FROM account_custom_types
WHERE id = $1;

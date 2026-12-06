-- name: CreateTafzili :one
INSERT INTO tafzili (organization_id, code, name, account_id)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetTafziliByID :one
SELECT * FROM tafzili WHERE id = $1;

-- name: ListTafziliByOrgID :many
SELECT * FROM tafzili
WHERE organization_id = $1
ORDER BY code;

-- name: ListTafziliByIDs :many
SELECT * FROM tafzili
WHERE organization_id = sqlc.arg(organization_id)
  AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: UpdateTafzili :one
UPDATE tafzili
SET
    name = $2,
    is_active = $3,
    code = $4,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: CountJournalLinesByTafzili :one
SELECT count(*)::bigint AS count
FROM journal_lines
WHERE tafzili_id = $1;

-- name: DeleteTafzili :execrows
DELETE FROM tafzili
WHERE id = $1;

-- (معین, تفصیلی) pairs that appear on journal lines.
-- name: ListLedgerTafziliPairsByOrg :many
SELECT DISTINCT jl.account_id, jl.tafzili_id::uuid AS tafzili_id
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
WHERE je.organization_id = $1
  AND jl.tafzili_id IS NOT NULL;

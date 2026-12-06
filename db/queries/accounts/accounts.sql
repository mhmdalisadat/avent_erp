-- name: CreateAccount :one
INSERT INTO accounts (
    organization_id, parent_id, code, name, account_type, level, is_postable, tafzili_mode, custom_type_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetAccountByID :one
SELECT * FROM accounts WHERE id = $1;

-- name: ListAccountsByIDs :many
SELECT * FROM accounts
WHERE organization_id = sqlc.arg(organization_id)
  AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ListAccountsByOrgID :many
SELECT * FROM accounts
WHERE organization_id = $1
ORDER BY code;

-- name: UpdateAccount :one
-- When a کل code changes, معین codes stored with the old کل prefix ("10001" under "100")
-- are cut down to their segment ("01") in the same statement, so they stay under the new code.
WITH old AS (
    SELECT a.id, a.code FROM accounts a WHERE a.id = sqlc.arg(id)
), ledger_codes AS (
    UPDATE accounts c
    SET code = substr(c.code, length(old.code) + 1), updated_at = now()
    FROM old
    WHERE c.parent_id = old.id
      AND c.level = 'ledger'
      AND old.code <> sqlc.arg(code)::text
      AND length(c.code) > length(old.code)
      AND left(c.code, length(old.code)) = old.code
    RETURNING c.id
)
UPDATE accounts
SET
    code = sqlc.arg(code),
    name = sqlc.arg(name),
    is_active = sqlc.arg(is_active),
    tafzili_mode = sqlc.arg(tafzili_mode),
    custom_type_id = sqlc.narg(custom_type_id),
    updated_at = now()
WHERE accounts.id = sqlc.arg(id)
RETURNING *;

-- name: CountActiveChildren :one
SELECT count(*)::bigint AS count
FROM accounts
WHERE parent_id = $1 AND is_active = TRUE;

-- name: CountChildrenByAccount :one
SELECT count(*)::bigint AS count
FROM accounts
WHERE parent_id = $1;

-- name: ListLedgerCodesByParent :many
SELECT code
FROM accounts
WHERE parent_id = $1 AND level = 'ledger';

-- name: CountJournalLinesByAccount :one
SELECT count(*)::bigint AS count
FROM journal_lines
WHERE account_id = $1;

-- name: CountTafziliLinesByAccount :one
SELECT count(*)::bigint AS count
FROM journal_lines
WHERE account_id = $1 AND tafzili_id IS NOT NULL;

-- name: CountNestedTafziliByAccount :one
SELECT count(*)::bigint AS count
FROM tafzili
WHERE account_id = $1;

-- name: DeleteAccount :execrows
DELETE FROM accounts
WHERE id = $1;

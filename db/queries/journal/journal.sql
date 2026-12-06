-- name: LockJournalEntryNo :exec
-- Serialize entry_no allocation within a transaction (org+fy advisory lock).
SELECT pg_advisory_xact_lock(
    hashtext(sqlc.arg(organization_id)::text),
    hashtext(sqlc.arg(fiscal_year_id)::text)
);

-- name: NextJournalEntryNo :one
SELECT (COALESCE(MAX(entry_no), 0) + 1)::int AS next_no
FROM journal_entries
WHERE organization_id = $1 AND fiscal_year_id = $2;

-- name: CreateJournalEntry :one
INSERT INTO journal_entries (
    organization_id,
    fiscal_year_id,
    entry_no,
    entry_date,
    description,
    status,
    created_by_user_id,
    posted_at,
    posted_by_user_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetJournalEntryByID :one
SELECT * FROM journal_entries WHERE id = $1;

-- name: ListJournalEntriesByOrgFY :many
SELECT * FROM journal_entries
WHERE organization_id = $1 AND fiscal_year_id = $2
ORDER BY entry_no DESC;

-- name: UpdateJournalEntry :one
UPDATE journal_entries
SET
    entry_date = $2,
    description = $3,
    updated_at = now()
WHERE id = $1 AND status IN ('draft', 'posted')
RETURNING *;

-- name: DeleteJournalEntry :execrows
DELETE FROM journal_entries
WHERE id = $1;

-- name: PostJournalEntry :one
UPDATE journal_entries
SET
    status = 'posted',
    posted_at = now(),
    posted_by_user_id = $2,
    updated_at = now()
WHERE id = $1 AND status = 'draft'
RETURNING *;

-- name: CreateJournalLine :one
INSERT INTO journal_lines (
    entry_id, line_no, account_id, tafzili_id, description, debit, credit
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListJournalLinesByEntryID :many
SELECT * FROM journal_lines
WHERE entry_id = $1
ORDER BY line_no;

-- name: ListJournalLinesByEntryIDs :many
SELECT * FROM journal_lines
WHERE entry_id = ANY(sqlc.slice(entry_ids))
ORDER BY entry_id, line_no;

-- name: DeleteJournalLinesByEntryID :exec
DELETE FROM journal_lines WHERE entry_id = $1;

-- Invoices that issued the given journal entries.
-- name: ListInvoiceSourcesByEntryIDs :many
SELECT id, journal_entry_id::uuid AS journal_entry_id, kind, invoice_no
FROM invoices
WHERE journal_entry_id = ANY(sqlc.arg(entry_ids)::uuid[])
UNION ALL
SELECT id, journal_entry_id::uuid, 'conversion', conversion_no
FROM stock_conversions
WHERE journal_entry_id = ANY(sqlc.arg(entry_ids)::uuid[]);

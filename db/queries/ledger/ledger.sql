-- Ledger queries: computed from posted journal lines (source of truth).

-- name: SumLedgerBeforeDate :one
SELECT
    COALESCE(SUM(jl.debit), 0)::bigint AS total_debit,
    COALESCE(SUM(jl.credit), 0)::bigint AS total_credit
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
WHERE je.organization_id = $1
  AND jl.account_id = $2
  AND je.status = 'posted'
  AND je.entry_date < $3;

-- name: SumLedgerOpeningsByOrg :many
SELECT
    jl.account_id,
    COALESCE(SUM(jl.debit), 0)::bigint AS total_debit,
    COALESCE(SUM(jl.credit), 0)::bigint AS total_credit
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
WHERE je.organization_id = $1
  AND je.status = 'posted'
  AND je.entry_date < $2
GROUP BY jl.account_id;

-- name: SumLedgerPeriodByOrgFY :many
SELECT
    jl.account_id,
    COALESCE(SUM(jl.debit), 0)::bigint AS total_debit,
    COALESCE(SUM(jl.credit), 0)::bigint AS total_credit
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
WHERE je.organization_id = $1
  AND je.fiscal_year_id = $2
  AND je.status = 'posted'
GROUP BY jl.account_id;

-- name: SumLedgerPairBeforeDate :one
-- One معین narrowed to one تفصیلی (NULL = lines without تفصیلی).
SELECT
    COALESCE(SUM(jl.debit), 0)::bigint AS total_debit,
    COALESCE(SUM(jl.credit), 0)::bigint AS total_credit
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
WHERE je.organization_id = sqlc.arg(organization_id)
  AND jl.account_id = sqlc.arg(account_id)
  AND jl.tafzili_id IS NOT DISTINCT FROM sqlc.narg(tafzili_id)::uuid
  AND je.status = 'posted'
  AND je.entry_date < sqlc.arg(entry_date);

-- name: ListLedgerPairMovements :many
SELECT
    jl.id AS line_id,
    jl.entry_id,
    je.entry_no,
    je.entry_date,
    je.description AS entry_description,
    je.status AS entry_status,
    jl.line_no,
    jl.description AS line_description,
    jl.debit,
    jl.credit,
    jl.tafzili_id,
    t.code AS tafzili_code,
    t.name AS tafzili_name
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
LEFT JOIN tafzili t ON t.id = jl.tafzili_id
WHERE je.organization_id = sqlc.arg(organization_id)
  AND jl.account_id = sqlc.arg(account_id)
  AND jl.tafzili_id IS NOT DISTINCT FROM sqlc.narg(tafzili_id)::uuid
  AND je.fiscal_year_id = sqlc.arg(fiscal_year_id)
  AND je.entry_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
  AND je.status = 'posted'
ORDER BY je.entry_date, je.entry_no, jl.line_no;

-- name: SumTafziliBeforeDate :one
SELECT
    COALESCE(SUM(jl.debit), 0)::bigint AS total_debit,
    COALESCE(SUM(jl.credit), 0)::bigint AS total_credit
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
WHERE je.organization_id = $1
  AND jl.tafzili_id = $2
  AND je.status = 'posted'
  AND je.entry_date < $3;

-- name: ListTafziliMovements :many
-- Every posted line of one تفصیلی/شناور in a fiscal year, whatever معین it was posted on.
SELECT
    jl.id AS line_id,
    jl.entry_id,
    je.entry_no,
    je.entry_date,
    je.description AS entry_description,
    je.status AS entry_status,
    jl.line_no,
    jl.description AS line_description,
    jl.debit,
    jl.credit,
    jl.account_id,
    a.code AS account_code,
    a.name AS account_name,
    g.code AS group_code,
    g.name AS group_name
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
JOIN accounts a ON a.id = jl.account_id
LEFT JOIN accounts g ON g.id = a.parent_id
WHERE je.organization_id = sqlc.arg(organization_id)
  AND jl.tafzili_id = sqlc.arg(tafzili_id)
  AND je.fiscal_year_id = sqlc.arg(fiscal_year_id)
  AND je.entry_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
  AND je.status = 'posted'
ORDER BY je.entry_date, je.entry_no, jl.line_no;

-- name: ListLedgerMovements :many
SELECT
    jl.id AS line_id,
    jl.entry_id,
    je.entry_no,
    je.entry_date,
    je.description AS entry_description,
    je.status AS entry_status,
    jl.line_no,
    jl.description AS line_description,
    jl.debit,
    jl.credit,
    jl.tafzili_id,
    t.code AS tafzili_code,
    t.name AS tafzili_name
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
LEFT JOIN tafzili t ON t.id = jl.tafzili_id
WHERE je.organization_id = sqlc.arg(organization_id)
  AND jl.account_id = sqlc.arg(account_id)
  AND je.fiscal_year_id = sqlc.arg(fiscal_year_id)
  AND je.entry_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
  AND je.status = 'posted'
ORDER BY je.entry_date, je.entry_no, jl.line_no;

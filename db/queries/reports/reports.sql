-- Phase 5 financial reports: computed from posted journal (source of truth).

-- name: ListJournalBookLines :many
SELECT
    je.id AS entry_id,
    je.entry_no,
    je.entry_date,
    je.description AS entry_description,
    je.status AS entry_status,
    jl.id AS line_id,
    jl.line_no,
    jl.account_id,
    a.code AS account_code,
    a.name AS account_name,
    a.account_type,
    jl.description AS line_description,
    jl.debit,
    jl.credit,
    jl.tafzili_id,
    t.code AS tafzili_code,
    t.name AS tafzili_name
FROM journal_entries je
JOIN journal_lines jl ON jl.entry_id = je.id
JOIN accounts a ON a.id = jl.account_id
LEFT JOIN tafzili t ON t.id = jl.tafzili_id
WHERE je.organization_id = $1
  AND je.fiscal_year_id = $2
  AND je.status = 'posted'
ORDER BY je.entry_date, je.entry_no, jl.line_no;

-- name: SumTrialBalanceLines :many
-- Per (معین, تفصیلی): opening = everything before from_date (prior years included),
-- period = from_date..to_date.
SELECT
    jl.account_id,
    jl.tafzili_id,
    COALESCE(SUM(jl.debit) FILTER (WHERE je.entry_date < sqlc.arg(from_date)), 0)::bigint AS opening_debit,
    COALESCE(SUM(jl.credit) FILTER (WHERE je.entry_date < sqlc.arg(from_date)), 0)::bigint AS opening_credit,
    COALESCE(SUM(jl.debit) FILTER (WHERE je.entry_date >= sqlc.arg(from_date)), 0)::bigint AS period_debit,
    COALESCE(SUM(jl.credit) FILTER (WHERE je.entry_date >= sqlc.arg(from_date)), 0)::bigint AS period_credit
FROM journal_lines jl
JOIN journal_entries je ON je.id = jl.entry_id
WHERE je.organization_id = sqlc.arg(organization_id)
  AND je.status = 'posted'
  AND je.entry_date <= sqlc.arg(to_date)
GROUP BY jl.account_id, jl.tafzili_id;

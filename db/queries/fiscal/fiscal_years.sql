-- name: CreateFiscalYear :one
INSERT INTO fiscal_years (organization_id, name, start_date, end_date, status)
VALUES ($1, $2, $3, $4, 'draft')
RETURNING *;

-- name: GetFiscalYearByID :one
SELECT * FROM fiscal_years WHERE id = $1;

-- name: ListFiscalYearsByOrgID :many
SELECT * FROM fiscal_years
WHERE organization_id = $1
ORDER BY start_date DESC;

-- name: OpenFiscalYear :one
UPDATE fiscal_years
SET status = 'open', updated_at = now()
WHERE id = $1 AND status IN ('draft', 'closed')
RETURNING *;

-- name: CloseFiscalYear :one
UPDATE fiscal_years
SET status = 'closed', updated_at = now()
WHERE id = $1 AND status = 'open'
RETURNING *;

-- name: UpdateFiscalYear :one
UPDATE fiscal_years
SET name = $2,
    start_date = $3,
    end_date = $4,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- Overlapping inclusive ranges: existing.start <= new.end AND existing.end >= new.start.
-- Pass exclude_id = '00000000-0000-0000-0000-000000000000' when creating.
-- name: CountOverlappingFiscalYears :one
SELECT COUNT(*)::bigint
FROM fiscal_years
WHERE organization_id = sqlc.arg(organization_id)
  AND id <> sqlc.arg(exclude_id)
  AND start_date <= sqlc.arg(range_end)
  AND end_date >= sqlc.arg(range_start);

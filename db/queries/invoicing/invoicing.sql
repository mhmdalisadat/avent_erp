-- name: GetInvoiceSettings :one
SELECT * FROM invoice_settings WHERE organization_id = $1;

-- name: UpsertInvoiceSettings :one
INSERT INTO invoice_settings (
    organization_id,
    product_account_id,
    customer_account_id,
    customer_code_prefix,
    supplier_account_id,
    supplier_code_prefix,
    sales_account_id,
    cogs_enabled,
    cogs_account_id,
    allow_negative_stock,
    costing_method,
    tax_rate_bp,
    sales_tax_account_id,
    purchase_tax_account_id,
    sales_discount_account_id,
    units_count
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
ON CONFLICT (organization_id) DO UPDATE SET
    product_account_id = EXCLUDED.product_account_id,
    customer_account_id = EXCLUDED.customer_account_id,
    customer_code_prefix = EXCLUDED.customer_code_prefix,
    supplier_account_id = EXCLUDED.supplier_account_id,
    supplier_code_prefix = EXCLUDED.supplier_code_prefix,
    sales_account_id = EXCLUDED.sales_account_id,
    cogs_enabled = EXCLUDED.cogs_enabled,
    cogs_account_id = EXCLUDED.cogs_account_id,
    allow_negative_stock = EXCLUDED.allow_negative_stock,
    costing_method = EXCLUDED.costing_method,
    tax_rate_bp = EXCLUDED.tax_rate_bp,
    sales_tax_account_id = EXCLUDED.sales_tax_account_id,
    purchase_tax_account_id = EXCLUDED.purchase_tax_account_id,
    sales_discount_account_id = EXCLUDED.sales_discount_account_id,
    units_count = EXCLUDED.units_count,
    updated_at = now()
RETURNING *;

-- name: LockInvoicing :exec
-- Serialize invoice numbering and stock checks of one organization within a transaction.
SELECT pg_advisory_xact_lock(hashtext('invoicing'), hashtext(sqlc.arg(organization_id)::text));

-- name: NextInvoiceNo :one
SELECT (COALESCE(MAX(invoice_no), 0) + 1)::int AS next_no
FROM invoices
WHERE organization_id = $1 AND fiscal_year_id = $2 AND kind = $3;

-- name: CreateInvoice :one
INSERT INTO invoices (
    organization_id,
    fiscal_year_id,
    kind,
    invoice_no,
    invoice_date,
    party_account_id,
    party_tafzili_id,
    description,
    subtotal_amount,
    discount_kind,
    discount_value,
    discount_amount,
    tax_rate_bp,
    tax_amount,
    total_amount,
    created_by_user_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
RETURNING *;

-- name: UpdateInvoice :one
UPDATE invoices
SET
    invoice_date = $2,
    party_account_id = $3,
    party_tafzili_id = $4,
    description = $5,
    subtotal_amount = $6,
    discount_kind = $7,
    discount_value = $8,
    discount_amount = $9,
    tax_rate_bp = $10,
    tax_amount = $11,
    total_amount = $12,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetInvoiceJournalEntry :exec
UPDATE invoices SET journal_entry_id = $2 WHERE id = $1;

-- name: GetInvoiceByID :one
SELECT * FROM invoices WHERE id = $1;

-- name: ListInvoicesByOrgFYKind :many
SELECT i.*, je.entry_no AS journal_entry_no
FROM invoices i
LEFT JOIN journal_entries je ON je.id = i.journal_entry_id
WHERE i.organization_id = $1 AND i.fiscal_year_id = $2 AND i.kind = $3
ORDER BY i.invoice_no DESC;

-- name: DeleteInvoice :execrows
DELETE FROM invoices WHERE id = $1;

-- name: CreateInvoiceLine :one
INSERT INTO invoice_lines (
    invoice_id,
    line_no,
    product_id,
    qty_milli,
    unit_price,
    gross_amount,
    discount_kind,
    discount_value,
    discount_amount,
    invoice_discount_share,
    amount,
    description,
    qty2_milli
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: SetInvoiceLineCost :exec
UPDATE invoice_lines SET cost_amount = $2 WHERE id = $1;

-- name: DeleteInvoiceLinesByInvoiceID :exec
DELETE FROM invoice_lines WHERE invoice_id = $1;

-- name: ListInvoiceLinesByInvoiceIDs :many
SELECT * FROM invoice_lines
WHERE invoice_id = ANY(sqlc.arg(invoice_ids)::uuid[])
ORDER BY invoice_id, line_no;

-- Invoice lines as stock movements; merged with conversion lines into kardex order in Go.
-- name: ListInvoiceMovements :many
SELECT
    l.id AS line_id,
    l.invoice_id,
    l.line_no,
    l.product_id,
    l.qty_milli,
    l.qty2_milli,
    l.amount,
    i.kind,
    i.invoice_no,
    i.invoice_date,
    i.party_tafzili_id,
    i.created_at
FROM invoice_lines l
JOIN invoices i ON i.id = l.invoice_id
JOIN products p ON p.id = l.product_id
WHERE i.organization_id = $1
  AND NOT p.is_service;

-- name: ListConversionMovements :many
SELECT
    l.id AS line_id,
    l.conversion_id,
    l.line_no,
    l.direction,
    l.product_id,
    l.qty_milli,
    l.qty2_milli,
    c.conversion_no,
    c.conversion_date,
    c.created_at
FROM stock_conversion_lines l
JOIN stock_conversions c ON c.id = l.conversion_id
WHERE c.organization_id = $1;

-- name: ListProductsByOrg :many
SELECT * FROM products WHERE organization_id = $1 ORDER BY code;

-- name: ListProductsByIDs :many
SELECT * FROM products WHERE organization_id = $1 AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: GetProductByID :one
SELECT * FROM products WHERE id = $1;

-- name: CreateProduct :one
INSERT INTO products (
    organization_id, code, name, unit_id, unit2_id, unit2_ratio_milli, group_name,
    account_id, tafzili_id, description, is_active, is_service
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: UpdateProduct :one
UPDATE products
SET
    code = $2,
    name = $3,
    unit_id = $4,
    unit2_id = $5,
    unit2_ratio_milli = $6,
    group_name = $7,
    account_id = $8,
    tafzili_id = $9,
    description = $10,
    is_active = $11,
    is_service = $12,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteProduct :execrows
DELETE FROM products WHERE id = $1;

-- name: ProductHasLines :one
SELECT (
    EXISTS (SELECT 1 FROM invoice_lines il WHERE il.product_id = sqlc.arg(product_id)::uuid)
    OR EXISTS (SELECT 1 FROM stock_conversion_lines cl WHERE cl.product_id = sqlc.arg(product_id)::uuid)
)::bool AS used;

-- name: ListUsedProductIDs :many
SELECT l.product_id
FROM invoice_lines l
JOIN invoices i ON i.id = l.invoice_id
WHERE i.organization_id = sqlc.arg(organization_id)::uuid
UNION
SELECT cl.product_id
FROM stock_conversion_lines cl
JOIN stock_conversions c ON c.id = cl.conversion_id
WHERE c.organization_id = sqlc.arg(organization_id)::uuid;

-- ——— Units ———

-- name: ListUnitsByOrg :many
SELECT * FROM units WHERE organization_id = $1 ORDER BY created_at, name;

-- name: SeedUnits :exec
INSERT INTO units (organization_id, name)
SELECT sqlc.arg(organization_id)::uuid, unnest(sqlc.arg(names)::text[])
ON CONFLICT (organization_id, name) DO NOTHING;

-- name: GetUnitByID :one
SELECT * FROM units WHERE id = $1;

-- name: CreateUnit :one
INSERT INTO units (organization_id, name) VALUES ($1, $2) RETURNING *;

-- name: RenameUnit :one
UPDATE units SET name = $2 WHERE id = $1 RETURNING *;

-- name: DeleteUnit :execrows
DELETE FROM units WHERE id = $1;

-- name: UnitInUse :one
SELECT EXISTS (
    SELECT 1 FROM products WHERE unit_id = sqlc.arg(unit_id)::uuid OR unit2_id = sqlc.arg(unit_id)::uuid
) AS used;

-- ——— Stock conversions ———

-- name: NextConversionNo :one
SELECT (COALESCE(MAX(conversion_no), 0) + 1)::int AS next_no
FROM stock_conversions
WHERE organization_id = $1 AND fiscal_year_id = $2;

-- name: CreateConversion :one
INSERT INTO stock_conversions (organization_id, fiscal_year_id, conversion_no, conversion_date, description, created_by_user_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateConversion :one
UPDATE stock_conversions
SET conversion_date = $2, description = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetConversionJournalEntry :exec
UPDATE stock_conversions SET journal_entry_id = $2 WHERE id = $1;

-- name: GetConversionByID :one
SELECT * FROM stock_conversions WHERE id = $1;

-- name: ListConversionsByOrgFY :many
SELECT c.*, je.entry_no AS journal_entry_no
FROM stock_conversions c
LEFT JOIN journal_entries je ON je.id = c.journal_entry_id
WHERE c.organization_id = $1 AND c.fiscal_year_id = $2
ORDER BY c.conversion_no DESC;

-- name: DeleteConversion :execrows
DELETE FROM stock_conversions WHERE id = $1;

-- name: CreateConversionLine :one
INSERT INTO stock_conversion_lines (conversion_id, direction, line_no, product_id, qty_milli, qty2_milli, description)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: SetConversionLineCost :exec
UPDATE stock_conversion_lines SET cost_amount = $2 WHERE id = $1;

-- name: DeleteConversionLines :exec
DELETE FROM stock_conversion_lines WHERE conversion_id = $1;

-- name: ListConversionLinesByIDs :many
SELECT * FROM stock_conversion_lines
WHERE conversion_id = ANY(sqlc.arg(conversion_ids)::uuid[])
ORDER BY conversion_id, direction DESC, line_no;

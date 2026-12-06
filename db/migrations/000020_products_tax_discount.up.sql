-- Warehouse products get their own catalog (code, name, unit) and are linked to the chart of
-- accounts by an inventory معین and an optional تفصیلی. Invoices gain discounts and tax, and the
-- settings choose the costing method (FIFO, LIFO or moving average).

CREATE TABLE products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    unit TEXT NOT NULL DEFAULT 'عدد',
    -- account_id is the inventory معین; NULL falls back to invoice_settings.product_account_id.
    account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    tafzili_id UUID REFERENCES tafzili(id) ON DELETE SET NULL,
    description TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT products_code_not_empty CHECK (length(trim(code)) > 0),
    CONSTRAINT products_name_not_empty CHECK (length(trim(name)) > 0),
    CONSTRAINT products_unit_not_empty CHECK (length(trim(unit)) > 0),
    CONSTRAINT products_org_code_unique UNIQUE (organization_id, code)
);

CREATE INDEX products_tafzili_idx ON products (tafzili_id);

-- Former product تفصیلی become products: those used on invoices, those nested under the
-- product معین, and floating ones matching a non-empty product prefix.
WITH src AS (
    SELECT DISTINCT t.id, t.organization_id, t.code, t.name, t.is_active, t.account_id
    FROM tafzili t
    WHERE t.id IN (SELECT product_tafzili_id FROM invoice_lines)
       OR EXISTS (
            SELECT 1
            FROM invoice_settings s
            JOIN accounts a ON a.id = s.product_account_id
            WHERE s.organization_id = t.organization_id
              AND (
                    (a.tafzili_mode = 'nested' AND t.account_id = a.id)
                 OR (a.tafzili_mode = 'floating' AND t.account_id IS NULL
                     AND s.product_code_prefix <> '' AND t.code LIKE s.product_code_prefix || '%')
              )
       )
),
numbered AS (
    SELECT src.*, row_number() OVER (PARTITION BY organization_id, code ORDER BY id) AS rn
    FROM src
)
INSERT INTO products (organization_id, code, name, account_id, tafzili_id, is_active)
SELECT
    n.organization_id,
    CASE WHEN n.rn = 1 THEN n.code ELSE n.code || '-' || n.rn END,
    n.name,
    COALESCE(n.account_id, (SELECT s.product_account_id FROM invoice_settings s WHERE s.organization_id = n.organization_id)),
    n.id,
    n.is_active
FROM numbered n;

ALTER TABLE invoice_settings
    DROP COLUMN product_code_prefix,
    ADD COLUMN costing_method TEXT NOT NULL DEFAULT 'average'
        CHECK (costing_method IN ('fifo', 'lifo', 'average')),
    -- tax_rate_bp is the default VAT rate in hundredths of a percent (900 = 9%).
    ADD COLUMN tax_rate_bp INT NOT NULL DEFAULT 0 CHECK (tax_rate_bp BETWEEN 0 AND 10000),
    ADD COLUMN sales_tax_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    ADD COLUMN purchase_tax_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    -- When set, sales are credited gross and discounts debited here; otherwise sales post net.
    ADD COLUMN sales_discount_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL;

-- discount_value is rials for kind 'amount' and hundredths of a percent for kind 'percent'.
ALTER TABLE invoices
    ADD COLUMN subtotal_amount BIGINT NOT NULL DEFAULT 0 CHECK (subtotal_amount >= 0),
    ADD COLUMN discount_kind TEXT NOT NULL DEFAULT 'amount' CHECK (discount_kind IN ('amount', 'percent')),
    ADD COLUMN discount_value BIGINT NOT NULL DEFAULT 0 CHECK (discount_value >= 0),
    ADD COLUMN discount_amount BIGINT NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    ADD COLUMN tax_rate_bp INT NOT NULL DEFAULT 0 CHECK (tax_rate_bp BETWEEN 0 AND 10000),
    ADD COLUMN tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (tax_amount >= 0);

UPDATE invoices SET subtotal_amount = total_amount;

-- amount stays the line's net (gross − own discount − share of the invoice discount), before tax.
ALTER TABLE invoice_lines
    ADD COLUMN product_id UUID REFERENCES products(id) ON DELETE RESTRICT,
    ADD COLUMN gross_amount BIGINT NOT NULL DEFAULT 0 CHECK (gross_amount >= 0),
    ADD COLUMN discount_kind TEXT NOT NULL DEFAULT 'amount' CHECK (discount_kind IN ('amount', 'percent')),
    ADD COLUMN discount_value BIGINT NOT NULL DEFAULT 0 CHECK (discount_value >= 0),
    ADD COLUMN discount_amount BIGINT NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    ADD COLUMN invoice_discount_share BIGINT NOT NULL DEFAULT 0 CHECK (invoice_discount_share >= 0);

UPDATE invoice_lines l
SET product_id = p.id, gross_amount = l.amount
FROM invoices i, products p
WHERE i.id = l.invoice_id
  AND p.organization_id = i.organization_id
  AND p.tafzili_id = l.product_tafzili_id;

ALTER TABLE invoice_lines ALTER COLUMN product_id SET NOT NULL;
DROP INDEX invoice_lines_product_idx;
ALTER TABLE invoice_lines DROP COLUMN product_tafzili_id;
CREATE INDEX invoice_lines_product_idx ON invoice_lines (product_id);

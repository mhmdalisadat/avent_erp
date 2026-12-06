-- Units of measure are defined per organization and products pick a main unit and, when the
-- settings use two units, an optional second unit (e.g. counted in عدد and weighed in گرم).
-- Stock conversions turn some products into others (one 10 g pellet into two 5 g pellets).

CREATE TABLE units (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT units_name_not_empty CHECK (length(trim(name)) > 0),
    CONSTRAINT units_org_name_unique UNIQUE (organization_id, name)
);

INSERT INTO units (organization_id, name)
SELECT DISTINCT organization_id, unit FROM products;

INSERT INTO units (organization_id, name)
SELECT o.id, d.name
FROM organizations o
CROSS JOIN (VALUES ('عدد'), ('گرم'), ('کیلوگرم'), ('متر'), ('لیتر'), ('بسته'), ('کارتن')) AS d(name)
ON CONFLICT (organization_id, name) DO NOTHING;

-- unit2_ratio_milli is the default amount of the second unit in one main unit, in thousandths
-- (5 g per pellet is 5000); 0 means it is entered on every line.
ALTER TABLE products
    ADD COLUMN unit_id UUID REFERENCES units(id) ON DELETE RESTRICT,
    ADD COLUMN unit2_id UUID REFERENCES units(id) ON DELETE RESTRICT,
    ADD COLUMN unit2_ratio_milli BIGINT NOT NULL DEFAULT 0 CHECK (unit2_ratio_milli >= 0),
    ADD COLUMN group_name TEXT NOT NULL DEFAULT '';

UPDATE products p
SET unit_id = u.id
FROM units u
WHERE u.organization_id = p.organization_id AND u.name = p.unit;

ALTER TABLE products
    ALTER COLUMN unit_id SET NOT NULL,
    DROP COLUMN unit,
    ADD CONSTRAINT products_unit2_differs CHECK (unit2_id IS NULL OR unit2_id <> unit_id),
    ADD CONSTRAINT products_unit2_ratio CHECK (unit2_id IS NOT NULL OR unit2_ratio_milli = 0);

ALTER TABLE invoice_settings
    ADD COLUMN units_count INT NOT NULL DEFAULT 1 CHECK (units_count IN (1, 2));

-- qty2_milli is the line's amount in the product's second unit (0 when it has none).
ALTER TABLE invoice_lines
    ADD COLUMN qty2_milli BIGINT NOT NULL DEFAULT 0 CHECK (qty2_milli >= 0);

CREATE TABLE stock_conversions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE RESTRICT,
    conversion_no INT NOT NULL,
    conversion_date DATE NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    journal_entry_id UUID UNIQUE REFERENCES journal_entries(id) ON DELETE RESTRICT,
    created_by_user_id UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT stock_conversions_org_fy_no_unique UNIQUE (organization_id, fiscal_year_id, conversion_no)
);

CREATE INDEX stock_conversions_org_fy_idx ON stock_conversions (organization_id, fiscal_year_id);

-- direction 'out' lines are consumed, 'in' lines produced; cost_amount is the cost moved by the line.
CREATE TABLE stock_conversion_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversion_id UUID NOT NULL REFERENCES stock_conversions(id) ON DELETE CASCADE,
    direction TEXT NOT NULL CHECK (direction IN ('in', 'out')),
    line_no INT NOT NULL,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    qty_milli BIGINT NOT NULL CHECK (qty_milli > 0),
    qty2_milli BIGINT NOT NULL DEFAULT 0 CHECK (qty2_milli >= 0),
    cost_amount BIGINT NOT NULL DEFAULT 0 CHECK (cost_amount >= 0),
    description TEXT NOT NULL DEFAULT '',
    CONSTRAINT stock_conversion_lines_unique UNIQUE (conversion_id, direction, line_no)
);

CREATE INDEX stock_conversion_lines_product_idx ON stock_conversion_lines (product_id);

-- Conversions are removed; their journal entries stay as ordinary entries.
DROP TABLE stock_conversion_lines;
DROP TABLE stock_conversions;

ALTER TABLE invoice_lines DROP COLUMN qty2_milli;
ALTER TABLE invoice_settings DROP COLUMN units_count;

ALTER TABLE products ADD COLUMN unit TEXT NOT NULL DEFAULT 'عدد';
UPDATE products p SET unit = u.name FROM units u WHERE u.id = p.unit_id;
ALTER TABLE products
    DROP CONSTRAINT products_unit2_differs,
    DROP CONSTRAINT products_unit2_ratio,
    DROP COLUMN unit_id,
    DROP COLUMN unit2_id,
    DROP COLUMN unit2_ratio_milli,
    DROP COLUMN group_name,
    ADD CONSTRAINT products_unit_not_empty CHECK (length(trim(unit)) > 0);

DROP TABLE units;

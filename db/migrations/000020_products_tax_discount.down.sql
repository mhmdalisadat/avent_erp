-- Lines of products without a linked تفصیلی cannot go back to تفصیلی-based lines; their
-- invoices are removed (their journal entries stay as ordinary entries).
ALTER TABLE invoice_lines ADD COLUMN product_tafzili_id UUID REFERENCES tafzili(id) ON DELETE RESTRICT;

UPDATE invoice_lines l
SET product_tafzili_id = p.tafzili_id
FROM products p
WHERE p.id = l.product_id;

DELETE FROM invoices
WHERE id IN (SELECT invoice_id FROM invoice_lines WHERE product_tafzili_id IS NULL);

UPDATE invoice_lines SET amount = gross_amount WHERE gross_amount > 0;

ALTER TABLE invoice_lines ALTER COLUMN product_tafzili_id SET NOT NULL;
DROP INDEX invoice_lines_product_idx;
ALTER TABLE invoice_lines
    DROP COLUMN product_id,
    DROP COLUMN gross_amount,
    DROP COLUMN discount_kind,
    DROP COLUMN discount_value,
    DROP COLUMN discount_amount,
    DROP COLUMN invoice_discount_share;
CREATE INDEX invoice_lines_product_idx ON invoice_lines (product_tafzili_id);

UPDATE invoices SET total_amount = subtotal_amount WHERE subtotal_amount > 0;
ALTER TABLE invoices
    DROP COLUMN subtotal_amount,
    DROP COLUMN discount_kind,
    DROP COLUMN discount_value,
    DROP COLUMN discount_amount,
    DROP COLUMN tax_rate_bp,
    DROP COLUMN tax_amount;

ALTER TABLE invoice_settings
    ADD COLUMN product_code_prefix TEXT NOT NULL DEFAULT '',
    DROP COLUMN costing_method,
    DROP COLUMN tax_rate_bp,
    DROP COLUMN sales_tax_account_id,
    DROP COLUMN purchase_tax_account_id,
    DROP COLUMN sales_discount_account_id;

DROP TABLE products;

-- Service goods (shipping, fees, …) are invoiced like products but never move stock:
-- no kardex, no negative-stock check, and no cost of goods sold.

ALTER TABLE products
    ADD COLUMN is_service BOOLEAN NOT NULL DEFAULT FALSE;

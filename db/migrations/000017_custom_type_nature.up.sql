-- Normal balance side of a custom account type, chosen independently of its report group
-- (e.g. «استهلاک انباشته»: group asset, nature credit). 'none' = either side.

ALTER TABLE account_custom_types ADD COLUMN nature TEXT;

UPDATE account_custom_types
SET nature = CASE
    WHEN base_type IN ('asset', 'expense') THEN 'debit'
    WHEN base_type IN ('liability', 'equity', 'revenue') THEN 'credit'
    ELSE 'none'
END;

ALTER TABLE account_custom_types
    ALTER COLUMN nature SET NOT NULL,
    ADD CONSTRAINT account_custom_types_nature_check CHECK (nature IN ('debit', 'credit', 'none'));

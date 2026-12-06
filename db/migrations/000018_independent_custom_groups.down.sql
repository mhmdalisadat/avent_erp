-- Fails while any account or custom type still uses 'custom'.
ALTER TABLE account_custom_types ALTER COLUMN base_type DROP DEFAULT;
ALTER TABLE account_custom_types DROP CONSTRAINT IF EXISTS account_custom_types_base_type_check;
ALTER TABLE account_custom_types ADD CONSTRAINT account_custom_types_base_type_check
    CHECK (base_type IN ('asset', 'liability', 'equity', 'revenue', 'expense', 'memorandum'));

ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_custom_needs_group;
ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_account_type_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_account_type_check
    CHECK (account_type IN ('asset', 'liability', 'equity', 'revenue', 'expense', 'memorandum'));

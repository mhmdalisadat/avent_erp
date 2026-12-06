-- Organization-defined groups that stand beside the six standard groups (e.g. «واریزی‌های نامشخص»).
-- Their accounts use account_type 'custom' and must name their group through custom_type_id;
-- the custom type itself carries base_type 'custom'.

ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_account_type_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_account_type_check
    CHECK (account_type IN ('asset', 'liability', 'equity', 'revenue', 'expense', 'memorandum', 'custom'));
ALTER TABLE accounts ADD CONSTRAINT accounts_custom_needs_group
    CHECK (account_type <> 'custom' OR custom_type_id IS NOT NULL);

ALTER TABLE account_custom_types DROP CONSTRAINT IF EXISTS account_custom_types_base_type_check;
ALTER TABLE account_custom_types ADD CONSTRAINT account_custom_types_base_type_check
    CHECK (base_type IN ('asset', 'liability', 'equity', 'revenue', 'expense', 'memorandum', 'custom'));
ALTER TABLE account_custom_types ALTER COLUMN base_type SET DEFAULT 'custom';

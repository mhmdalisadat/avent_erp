DROP INDEX IF EXISTS accounts_custom_type_id_idx;
ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_custom_type_fk;
ALTER TABLE accounts DROP COLUMN IF EXISTS custom_type_id;
DROP TABLE IF EXISTS account_custom_types;

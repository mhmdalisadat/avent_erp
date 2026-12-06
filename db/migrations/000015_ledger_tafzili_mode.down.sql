DROP INDEX IF EXISTS tafzili_account_code_unique;
DROP INDEX IF EXISTS tafzili_org_floating_code_unique;

ALTER TABLE tafzili DROP COLUMN account_id;

CREATE UNIQUE INDEX tafzili_org_code_unique ON tafzili (organization_id, code);

ALTER TABLE accounts DROP COLUMN tafzili_mode;

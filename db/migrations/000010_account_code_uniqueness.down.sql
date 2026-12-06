DROP INDEX IF EXISTS accounts_parent_detail_code_unique;
DROP INDEX IF EXISTS accounts_org_group_code_unique;

ALTER TABLE accounts
    ADD CONSTRAINT accounts_org_code_unique UNIQUE (organization_id, code);

-- Codes are unique only where it matters:
--   کل (group): unique per organization
--   معین (ledger): not unique
--   تفصیلی (detail): unique under the same معین (parent)

ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_org_code_unique;

CREATE UNIQUE INDEX accounts_org_group_code_unique
    ON accounts (organization_id, code)
    WHERE level = 'group';

CREATE UNIQUE INDEX accounts_parent_detail_code_unique
    ON accounts (parent_id, code)
    WHERE level = 'detail';

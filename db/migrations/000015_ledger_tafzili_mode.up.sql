-- Each معین chooses how تفصیلی attach to it:
--   floating: any تفصیلی from the shared catalog (tafzili.account_id IS NULL)
--   nested:   only تفصیلی defined under this معین (tafzili.account_id = that معین)

ALTER TABLE accounts ADD COLUMN tafzili_mode TEXT NOT NULL DEFAULT 'floating'
    CHECK (tafzili_mode IN ('floating', 'nested'));

ALTER TABLE tafzili ADD COLUMN account_id UUID REFERENCES accounts(id) ON DELETE RESTRICT;

DROP INDEX IF EXISTS tafzili_org_code_unique;

CREATE UNIQUE INDEX tafzili_org_floating_code_unique
    ON tafzili (organization_id, code)
    WHERE account_id IS NULL;

CREATE UNIQUE INDEX tafzili_account_code_unique
    ON tafzili (account_id, code)
    WHERE account_id IS NOT NULL;

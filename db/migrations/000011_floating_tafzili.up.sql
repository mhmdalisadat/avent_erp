-- Floating تفصیلی: independent catalog; journal posts to معین + optional tafzili.

CREATE TABLE tafzili (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tafzili_name_not_empty CHECK (length(trim(name)) > 0),
    CONSTRAINT tafzili_code_not_empty CHECK (length(trim(code)) > 0)
);

CREATE UNIQUE INDEX tafzili_org_code_unique ON tafzili (organization_id, code);
CREATE INDEX tafzili_org_id_idx ON tafzili (organization_id);

INSERT INTO tafzili (id, organization_id, code, name, is_active, created_at, updated_at)
SELECT
    a.id,
    a.organization_id,
    CASE
        WHEN EXISTS (
            SELECT 1 FROM accounts b
            WHERE b.organization_id = a.organization_id
              AND b.level = 'detail'
              AND b.code = a.code
              AND b.id < a.id
        ) THEN a.code || '-' || left(replace(a.id::text, '-', ''), 8)
        ELSE a.code
    END,
    a.name,
    a.is_active,
    a.created_at,
    a.updated_at
FROM accounts a
WHERE a.level = 'detail';

ALTER TABLE journal_lines
    ADD COLUMN tafzili_id UUID REFERENCES tafzili(id) ON DELETE RESTRICT;

UPDATE journal_lines jl
SET tafzili_id = jl.account_id
FROM accounts a
WHERE a.id = jl.account_id AND a.level = 'detail';

UPDATE journal_lines jl
SET account_id = a.parent_id
FROM accounts a
WHERE a.id = jl.account_id
  AND a.level = 'detail'
  AND a.parent_id IS NOT NULL;

CREATE INDEX journal_lines_tafzili_id_idx ON journal_lines (tafzili_id);

ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_postable_by_level;

UPDATE accounts SET is_postable = (level = 'ledger');

DELETE FROM accounts WHERE level = 'detail';

DROP INDEX IF EXISTS accounts_parent_detail_code_unique;

ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_level_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_level_check
    CHECK (level IN ('group', 'ledger'));

ALTER TABLE accounts ADD CONSTRAINT accounts_postable_by_level CHECK (
    (level = 'ledger' AND is_postable = TRUE)
    OR (level = 'group' AND is_postable = FALSE)
);

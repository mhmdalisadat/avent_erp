ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_postable_by_level;
ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_level_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_level_check
    CHECK (level IN ('group', 'ledger', 'detail'));

INSERT INTO accounts (
    id, organization_id, parent_id, code, name, account_type, level, is_postable, is_active, created_at, updated_at
)
SELECT
    t.id,
    t.organization_id,
    (
        SELECT jl.account_id
        FROM journal_lines jl
        WHERE jl.tafzili_id = t.id
        LIMIT 1
    ),
    t.code,
    t.name,
    COALESCE((
        SELECT a.account_type
        FROM journal_lines jl
        JOIN accounts a ON a.id = jl.account_id
        WHERE jl.tafzili_id = t.id
        LIMIT 1
    ), 'asset'),
    'detail',
    TRUE,
    t.is_active,
    t.created_at,
    t.updated_at
FROM tafzili t
WHERE NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = t.id);

UPDATE journal_lines
SET account_id = tafzili_id
WHERE tafzili_id IS NOT NULL;

DROP INDEX IF EXISTS journal_lines_tafzili_id_idx;
ALTER TABLE journal_lines DROP COLUMN IF EXISTS tafzili_id;

UPDATE accounts SET is_postable = (level = 'detail');

ALTER TABLE accounts ADD CONSTRAINT accounts_postable_by_level CHECK (
    (level = 'detail' AND is_postable = TRUE)
    OR (level IN ('group', 'ledger') AND is_postable = FALSE)
);

CREATE UNIQUE INDEX accounts_parent_detail_code_unique
    ON accounts (parent_id, code)
    WHERE level = 'detail';

DROP TABLE IF EXISTS tafzili;

-- معین codes are unique under the same کل. The comparison is on the segment shown
-- after the کل code, so "01" and "10001" under کل "100" are the same معین ("100 01").
-- Existing duplicates keep the oldest row; later ones get a suffix so they can be fixed or deleted.

WITH seg AS (
    SELECT
        l.id,
        l.parent_id,
        CASE
            WHEN length(l.code) > length(g.code) AND left(l.code, length(g.code)) = g.code
                THEN substr(l.code, length(g.code) + 1)
            ELSE l.code
        END AS segment,
        row_number() OVER (
            PARTITION BY l.parent_id,
                CASE
                    WHEN length(l.code) > length(g.code) AND left(l.code, length(g.code)) = g.code
                        THEN substr(l.code, length(g.code) + 1)
                    ELSE l.code
                END
            ORDER BY l.created_at, l.id
        ) AS rn
    FROM accounts l
    JOIN accounts g ON g.id = l.parent_id
    WHERE l.level = 'ledger'
)
UPDATE accounts a
SET code = a.code || '-' || left(replace(a.id::text, '-', ''), 8),
    updated_at = now()
FROM seg
WHERE seg.id = a.id AND seg.rn > 1;

CREATE UNIQUE INDEX accounts_parent_ledger_code_unique
    ON accounts (parent_id, code)
    WHERE level = 'ledger';

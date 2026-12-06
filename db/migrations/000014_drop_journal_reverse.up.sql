-- Reverse is replaced by delete. Existing reversed entries and their reversal entries
-- both become plain posted entries; they were both counted already, so balances do not change.

UPDATE journal_entries SET status = 'posted', updated_at = now() WHERE status = 'reversed';

ALTER TABLE journal_entries DROP COLUMN reverses_entry_id;
ALTER TABLE journal_entries DROP COLUMN reversed_by_entry_id;

ALTER TABLE journal_entries DROP CONSTRAINT IF EXISTS journal_entries_status_check;
ALTER TABLE journal_entries ADD CONSTRAINT journal_entries_status_check
    CHECK (status IN ('draft', 'posted'));

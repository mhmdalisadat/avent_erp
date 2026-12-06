ALTER TABLE journal_entries DROP CONSTRAINT IF EXISTS journal_entries_status_check;
ALTER TABLE journal_entries ADD CONSTRAINT journal_entries_status_check
    CHECK (status IN ('draft', 'posted', 'reversed'));

ALTER TABLE journal_entries ADD COLUMN reverses_entry_id UUID REFERENCES journal_entries(id);
ALTER TABLE journal_entries ADD COLUMN reversed_by_entry_id UUID REFERENCES journal_entries(id);

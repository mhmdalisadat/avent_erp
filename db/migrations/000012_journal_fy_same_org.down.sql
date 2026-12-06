ALTER TABLE journal_entries DROP CONSTRAINT IF EXISTS journal_entries_org_fy_fkey;
ALTER TABLE fiscal_years DROP CONSTRAINT IF EXISTS fiscal_years_org_id_unique;

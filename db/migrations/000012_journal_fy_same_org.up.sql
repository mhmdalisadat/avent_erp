-- A journal entry's fiscal year must belong to the same organization.

ALTER TABLE fiscal_years
    ADD CONSTRAINT fiscal_years_org_id_unique UNIQUE (organization_id, id);

ALTER TABLE journal_entries
    ADD CONSTRAINT journal_entries_org_fy_fkey
    FOREIGN KEY (organization_id, fiscal_year_id)
    REFERENCES fiscal_years (organization_id, id)
    ON DELETE RESTRICT;

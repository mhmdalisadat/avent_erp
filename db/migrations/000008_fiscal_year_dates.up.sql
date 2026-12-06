-- Exact duplicate date ranges per organization are not allowed.
CREATE UNIQUE INDEX fiscal_years_org_exact_dates_uidx
    ON fiscal_years (organization_id, start_date, end_date);

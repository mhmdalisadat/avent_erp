-- Sales and purchase invoices. Products, customers and suppliers are تفصیلی codes; the settings
-- row says which معین each list is read from and which معین an invoice's journal entry posts to.

CREATE TABLE invoice_settings (
    organization_id UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    product_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    product_code_prefix TEXT NOT NULL DEFAULT '',
    customer_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    customer_code_prefix TEXT NOT NULL DEFAULT '',
    supplier_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    supplier_code_prefix TEXT NOT NULL DEFAULT '',
    sales_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    cogs_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    cogs_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    allow_negative_stock BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE RESTRICT,
    kind TEXT NOT NULL CHECK (kind IN ('sale', 'purchase')),
    invoice_no INT NOT NULL,
    invoice_date DATE NOT NULL,
    party_account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    party_tafzili_id UUID NOT NULL REFERENCES tafzili(id) ON DELETE RESTRICT,
    description TEXT NOT NULL DEFAULT '',
    total_amount BIGINT NOT NULL DEFAULT 0 CHECK (total_amount >= 0),
    journal_entry_id UUID UNIQUE REFERENCES journal_entries(id) ON DELETE RESTRICT,
    created_by_user_id UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT invoices_org_fy_kind_no_unique UNIQUE (organization_id, fiscal_year_id, kind, invoice_no)
);

CREATE INDEX invoices_org_fy_kind_idx ON invoices (organization_id, fiscal_year_id, kind);

-- qty_milli is the quantity in thousandths of a unit, so 2.5 kg is stored as 2500.
-- cost_amount is the cost of goods sold posted for a sale line (0 for purchases).
CREATE TABLE invoice_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    line_no INT NOT NULL,
    product_tafzili_id UUID NOT NULL REFERENCES tafzili(id) ON DELETE RESTRICT,
    qty_milli BIGINT NOT NULL CHECK (qty_milli > 0),
    unit_price BIGINT NOT NULL CHECK (unit_price >= 0),
    amount BIGINT NOT NULL CHECK (amount >= 0),
    cost_amount BIGINT NOT NULL DEFAULT 0 CHECK (cost_amount >= 0),
    description TEXT NOT NULL DEFAULT '',
    CONSTRAINT invoice_lines_invoice_line_unique UNIQUE (invoice_id, line_no)
);

CREATE INDEX invoice_lines_product_idx ON invoice_lines (product_tafzili_id);

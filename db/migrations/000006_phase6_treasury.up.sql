CREATE TABLE treasury_instruments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('cash', 'bank')),
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    bank_name TEXT NOT NULL DEFAULT '',
    iban TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT treasury_instruments_org_code_unique UNIQUE (organization_id, code),
    CONSTRAINT treasury_instruments_org_account_unique UNIQUE (organization_id, account_id)
);

CREATE INDEX treasury_instruments_org_idx ON treasury_instruments (organization_id);

CREATE TABLE treasury_operations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE RESTRICT,
    op_type TEXT NOT NULL CHECK (op_type IN ('receipt', 'payment', 'transfer')),
    op_no INT NOT NULL,
    op_date DATE NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    amount BIGINT NOT NULL CHECK (amount > 0),
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'posted', 'void')),
    instrument_id UUID REFERENCES treasury_instruments(id) ON DELETE RESTRICT,
    counterparty_account_id UUID REFERENCES accounts(id) ON DELETE RESTRICT,
    from_instrument_id UUID REFERENCES treasury_instruments(id) ON DELETE RESTRICT,
    to_instrument_id UUID REFERENCES treasury_instruments(id) ON DELETE RESTRICT,
    journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE RESTRICT,
    created_by_user_id UUID NOT NULL REFERENCES users(id),
    posted_at TIMESTAMPTZ,
    posted_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT treasury_operations_org_fy_no_unique UNIQUE (organization_id, fiscal_year_id, op_no),
    CONSTRAINT treasury_operations_shape CHECK (
        (
            op_type IN ('receipt', 'payment')
            AND instrument_id IS NOT NULL
            AND counterparty_account_id IS NOT NULL
            AND from_instrument_id IS NULL
            AND to_instrument_id IS NULL
        ) OR (
            op_type = 'transfer'
            AND instrument_id IS NULL
            AND counterparty_account_id IS NULL
            AND from_instrument_id IS NOT NULL
            AND to_instrument_id IS NOT NULL
            AND from_instrument_id <> to_instrument_id
        )
    )
);

CREATE INDEX treasury_operations_org_fy_idx ON treasury_operations (organization_id, fiscal_year_id);
CREATE INDEX treasury_operations_journal_idx ON treasury_operations (journal_entry_id);

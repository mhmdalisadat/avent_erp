CREATE TABLE accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    parent_id UUID REFERENCES accounts(id),
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    account_type TEXT NOT NULL
        CHECK (account_type IN ('asset', 'liability', 'equity', 'revenue', 'expense')),
    level TEXT NOT NULL
        CHECK (level IN ('group', 'ledger', 'detail')),
    is_postable BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT accounts_org_code_unique UNIQUE (organization_id, code),
    CONSTRAINT accounts_postable_by_level CHECK (
        (level = 'detail' AND is_postable = TRUE)
        OR (level IN ('group', 'ledger') AND is_postable = FALSE)
    ),
    CONSTRAINT accounts_name_not_empty CHECK (length(trim(name)) > 0),
    CONSTRAINT accounts_code_not_empty CHECK (length(trim(code)) > 0)
);

CREATE INDEX accounts_org_id_idx ON accounts (organization_id);
CREATE INDEX accounts_parent_id_idx ON accounts (parent_id);

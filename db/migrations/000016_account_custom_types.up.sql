-- Organization-defined account types (e.g. «بانک», «اشخاص»). Each one sits on a base nature
-- (accounts.account_type), which reports keep using for statements and normal balance.

CREATE TABLE account_custom_types (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    base_type TEXT NOT NULL
        CHECK (base_type IN ('asset', 'liability', 'equity', 'revenue', 'expense', 'memorandum')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT account_custom_types_name_not_empty CHECK (length(trim(name)) > 0),
    CONSTRAINT account_custom_types_id_base_unique UNIQUE (id, base_type)
);

CREATE UNIQUE INDEX account_custom_types_org_name_unique ON account_custom_types (organization_id, name);

ALTER TABLE accounts ADD COLUMN custom_type_id UUID;

-- An account's nature must match its custom type's base; this also blocks changing the base of a used type.
ALTER TABLE accounts ADD CONSTRAINT accounts_custom_type_fk
    FOREIGN KEY (custom_type_id, account_type)
    REFERENCES account_custom_types (id, base_type)
    ON DELETE RESTRICT;

CREATE INDEX accounts_custom_type_id_idx ON accounts (custom_type_id);

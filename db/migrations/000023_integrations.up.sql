-- Machine keys and external-id links for shop (and later) integrations.
-- The secret is stored only as a SHA-256 hex digest. Local ids stay here, not on core tables.

CREATE TABLE integration_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    source TEXT NOT NULL CHECK (source IN ('shop')),
    name TEXT NOT NULL,
    key_prefix TEXT NOT NULL,
    key_hash TEXT NOT NULL,
    created_by_user_id UUID NOT NULL REFERENCES users(id),
    last_used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT integration_keys_name_not_empty CHECK (length(trim(name)) > 0),
    CONSTRAINT integration_keys_hash_unique UNIQUE (key_hash)
);

CREATE INDEX integration_keys_org_idx ON integration_keys (organization_id);

CREATE TABLE integration_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    source TEXT NOT NULL CHECK (source IN ('shop')),
    entity TEXT NOT NULL CHECK (entity IN ('product', 'customer', 'service', 'invoice')),
    external_id TEXT NOT NULL,
    local_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT integration_links_external_not_empty CHECK (length(trim(external_id)) > 0),
    CONSTRAINT integration_links_external_unique UNIQUE (organization_id, source, entity, external_id)
);

CREATE INDEX integration_links_local_idx ON integration_links (organization_id, entity, local_id);

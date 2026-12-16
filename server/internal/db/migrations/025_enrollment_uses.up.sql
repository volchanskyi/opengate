-- Each enrolment is a row of its own, so the enrolments of a rollout touch no shared row; a
-- token's use count is the number of its rows.
CREATE TABLE IF NOT EXISTS enrollment_uses (
    id          UUID PRIMARY KEY,
    tenant_id   UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    token_id    UUID NOT NULL REFERENCES enrollment_tokens (id) ON DELETE CASCADE,
    -- The machine has no device row until it first connects, so its number carries no reference.
    device_id   UUID,
    enrolled_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_enrollment_uses_token ON enrollment_uses (token_id);

ALTER TABLE enrollment_uses ENABLE ROW LEVEL SECURITY;
ALTER TABLE enrollment_uses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_enrollment_uses ON enrollment_uses
    USING (app_tenant_visible(tenant_id))
    WITH CHECK (app_tenant_visible(tenant_id));

-- Each counted use becomes a row naming no machine, dated at its token's creation.
INSERT INTO enrollment_uses (id, tenant_id, token_id, enrolled_at)
SELECT gen_random_uuid(), t.tenant_id, t.id, t.created_at
  FROM enrollment_tokens t
 CROSS JOIN LATERAL generate_series(1, t.use_count) AS use_number;

ALTER TABLE enrollment_tokens DROP COLUMN IF EXISTS use_count;

-- A first sign-in finds the machine's use row by its number, and reads its token's place.
CREATE INDEX IF NOT EXISTS idx_enrollment_uses_device ON enrollment_uses (device_id);

-- A token places its machines in its customer, and in its site when it names one.
ALTER TABLE enrollment_tokens ADD COLUMN IF NOT EXISTS organization_id UUID;
ALTER TABLE enrollment_tokens ADD COLUMN IF NOT EXISTS site_id UUID;

UPDATE enrollment_tokens t
   SET organization_id = o.id
  FROM organizations o
 WHERE o.tenant_id = t.tenant_id AND o.is_default AND t.organization_id IS NULL;

-- A token of a tenant with no customer could place no machine.
DELETE FROM enrollment_tokens WHERE organization_id IS NULL;

ALTER TABLE enrollment_tokens ALTER COLUMN organization_id SET NOT NULL;
ALTER TABLE enrollment_tokens ADD CONSTRAINT enrollment_tokens_organization_id_fkey
    FOREIGN KEY (organization_id) REFERENCES organizations (id) ON DELETE CASCADE;
-- The pair names only a site of the token's customer, and deleting the site clears site_id alone.
ALTER TABLE enrollment_tokens ADD CONSTRAINT enrollment_tokens_site_in_organization_fkey
    FOREIGN KEY (organization_id, site_id) REFERENCES sites (organization_id, id)
    ON DELETE SET NULL (site_id);

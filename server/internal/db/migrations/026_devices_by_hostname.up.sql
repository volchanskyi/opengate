-- The device list reads a tenant's machines in hostname order, paged by hostname and number.
CREATE INDEX IF NOT EXISTS idx_devices_tenant_hostname_id ON devices (tenant_id, hostname, id);

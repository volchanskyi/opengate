-- Drops the index the paged device list reads in order.
DROP INDEX IF EXISTS idx_devices_tenant_hostname_id;

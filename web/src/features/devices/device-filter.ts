import { HEALTH_META, type HealthBand } from './health';

/** A device-list narrowing the server applies; an absent field narrows nothing. */
export interface DeviceFilter {
  /** `online` := status === 'online'; `offline` := status !== 'online' (includes connecting). */
  status?: 'online' | 'offline';
  /** When true, keep only devices currently in maintenance. */
  maintenance?: boolean;
  /** Keep only devices whose latest anomaly rate falls in this health band. */
  health?: HealthBand;
}

const HEALTH_BANDS = new Set<HealthBand>(['healthy', 'watch', 'anomalous', 'unknown']);

/** Build a `DeviceFilter` from URL search params, dropping any unrecognized value. */
export function parseDeviceFilter(params: URLSearchParams): DeviceFilter {
  const filter: DeviceFilter = {};
  const status = params.get('status');
  if (status === 'online' || status === 'offline') filter.status = status;
  if (params.get('maintenance') === 'true') filter.maintenance = true;
  const health = params.get('health');
  if (health && HEALTH_BANDS.has(health as HealthBand)) filter.health = health as HealthBand;
  return filter;
}

/** A short human-readable label for the active filter, or null when inactive. */
export function describeDeviceFilter(filter: DeviceFilter): string | null {
  if (filter.status === 'online') return 'Online';
  if (filter.status === 'offline') return 'Offline';
  if (filter.maintenance) return 'In maintenance';
  if (filter.health) return HEALTH_META[filter.health].label;
  return null;
}

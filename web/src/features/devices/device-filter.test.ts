import { describe, it, expect } from 'vitest';
import { parseDeviceFilter, describeDeviceFilter, type DeviceFilter } from './device-filter';

describe('parseDeviceFilter', () => {
  it('reads status/maintenance/health from search params', () => {
    expect(parseDeviceFilter(new URLSearchParams('status=online'))).toEqual({ status: 'online' });
    expect(parseDeviceFilter(new URLSearchParams('status=offline'))).toEqual({ status: 'offline' });
    expect(parseDeviceFilter(new URLSearchParams('maintenance=true'))).toEqual({ maintenance: true });
    expect(parseDeviceFilter(new URLSearchParams('health=anomalous'))).toEqual({ health: 'anomalous' });
  });

  it('ignores unknown / garbage parameter values', () => {
    expect(parseDeviceFilter(new URLSearchParams('status=bogus'))).toEqual({});
    expect(parseDeviceFilter(new URLSearchParams('health=purple'))).toEqual({});
    expect(parseDeviceFilter(new URLSearchParams('maintenance=nope'))).toEqual({});
    expect(parseDeviceFilter(new URLSearchParams(''))).toEqual({});
  });
});

describe('describeDeviceFilter', () => {
  it('names no filter for an empty one', () => {
    expect(describeDeviceFilter({})).toBeNull();
  });

  it('gives a human label for each filter kind', () => {
    const cases: [DeviceFilter, string][] = [
      [{ status: 'online' }, 'Online'],
      [{ status: 'offline' }, 'Offline'],
      [{ maintenance: true }, 'In maintenance'],
      [{ health: 'anomalous' }, 'Anomalous'],
      [{ health: 'watch' }, 'Watch'],
      [{ health: 'healthy' }, 'Healthy'],
      [{ health: 'unknown' }, 'No data'],
    ];
    for (const [filter, label] of cases) {
      expect(describeDeviceFilter(filter)).toBe(label);
    }
  });
});

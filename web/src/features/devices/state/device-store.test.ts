import { describe, it, expect, beforeEach, vi } from 'vitest';
import { useToastStore } from '../../../lib/feedback/toast-store';
import { useDeviceStore } from './device-store';
import { NOT_ASSIGNED_SITE_ID } from '../device-drag';
import { useOrganizationStore } from '../../organizations';

const mockPost = vi.fn();
const mockGet = vi.fn();
const mockDelete = vi.fn();
const mockPatch = vi.fn();
const mockPut = vi.fn();
const addToast = vi.fn();

vi.mock('../../../lib/api', () => ({
  api: {
    POST: (...args: unknown[]) => mockPost(...args),
    GET: (...args: unknown[]) => mockGet(...args),
    DELETE: (...args: unknown[]) => mockDelete(...args),
    PATCH: (...args: unknown[]) => mockPatch(...args),
    PUT: (...args: unknown[]) => mockPut(...args),
  },
}));

const mockHardware = { device_id: 'd1', cpu_model: 'Intel', cpu_cores: 4, ram_total_mb: 8192, disk_free_mb: 100, disk_total_mb: 500, updated_at: '', network_interfaces: [] };

describe('device store', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useToastStore.setState({ addToast });
    useDeviceStore.setState({
      devices: [],
      deviceQuery: {},
      nextCursor: null,
      pagesLoaded: 0,
      deviceTotal: null,
      deviceScopeTotal: null,
      isLoadingMore: false,
      sites: [],
      selectedSiteId: null,
      selectedDevice: null,
      hardware: null,
      logs: { agent: null, system: null },
      logsDeviceId: { agent: null, system: null },
      logsLoading: { agent: false, system: false },
      isLoading: false,
      error: null,
    });
  });

  async function captureIsLoading(action: () => Promise<unknown>): Promise<{ peak: boolean }> {
    let peak = false;
    const unsub = useDeviceStore.subscribe((s) => {
      if (s.isLoading) peak = true;
    });
    try {
      await action();
    } finally {
      unsub();
    }
    return { peak };
  }

  it('silent operations never toggle isLoading', async () => {
    mockPost.mockResolvedValue({ data: { id: 'g2', name: 'g', created_at: '', updated_at: '' }, error: undefined });
    mockDelete.mockResolvedValue({ error: undefined });
    mockPatch.mockResolvedValue({ data: { id: 'd1' }, error: undefined });
    mockGet.mockResolvedValue({ data: { id: 'd1' }, error: undefined });

    const peaks: boolean[] = [];
    peaks.push((await captureIsLoading(() => useDeviceStore.getState().createSite('g'))).peak);
    peaks.push((await captureIsLoading(() => useDeviceStore.getState().deleteSite('g1'))).peak);
    peaks.push((await captureIsLoading(() => useDeviceStore.getState().deleteDevice('d1'))).peak);
    peaks.push((await captureIsLoading(() => useDeviceStore.getState().updateDeviceSite('d1', 'g2'))).peak);
    peaks.push((await captureIsLoading(() => useDeviceStore.getState().restartAgent('d1'))).peak);
    peaks.push((await captureIsLoading(() => useDeviceStore.getState().refreshDevice('d1'))).peak);
    peaks.push((await captureIsLoading(() => useDeviceStore.getState().upgradeAgent('d1', '2.0', 'linux', 'amd64'))).peak);
    peaks.push((await captureIsLoading(() => useDeviceStore.getState().fetchHardware('d1'))).peak);

    expect(peaks.every((p) => p === false)).toBe(true);
  });

  it('fetchHardware keeps the last known inventory when a refresh fails', async () => {
    // The pull runs on reconnect, so blanking first would leave the card empty after a failure.
    vi.useFakeTimers();
    useDeviceStore.setState({ hardware: mockHardware });
    mockGet
      .mockResolvedValueOnce({ data: undefined, error: { error: 'accepted' } })
      .mockResolvedValueOnce({ data: undefined, error: { error: 'still nothing' } });

    const promise = useDeviceStore.getState().fetchHardware('d1');
    expect(useDeviceStore.getState().hardware).toEqual(mockHardware);
    await promise;
    await vi.runAllTimersAsync();

    expect(useDeviceStore.getState().hardware).toEqual(mockHardware);
    vi.useRealTimers();
  });

  it('fetchHardware replaces the inventory on a successful pull', async () => {
    const refreshed = { ...mockHardware, cpu_cores: 32 };
    useDeviceStore.setState({ hardware: mockHardware });
    mockGet.mockResolvedValueOnce({ data: refreshed, error: undefined });

    await useDeviceStore.getState().fetchHardware('d1');

    expect(useDeviceStore.getState().hardware).toEqual(refreshed);
  });

  it('fetchLogs sends the agent source and never a refresh param (the broker is always live)', async () => {
    mockGet.mockResolvedValueOnce({ data: { entries: [], total: 0, has_more: false }, response: { status: 200 } });
    await useDeviceStore.getState().fetchLogs('agent', 'd1', { level: 'INFO' });
    expect(mockGet).toHaveBeenLastCalledWith('/api/v1/devices/{id}/logs', {
      params: { path: { id: 'd1' }, query: { source: 'self', level: 'INFO' } },
    });
  });

  it('fetchLogs sends source=host and the unit for the system pane', async () => {
    mockGet.mockResolvedValueOnce({ data: { entries: [], total: 0, has_more: false }, response: { status: 200 } });
    await useDeviceStore.getState().fetchLogs('system', 'd1', { unit: 'nginx.service' });
    expect(mockGet).toHaveBeenLastCalledWith('/api/v1/devices/{id}/logs', {
      params: { path: { id: 'd1' }, query: { source: 'host', unit: 'nginx.service' } },
    });
  });

  it('fetchLogs does NOT set logs when status is 404', async () => {
    mockGet.mockResolvedValueOnce({ data: { entries: [{ a: 1 }] }, response: { status: 404 } });
    await useDeviceStore.getState().fetchLogs('agent', 'd1');
    expect(useDeviceStore.getState().logs.agent).toBeNull();
  });

  it('fetchLogs does NOT set logs when data is missing even on 200', async () => {
    mockGet.mockResolvedValueOnce({ data: undefined, response: { status: 200 } });
    await useDeviceStore.getState().fetchLogs('agent', 'd1');
    expect(useDeviceStore.getState().logs.agent).toBeNull();
    expect(useDeviceStore.getState().logsLoading.agent).toBe(false);
  });

  it('fetchHardware retry catch block fires toast for non-Error rejections', async () => {
    vi.useFakeTimers();
    mockGet
      .mockResolvedValueOnce({ data: undefined, error: { error: 'accepted' } })
      .mockRejectedValueOnce({ weird: 'object' });

    await useDeviceStore.getState().fetchHardware('d1');
    vi.advanceTimersByTime(2500);
    await vi.runAllTimersAsync();

    expect(mockGet).toHaveBeenCalledTimes(2);
    vi.useRealTimers();
  });

  it('fetchSites populates sites', async () => {
    mockGet.mockResolvedValueOnce({
      data: [{ id: 'g1', name: 'Site 1' }],
      error: undefined,
    });

    await useDeviceStore.getState().fetchSites();

    expect(useDeviceStore.getState().sites).toHaveLength(1);
    expect(useDeviceStore.getState().sites[0]?.name).toBe('Site 1');
  });

  it('fetchDevices reads the first page with the site and the grid query', async () => {
    useDeviceStore.setState({ deviceQuery: { q: 'web', filter: { status: 'online', health: 'watch' } } });
    mockGet.mockResolvedValueOnce({
      data: { items: [{ id: 'd1', hostname: 'host1', status: 'online' }], next_cursor: 'c1', total: 7, scope_total: 9 },
      error: undefined,
    });

    await useDeviceStore.getState().fetchDevices('g1');

    const state = useDeviceStore.getState();
    expect(state.devices).toHaveLength(1);
    expect(state.nextCursor).toBe('c1');
    expect(state.deviceTotal).toBe(7);
    expect(state.deviceScopeTotal).toBe(9);
    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices', {
      params: { query: { site_id: 'g1', q: 'web', status: 'online', health: 'watch' } },
    });
  });

  it('selectSite reads the first page of the picked site', async () => {
    mockGet.mockResolvedValueOnce({ data: { items: [{ id: 'd1', hostname: 'host1' }] }, error: undefined });

    useDeviceStore.getState().selectSite('g1');

    expect(useDeviceStore.getState().selectedSiteId).toBe('g1');
    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices', {
      params: { query: { site_id: 'g1' } },
    });
  });

  describe('device list pages', () => {
    const page = (ids: string[], next?: string) => ({
      data: { items: ids.map((id) => ({ id, hostname: id, status: 'online' })), next_cursor: next },
      error: undefined,
    });

    it('fetchMoreDevices appends the next page and stops at the last', async () => {
      useDeviceStore.setState({
        selectedSiteId: 'g1', deviceQuery: { q: 'web' }, nextCursor: 'c1', pagesLoaded: 1,
        devices: [{ id: 'd1' } as never],
      });
      mockGet.mockResolvedValueOnce(page(['d2']));

      await useDeviceStore.getState().fetchMoreDevices();
      await useDeviceStore.getState().fetchMoreDevices();

      expect(mockGet).toHaveBeenCalledTimes(1);
      expect(mockGet).toHaveBeenCalledWith('/api/v1/devices', {
        params: { query: { site_id: 'g1', q: 'web', cursor: 'c1' } },
      });
      expect(useDeviceStore.getState().devices.map((d) => d.id)).toEqual(['d1', 'd2']);
      expect(useDeviceStore.getState().nextCursor).toBeNull();
      expect(useDeviceStore.getState().pagesLoaded).toBe(2);
    });

    it('refreshDevices reads again the pages loaded so far, from the first, without a skeleton', async () => {
      useDeviceStore.setState({ pagesLoaded: 2, nextCursor: 'old', devices: [{ id: 'stale' } as never] });
      mockGet.mockResolvedValueOnce(page(['d1'], 'c1')).mockResolvedValueOnce(page(['d2'], 'c2'));

      const { peak } = await captureIsLoading(() => useDeviceStore.getState().refreshDevices());

      expect(peak).toBe(false);
      expect(mockGet).toHaveBeenCalledTimes(2);
      expect(mockGet).toHaveBeenLastCalledWith('/api/v1/devices', { params: { query: { cursor: 'c1' } } });
      expect(useDeviceStore.getState().devices.map((d) => d.id)).toEqual(['d1', 'd2']);
      expect(useDeviceStore.getState().nextCursor).toBe('c2');
    });

    it('a grid nobody scrolled refreshes one page', async () => {
      useDeviceStore.setState({ pagesLoaded: 1 });
      mockGet.mockResolvedValueOnce(page(['d1'], 'c1'));

      await useDeviceStore.getState().refreshDevices();

      expect(mockGet).toHaveBeenCalledTimes(1);
      expect(useDeviceStore.getState().nextCursor).toBe('c1');
    });

    it('setDeviceQuery starts again from the first page', async () => {
      useDeviceStore.setState({ pagesLoaded: 3, nextCursor: 'c3', devices: [{ id: 'old' } as never] });
      mockGet.mockResolvedValueOnce(page(['d9']));

      await useDeviceStore.getState().setDeviceQuery({ q: 'kiosk' });

      expect(mockGet).toHaveBeenCalledWith('/api/v1/devices', { params: { query: { q: 'kiosk' } } });
      expect(useDeviceStore.getState().devices.map((d) => d.id)).toEqual(['d9']);
      expect(useDeviceStore.getState().pagesLoaded).toBe(1);
    });

    it('an answer to an older request never replaces a newer one', async () => {
      let answerOld: (value: unknown) => void = () => undefined;
      mockGet
        .mockReturnValueOnce(new Promise((resolve) => { answerOld = resolve; }))
        .mockResolvedValueOnce(page(['new']));

      const older = useDeviceStore.getState().setDeviceQuery({ q: 'a' });
      await useDeviceStore.getState().setDeviceQuery({ q: 'ab' });
      answerOld(page(['old']));
      await older;

      expect(useDeviceStore.getState().devices.map((d) => d.id)).toEqual(['new']);
    });
  });

  it('createSite appends to list and sends body name', async () => {
    useDeviceStore.setState({ sites: [{ id: 'g1', organization_id: 'org-1', name: 'Existing', created_at: '', updated_at: '' }] });
    mockPost.mockResolvedValueOnce({
      data: { id: 'g2', name: 'New Site', created_at: '', updated_at: '' },
      error: undefined,
    });

    await useDeviceStore.getState().createSite('New Site');

    expect(useDeviceStore.getState().sites).toHaveLength(2);
    expect(useDeviceStore.getState().sites[1]?.name).toBe('New Site');
    expect(mockPost).toHaveBeenCalledWith('/api/v1/sites', { body: { name: 'New Site' } });
  });

  it('createSite does NOT mutate list on error', async () => {
    useDeviceStore.setState({ sites: [{ id: 'g1', organization_id: 'org-1', name: 'Existing', created_at: '', updated_at: '' }] });
    mockPost.mockResolvedValueOnce({ data: undefined, error: { error: 'forbidden' } });

    await useDeviceStore.getState().createSite('New Site');

    expect(useDeviceStore.getState().sites).toHaveLength(1);
  });

  it('deleteSite removes from list and clears selection if active', async () => {
    useDeviceStore.setState({
      sites: [
        { id: 'g1', organization_id: 'org-1', name: 'A', created_at: '', updated_at: '' },
        { id: 'g2', organization_id: 'org-1', name: 'B', created_at: '', updated_at: '' },
      ],
      selectedSiteId: 'g1',
    });
    mockDelete.mockResolvedValueOnce({ error: undefined });

    await useDeviceStore.getState().deleteSite('g1');

    expect(useDeviceStore.getState().sites).toHaveLength(1);
    expect(useDeviceStore.getState().sites[0]?.id).toBe('g2');
    expect(useDeviceStore.getState().selectedSiteId).toBeNull();
    expect(mockDelete).toHaveBeenCalledWith('/api/v1/sites/{id}', {
      params: { path: { id: 'g1' } },
    });
  });

  it('deleteSite keeps selection when removing a different site', async () => {
    useDeviceStore.setState({
      sites: [
        { id: 'g1', organization_id: 'org-1', name: 'A', created_at: '', updated_at: '' },
        { id: 'g2', organization_id: 'org-1', name: 'B', created_at: '', updated_at: '' },
      ],
      selectedSiteId: 'g2',
    });
    mockDelete.mockResolvedValueOnce({ error: undefined });

    await useDeviceStore.getState().deleteSite('g1');

    expect(useDeviceStore.getState().selectedSiteId).toBe('g2');
  });

  it('deleteSite leaves list and selection alone on error', async () => {
    useDeviceStore.setState({
      sites: [
        { id: 'g1', organization_id: 'org-1', name: 'A', created_at: '', updated_at: '' },
      ],
      selectedSiteId: 'g1',
    });
    mockDelete.mockResolvedValueOnce({ error: { error: 'forbidden' } });

    await useDeviceStore.getState().deleteSite('g1');

    expect(useDeviceStore.getState().sites).toHaveLength(1);
    expect(useDeviceStore.getState().selectedSiteId).toBe('g1');
  });

  it('fetchSites error sets error state', async () => {
    mockGet.mockResolvedValueOnce({
      data: undefined,
      error: { error: 'unauthorized' },
    });

    await useDeviceStore.getState().fetchSites();

    expect(useDeviceStore.getState().error).toBe('unauthorized');
  });

  it('fetchDevice populates selectedDevice and resets stale per-device fields synchronously', async () => {
    useDeviceStore.setState({
      selectedDevice: { id: 'old', organization_id: 'org-1', site_id: 'g1', hostname: 'old', os: 'linux', agent_version: '', capabilities: [], status: 'online', last_seen: '', created_at: '', updated_at: '' },
      hardware: mockHardware,
      logs: { agent: { entries: [], total: 0, has_more: false }, system: null },
    });

    mockGet.mockResolvedValueOnce({
      data: { id: 'd1', hostname: 'host1', os: 'linux', agent_version: '', status: 'online' },
      error: undefined,
    });

    const promise = useDeviceStore.getState().fetchDevice('d1');
    expect(useDeviceStore.getState().selectedDevice).toBeNull();
    expect(useDeviceStore.getState().hardware).toBeNull();
    expect(useDeviceStore.getState().logs).toEqual({ agent: null, system: null });
    await promise;

    expect(useDeviceStore.getState().selectedDevice?.hostname).toBe('host1');
  });

  it('deleteDevice removes from list', async () => {
    useDeviceStore.setState({
      devices: [
        { id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'h1', os: 'linux', agent_version: '', capabilities: [], status: 'online', last_seen: '', created_at: '', updated_at: '' },
        { id: 'd2', organization_id: 'org-1', site_id: 'g1', hostname: 'h2', os: 'linux', agent_version: '', capabilities: [], status: 'offline', last_seen: '', created_at: '', updated_at: '' },
      ],
    });
    mockDelete.mockResolvedValueOnce({ error: undefined });

    await useDeviceStore.getState().deleteDevice('d1');

    expect(useDeviceStore.getState().devices).toHaveLength(1);
    expect(useDeviceStore.getState().devices[0]?.id).toBe('d2');
    expect(mockDelete).toHaveBeenCalledWith('/api/v1/devices/{id}', {
      params: { path: { id: 'd1' } },
    });
  });

  it('deleteDevice does NOT mutate list on error', async () => {
    useDeviceStore.setState({
      devices: [
        { id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'h1', os: 'linux', agent_version: '', capabilities: [], status: 'online', last_seen: '', created_at: '', updated_at: '' },
      ],
    });
    mockDelete.mockResolvedValueOnce({ error: { error: 'forbidden' } });

    await useDeviceStore.getState().deleteDevice('d1');

    expect(useDeviceStore.getState().devices).toHaveLength(1);
  });

  it('fetchLogs sets logs on 200 response', async () => {
    const logsData = { entries: [{ timestamp: '2026-01-01T00:00:00Z', level: 'INFO', target: 'agent', message: 'started' }], total: 1, has_more: false };
    mockGet.mockResolvedValueOnce({
      data: logsData,
      response: { status: 200 },
    });

    await useDeviceStore.getState().fetchLogs('agent', 'd1', { level: 'INFO', limit: 50 });

    expect(useDeviceStore.getState().logs.agent).toEqual(logsData);
    expect(useDeviceStore.getState().logsLoading.agent).toBe(false);
  });

  it('fetchLogs raises only its own pane loading flag before the broker responds', async () => {
    let resolve!: (value: unknown) => void;
    mockGet.mockReturnValueOnce(new Promise((r) => { resolve = r; }));

    const pending = useDeviceStore.getState().fetchLogs('system', 'd1');
    expect(useDeviceStore.getState().logsLoading.system).toBe(true);
    expect(useDeviceStore.getState().logsLoading.agent).toBe(false);

    resolve({ data: { entries: [], total: 0, has_more: false }, response: { status: 200 } });
    await pending;
    expect(useDeviceStore.getState().logsLoading.system).toBe(false);
  });

  it.each([
    [403, 'Viewing device logs requires administrator access.'],
    [404, 'Logs unavailable — device offline or not found.'],
    [409, 'A log request is already in progress for this device.'],
    [504, 'The device did not return logs in time.'],
    [500, 'Failed to fetch logs.'],
  ])('fetchLogs reports the exact broker error for status %s', async (status, message) => {
    mockGet.mockResolvedValueOnce({ data: undefined, response: { status } });

    await useDeviceStore.getState().fetchLogs('agent', 'd1');

    expect(addToast).toHaveBeenCalledExactlyOnceWith(message, 'error');
  });

  it.each([403, 404, 409, 504, 500])(
    'fetchLogs clears loading and leaves logs null on %s',
    async (status) => {
      mockGet.mockResolvedValueOnce({ data: undefined, response: { status } });

      await useDeviceStore.getState().fetchLogs('agent', 'd1');

      expect(mockGet).toHaveBeenCalledTimes(1);
      expect(useDeviceStore.getState().logsLoading.agent).toBe(false);
      expect(useDeviceStore.getState().logs.agent).toBeNull();
    },
  );

  it('upgradeAgent calls POST and returns true on success', async () => {
    mockPost.mockResolvedValueOnce({ data: {}, error: undefined });

    const ok = await useDeviceStore.getState().upgradeAgent('d1', '2.0.0', 'linux', 'amd64');

    expect(ok).toBe(true);
    expect(mockPost).toHaveBeenCalledWith('/api/v1/updates/push', {
      body: { version: '2.0.0', os: 'linux', arch: 'amd64', device_ids: ['d1'] },
    });
  });

  it('upgradeAgent returns false on error', async () => {
    mockPost.mockResolvedValueOnce({ data: undefined, error: { error: 'not found' } });

    const ok = await useDeviceStore.getState().upgradeAgent('d1', '2.0.0', 'linux', 'amd64');

    expect(ok).toBe(false);
  });

  it('fetchHardware sets hardware on success', async () => {
    mockGet.mockResolvedValueOnce({ data: mockHardware, error: undefined });

    await useDeviceStore.getState().fetchHardware('d1');

    expect(useDeviceStore.getState().hardware).toEqual(mockHardware);
  });

  it('fetchHardware retries on non-ok and sets hardware on retry success', async () => {
    vi.useFakeTimers();
    mockGet.mockResolvedValueOnce({ data: undefined, error: { error: 'accepted' } });
    mockGet.mockResolvedValueOnce({ data: mockHardware, error: undefined });

    await useDeviceStore.getState().fetchHardware('d1');

    expect(useDeviceStore.getState().hardware).toBeNull();

    vi.advanceTimersByTime(2500);
    await vi.runAllTimersAsync();

    expect(mockGet).toHaveBeenCalledTimes(2);
    expect(useDeviceStore.getState().hardware).toEqual(mockHardware);
    vi.useRealTimers();
  });

  it('fetchHardware retry error with Error shows toast', async () => {
    vi.useFakeTimers();
    mockGet.mockResolvedValueOnce({ data: undefined, error: { error: 'accepted' } });
    mockGet.mockRejectedValueOnce(new Error('network failure'));

    await useDeviceStore.getState().fetchHardware('d1');

    vi.advanceTimersByTime(2500);
    await vi.runAllTimersAsync();

    expect(mockGet).toHaveBeenCalledTimes(2);
    expect(addToast).toHaveBeenCalledExactlyOnceWith(
      'Failed to refresh hardware: network failure',
      'error',
    );
    vi.useRealTimers();
  });

  it('fetchHardware retry error with non-Error shows toast via String()', async () => {
    vi.useFakeTimers();
    mockGet.mockResolvedValueOnce({ data: undefined, error: { error: 'accepted' } });
    mockGet.mockRejectedValueOnce('string rejection');

    await useDeviceStore.getState().fetchHardware('d1');

    vi.advanceTimersByTime(2500);
    await vi.runAllTimersAsync();

    expect(mockGet).toHaveBeenCalledTimes(2);
    expect(addToast).toHaveBeenCalledExactlyOnceWith(
      'Failed to refresh hardware: string rejection',
      'error',
    );
    vi.useRealTimers();
  });

  it('restartAgent returns true on success and posts the literal reason', async () => {
    mockPost.mockResolvedValueOnce({ data: {}, error: undefined, ok: true, response: { ok: true } });

    const ok = await useDeviceStore.getState().restartAgent('d1');

    expect(ok).toBe(true);
    expect(mockPost).toHaveBeenCalledWith('/api/v1/devices/{id}/restart', {
      params: { path: { id: 'd1' } },
      body: { reason: 'restart requested from web UI' },
    });
  });

  it('updateDeviceSite returns true on success and sends body site_id', async () => {
    mockPatch.mockResolvedValueOnce({ data: {}, error: undefined });

    const ok = await useDeviceStore.getState().updateDeviceSite('d1', 'g2');

    expect(ok).toBe(true);
    expect(mockPatch).toHaveBeenCalledWith('/api/v1/devices/{id}', {
      params: { path: { id: 'd1' } },
      body: { site_id: 'g2' },
    });
  });

  it('updateDeviceSite returns false on error', async () => {
    mockPatch.mockResolvedValueOnce({ data: undefined, error: { error: 'forbidden' } });

    const ok = await useDeviceStore.getState().updateDeviceSite('d1', 'g2');

    expect(ok).toBe(false);
  });

  it('updateDeviceSite updates selectedDevice on success', async () => {
    const updatedDevice = { id: 'd1', organization_id: 'org-1', site_id: 'g2', hostname: 'host1', os: 'linux', agent_version: '', status: 'online' };
    useDeviceStore.setState({
      selectedDevice: { id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'host1', os: 'linux', agent_version: '', capabilities: [], status: 'online', last_seen: '', created_at: '', updated_at: '' },
    });
    mockPatch.mockResolvedValueOnce({ data: updatedDevice, error: undefined });

    await useDeviceStore.getState().updateDeviceSite('d1', 'g2');

    expect(useDeviceStore.getState().selectedDevice).toEqual(updatedDevice);
  });

  it('restartAgent returns false on error', async () => {
    mockPost.mockResolvedValueOnce({ data: undefined, error: { error: 'offline' } });

    const ok = await useDeviceStore.getState().restartAgent('d1');

    expect(ok).toBe(false);
  });

  it('restartAgent returns false on an empty-bodied 409 (no JSON error)', async () => {
    // openapi-fetch leaves error undefined for an empty 409 body.
    mockPost.mockResolvedValueOnce({ data: undefined, error: undefined, response: { ok: false, status: 409 } });

    const ok = await useDeviceStore.getState().restartAgent('d1');

    expect(ok).toBe(false);
  });

  it('fetchLogs passes all query params correctly', async () => {
    mockGet.mockResolvedValueOnce({
      data: { entries: [], total: 0, has_more: false },
      response: { status: 200 },
    });

    await useDeviceStore.getState().fetchLogs('agent', 'd1', {
      level: 'ERROR',
      from: '2026-01-01',
      to: '2026-01-31',
      search: 'timeout',
      offset: 100,
      limit: 50,
    });

    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices/{id}/logs', {
      params: {
        path: { id: 'd1' },
        query: {
          source: 'self',
          level: 'ERROR',
          from: '2026-01-01',
          to: '2026-01-31',
          search: 'timeout',
          offset: 100,
          limit: 50,
        },
      },
    });
  });

  it('refreshDevice updates selectedDevice without clearing hardware or logs', async () => {
    const existingHardware = mockHardware;
    const existingLogs = { agent: { entries: [], total: 0, has_more: false }, system: null };
    useDeviceStore.setState({
      selectedDevice: { id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'old', os: 'linux', agent_version: '1.0.0', capabilities: [], status: 'online', last_seen: '', created_at: '', updated_at: '' },
      hardware: existingHardware,
      logs: existingLogs,
    });

    mockGet.mockResolvedValueOnce({
      data: { id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'updated', os: 'linux', agent_version: '1.0.1', capabilities: [], status: 'online', last_seen: '', created_at: '', updated_at: '' },
      error: undefined,
    });

    await useDeviceStore.getState().refreshDevice('d1');

    expect(useDeviceStore.getState().selectedDevice?.hostname).toBe('updated');
    expect(useDeviceStore.getState().selectedDevice?.agent_version).toBe('1.0.1');
    expect(useDeviceStore.getState().hardware).toEqual(existingHardware);
    expect(useDeviceStore.getState().logs).toEqual(existingLogs);
  });

  it('refreshDevice does not set isLoading', async () => {
    mockGet.mockResolvedValueOnce({
      data: { id: 'd1', hostname: 'host1', os: 'linux', agent_version: '', status: 'online' },
      error: undefined,
    });

    const promise = useDeviceStore.getState().refreshDevice('d1');
    expect(useDeviceStore.getState().isLoading).toBe(false);
    await promise;
    expect(useDeviceStore.getState().isLoading).toBe(false);
  });

  const deviceIn = (over: Partial<import('../../../types/api').components['schemas']['Device']> = {}) => ({
    id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'host1', os: 'linux', agent_version: '1.0.0',
    capabilities: [], status: 'online' as const, last_seen: '', created_at: '', updated_at: '', ...over,
  });

  it('setMaintenance posts enabled + reason and updates selectedDevice', async () => {
    useDeviceStore.setState({ selectedDevice: deviceIn() });
    mockPost.mockResolvedValueOnce({
      data: deviceIn({ maintenance_on: true, maintenance_since: '2026-07-19T00:00:00Z', maintenance_reason: 'kernel upgrade' }),
      error: undefined,
    });

    const ok = await useDeviceStore.getState().setMaintenance('d1', true, 'kernel upgrade');

    expect(ok).toBe(true);
    expect(mockPost).toHaveBeenCalledWith('/api/v1/devices/{id}/maintenance', {
      params: { path: { id: 'd1' } },
      body: { enabled: true, reason: 'kernel upgrade' },
    });
    expect(useDeviceStore.getState().selectedDevice?.maintenance_on).toBe(true);
    expect(useDeviceStore.getState().selectedDevice?.maintenance_reason).toBe('kernel upgrade');
  });

  it('setMaintenance omits an empty reason from the request body', async () => {
    useDeviceStore.setState({ selectedDevice: deviceIn({ maintenance_on: true }) });
    mockPost.mockResolvedValueOnce({ data: deviceIn(), error: undefined });

    await useDeviceStore.getState().setMaintenance('d1', false);

    expect(mockPost).toHaveBeenCalledWith('/api/v1/devices/{id}/maintenance', {
      params: { path: { id: 'd1' } },
      body: { enabled: false },
    });
  });

  it('setMaintenance updates the matching device in the list', async () => {
    useDeviceStore.setState({
      devices: [deviceIn({ id: 'd1' }), deviceIn({ id: 'd2', hostname: 'other' })],
      selectedDevice: null,
    });
    mockPost.mockResolvedValueOnce({ data: deviceIn({ id: 'd1', maintenance_on: true }), error: undefined });

    await useDeviceStore.getState().setMaintenance('d1', true);

    const devices = useDeviceStore.getState().devices;
    expect(devices.find((d) => d.id === 'd1')?.maintenance_on).toBe(true);
    expect(devices.map((d) => d.id)).toEqual(['d1', 'd2']);
    expect(devices.find((d) => d.id === 'd2')?.hostname).toBe('other');
    expect(devices.find((d) => d.id === 'd2')?.maintenance_on).toBeUndefined();
  });

  it('setMaintenance leaves a different selected device alone', async () => {
    const selected = deviceIn({ id: 'd2', hostname: 'other' });
    useDeviceStore.setState({
      devices: [deviceIn({ id: 'd1' }), selected],
      selectedDevice: selected,
    });
    mockPost.mockResolvedValueOnce({
      data: deviceIn({ id: 'd1', maintenance_on: true }),
      error: undefined,
    });

    await useDeviceStore.getState().setMaintenance('d1', true);

    expect(useDeviceStore.getState().selectedDevice?.id).toBe('d2');
    expect(useDeviceStore.getState().selectedDevice?.maintenance_on).toBeUndefined();
  });

  it('setMaintenance returns false and does not mutate on error', async () => {
    const original = deviceIn({ maintenance_on: false });
    useDeviceStore.setState({ selectedDevice: original, devices: [original] });
    mockPost.mockResolvedValueOnce({ data: undefined, error: { error: 'forbidden' } });

    const ok = await useDeviceStore.getState().setMaintenance('d1', true);

    expect(ok).toBe(false);
    expect(useDeviceStore.getState().selectedDevice?.maintenance_on).toBe(false);
    expect(useDeviceStore.getState().devices[0]?.maintenance_on).toBe(false);
  });

  it('setMaintenance never toggles isLoading (silent mutation)', async () => {
    mockPost.mockResolvedValueOnce({ data: deviceIn(), error: undefined });
    const { peak } = await captureIsLoading(() => useDeviceStore.getState().setMaintenance('d1', true));
    expect(peak).toBe(false);
  });

  it('fetchSummary stores the fleet rollup from one request', async () => {
    const summary = {
      total: 9, online: 5, offline: 4, maintenance: 2,
      health: { anomalous: 1, watch: 2, healthy: 3, unknown: 3 },
    };
    mockGet.mockResolvedValueOnce({ data: summary, error: undefined });

    await useDeviceStore.getState().fetchSummary();

    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices/summary', { params: { query: {} } });
    expect(mockGet).toHaveBeenCalledTimes(1);
    expect(useDeviceStore.getState().summary).toEqual(summary);
  });

  it('fetchSummary leaves the last rollup in place on error', async () => {
    const summary = {
      total: 3, online: 3, offline: 0, maintenance: 0,
      health: { anomalous: 0, watch: 0, healthy: 3, unknown: 0 },
    };
    useDeviceStore.setState({ summary });
    mockGet.mockResolvedValueOnce({ data: undefined, error: { error: 'unauthorized' } });

    await useDeviceStore.getState().fetchSummary();

    expect(useDeviceStore.getState().summary).toEqual(summary);
  });

  it('fetchSummary refreshes the tiles without a full-page spinner', async () => {
    mockGet.mockResolvedValue({
      data: {
        total: 1, online: 1, offline: 0, maintenance: 0,
        health: { anomalous: 0, watch: 0, healthy: 1, unknown: 0 },
      },
      error: undefined,
    });

    const { peak } = await captureIsLoading(() => useDeviceStore.getState().fetchSummary());

    expect(peak).toBe(false);
  });

  it('the delayed hardware retry refreshes the card without a spinner', async () => {
    vi.useFakeTimers();
    const refreshed = { ...mockHardware, cpu_cores: 32 };
    mockGet
      .mockResolvedValueOnce({ data: undefined, error: { error: 'accepted' } })
      .mockResolvedValueOnce({ data: refreshed, error: undefined });

    let peak = false;
    const unsub = useDeviceStore.subscribe((s) => { if (s.isLoading) peak = true; });
    try {
      await useDeviceStore.getState().fetchHardware('d1');
      await vi.runAllTimersAsync();
    } finally {
      unsub();
      vi.useRealTimers();
    }

    expect(useDeviceStore.getState().hardware).toEqual(refreshed);
    expect(peak).toBe(false);
  });

  it('serializes overlapping log pulls for one device', async () => {
    // The server answers a second concurrent raw-log request for one agent with 409.
    const pending: ((value: unknown) => void)[] = [];
    let inFlight = 0;
    let maxInFlight = 0;
    mockGet.mockImplementation(async () => {
      inFlight += 1;
      maxInFlight = Math.max(maxInFlight, inFlight);
      await new Promise((resolve) => pending.push(resolve));
      inFlight -= 1;
      return { data: { entries: [], total: 0, has_more: false }, response: { status: 200 } };
    });

    const store = useDeviceStore.getState();
    const agentPull = store.fetchLogs('agent', 'd1');
    const systemPull = store.fetchLogs('system', 'd1');

    await vi.waitFor(() => { expect(pending).toHaveLength(1); });
    pending[0]!(undefined);
    await agentPull;

    // A pull started after the first settled still queues behind the system pull.
    const latePull = store.fetchLogs('agent', 'd1');
    await vi.waitFor(() => { expect(pending).toHaveLength(2); });
    pending[1]!(undefined);
    await systemPull;
    await vi.waitFor(() => { expect(pending).toHaveLength(3); });
    pending[2]!(undefined);
    await latePull;

    expect(mockGet).toHaveBeenCalledTimes(3);
    expect(maxInFlight).toBe(1);
  });

  it('fetchLogs records which device a pane holds', async () => {
    mockGet.mockResolvedValueOnce({ data: { entries: [], total: 0, has_more: false }, response: { status: 200 } });

    await useDeviceStore.getState().fetchLogs('system', 'd7');

    expect(useDeviceStore.getState().logsDeviceId.system).toBe('d7');
    expect(useDeviceStore.getState().logsDeviceId.agent).toBeNull();
  });

  it('fetchDevice keeps a cached log pane that already belongs to this device', async () => {
    const cached = { entries: [{ timestamp: 't', level: 'INFO', target: 'x', message: 'm' }], total: 1, has_more: false };
    useDeviceStore.setState({
      logs: { agent: null, system: cached },
      logsDeviceId: { agent: null, system: 'd1' },
    });
    mockGet.mockResolvedValueOnce({ data: { id: 'd1', hostname: 'host1' }, error: undefined });

    await useDeviceStore.getState().fetchDevice('d1');

    expect(useDeviceStore.getState().logs.system).toEqual(cached);
    expect(useDeviceStore.getState().logsDeviceId.system).toBe('d1');
  });

  it('fetchDevice keeps a cached agent pane independently of the system pane', async () => {
    const cached = { entries: [{ timestamp: 't', level: 'INFO', target: 'x', message: 'm' }], total: 1, has_more: false };
    useDeviceStore.setState({
      logs: { agent: cached, system: null },
      logsDeviceId: { agent: 'd1', system: null },
    });
    mockGet.mockResolvedValueOnce({ data: { id: 'd1', hostname: 'host1' }, error: undefined });

    await useDeviceStore.getState().fetchDevice('d1');

    expect(useDeviceStore.getState().logs.agent).toEqual(cached);
    expect(useDeviceStore.getState().logsDeviceId.agent).toBe('d1');
    expect(useDeviceStore.getState().logs.system).toBeNull();
    expect(useDeviceStore.getState().logsDeviceId.system).toBeNull();
  });

  it('fetchDevice drops a cached log pane belonging to another device', async () => {
    useDeviceStore.setState({
      logs: { agent: { entries: [], total: 0, has_more: false }, system: { entries: [], total: 0, has_more: false } },
      logsDeviceId: { agent: 'other', system: 'other' },
    });
    mockGet.mockResolvedValueOnce({ data: { id: 'd1', hostname: 'host1' }, error: undefined });

    await useDeviceStore.getState().fetchDevice('d1');

    expect(useDeviceStore.getState().logs).toEqual({ agent: null, system: null });
    expect(useDeviceStore.getState().logsDeviceId).toEqual({ agent: null, system: null });
  });

  it('fetchLogs serializes overlapping pulls for one device (the broker allows only one)', async () => {
    let releaseFirst!: (v: unknown) => void;
    const first = new Promise((r) => { releaseFirst = r; });
    mockGet.mockReturnValueOnce(first);
    mockGet.mockResolvedValueOnce({ data: { entries: [], total: 0, has_more: false }, response: { status: 200 } });

    const a = useDeviceStore.getState().fetchLogs('system', 'd1');
    const b = useDeviceStore.getState().fetchLogs('agent', 'd1');
    await Promise.resolve();
    await Promise.resolve();

    expect(useDeviceStore.getState().logsLoading).toEqual({ agent: true, system: true });
    expect(mockGet).toHaveBeenCalledTimes(1);

    releaseFirst({ data: { entries: [], total: 0, has_more: false }, response: { status: 200 } });
    await Promise.all([a, b]);

    expect(mockGet).toHaveBeenCalledTimes(2);
    expect(useDeviceStore.getState().logsLoading).toEqual({ agent: false, system: false });
  });

  it('fetchLogs does not serialize pulls aimed at different devices', async () => {
    mockGet.mockReturnValueOnce(new Promise(() => { /* never settles */ }));
    mockGet.mockReturnValueOnce(new Promise(() => { /* never settles */ }));

    void useDeviceStore.getState().fetchLogs('system', 'd1');
    void useDeviceStore.getState().fetchLogs('system', 'd2');
    await Promise.resolve();
    await Promise.resolve();

    expect(mockGet).toHaveBeenCalledTimes(2);
  });

  it('updateDeviceSite rewrites the moved device in the devices list', async () => {
    const d1 = deviceIn({ id: 'd1', organization_id: 'org-1', site_id: 'g1' });
    const d2 = deviceIn({ id: 'd2', organization_id: 'org-1', site_id: 'g1' });
    useDeviceStore.setState({ devices: [d1, d2], selectedDevice: null });
    mockPatch.mockResolvedValueOnce({ data: { ...d1, organization_id: 'org-1', site_id: 'g2' }, error: undefined });

    const ok = await useDeviceStore.getState().updateDeviceSite('d1', 'g2');

    expect(ok).toBe(true);
    const devices = useDeviceStore.getState().devices;
    expect(devices.find((d) => d.id === 'd1')?.site_id).toBe('g2');
    expect(devices.find((d) => d.id === 'd2')?.site_id).toBe('g1');
  });

  it('updateDeviceSite leaves selectedDevice alone when a different device moved', async () => {
    const viewing = deviceIn({ id: 'd9', organization_id: 'org-1', site_id: 'g1' });
    useDeviceStore.setState({ devices: [deviceIn({ id: 'd1', organization_id: 'org-1', site_id: 'g1' })], selectedDevice: viewing });
    mockPatch.mockResolvedValueOnce({ data: deviceIn({ id: 'd1', organization_id: 'org-1', site_id: 'g2' }), error: undefined });

    await useDeviceStore.getState().updateDeviceSite('d1', 'g2');

    expect(useDeviceStore.getState().selectedDevice?.id).toBe('d9');
  });

  it('updateDeviceSite does not mutate the list on error', async () => {
    useDeviceStore.setState({ devices: [deviceIn({ id: 'd1', organization_id: 'org-1', site_id: 'g1' })] });
    mockPatch.mockResolvedValueOnce({ data: undefined, error: { error: 'forbidden' } });

    const ok = await useDeviceStore.getState().updateDeviceSite('d1', 'g2');

    expect(ok).toBe(false);
    expect(useDeviceStore.getState().devices[0]?.site_id).toBe('g1');
  });

  it('sendPowerAction posts to the AMT uuid, not the device id', async () => {
    // AMT connections are addressed by their own CIRA identity.
    mockPost.mockResolvedValue({ data: undefined, error: undefined });

    const ok = await useDeviceStore.getState().sendPowerAction('amt-1', 'power_on');

    expect(ok).toBe(true);
    expect(mockPost).toHaveBeenCalledWith('/api/v1/amt/devices/{uuid}/power', {
      params: { path: { uuid: 'amt-1' } },
      body: { action: 'power_on' },
    });
  });

  it('sendPowerAction reports failure without raising the global error banner', async () => {
    mockPost.mockResolvedValue({ data: undefined, error: { error: 'device not connected' } });

    let ok = true;
    const peak = await captureIsLoading(async () => {
      ok = await useDeviceStore.getState().sendPowerAction('amt-1', 'hard_reset');
    });

    expect(ok).toBe(false);
    expect(peak.peak).toBe(false);
  });
});

describe('device store narrows by the selected customer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    useOrganizationStore.setState({ selectedOrganizationId: null });
    useDeviceStore.setState({ devices: [], summary: null, selectedDevice: null, isLoading: false, error: null });
  });

  it('sends no customer when the whole tenant is selected', async () => {
    mockGet.mockResolvedValue({ data: { items: [] }, response: { ok: true } });
    await useDeviceStore.getState().fetchDevices();
    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices', { params: { query: {} } });
  });

  it('sends the selected customer on the device list', async () => {
    useOrganizationStore.setState({ selectedOrganizationId: 'org-2' });
    mockGet.mockResolvedValue({ data: { items: [] }, response: { ok: true } });

    await useDeviceStore.getState().fetchDevices();

    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices', {
      params: { query: { organization_id: 'org-2' } },
    });
  });

  it('narrows by customer and site together', async () => {
    useOrganizationStore.setState({ selectedOrganizationId: 'org-2' });
    mockGet.mockResolvedValue({ data: { items: [] }, response: { ok: true } });

    await useDeviceStore.getState().fetchDevices('site-7');

    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices', {
      params: { query: { site_id: 'site-7', organization_id: 'org-2' } },
    });
  });

  it('asks for the devices filed under no site when Not Assigned is picked', async () => {
    useOrganizationStore.setState({ selectedOrganizationId: 'org-2' });
    mockGet.mockResolvedValue({ data: { items: [] }, response: { ok: true } });

    await useDeviceStore.getState().fetchDevices(NOT_ASSIGNED_SITE_ID);

    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices', {
      params: { query: { without_site: true, organization_id: 'org-2' } },
    });
  });

  it('drops a picked site when the customer changes, since the site belonged to the old one', () => {
    useOrganizationStore.setState({ selectedOrganizationId: 'org-1' });
    useDeviceStore.setState({ selectedSiteId: 'site-front-desk' });

    useOrganizationStore.setState({ selectedOrganizationId: 'org-2' });

    expect(useDeviceStore.getState().selectedSiteId).toBeNull();
  });

  it('keeps a picked site while the customer stays the same', () => {
    useOrganizationStore.setState({ selectedOrganizationId: 'org-1' });
    useDeviceStore.setState({ selectedSiteId: 'site-front-desk' });

    useOrganizationStore.setState({ customerWanted: 2 });

    expect(useDeviceStore.getState().selectedSiteId).toBe('site-front-desk');
  });

  it('narrows the dashboard rollup to the same customer as the list', async () => {
    useOrganizationStore.setState({ selectedOrganizationId: 'org-2' });
    mockGet.mockResolvedValue({ data: { total: 1, online: 1, offline: 0, maintenance: 0 }, response: { ok: true } });

    await useDeviceStore.getState().fetchSummary();

    expect(mockGet).toHaveBeenCalledWith('/api/v1/devices/summary', {
      params: { query: { organization_id: 'org-2' } },
    });
  });

  it('moves a device to another customer and updates both views', async () => {
    const moved = { id: 'd1', organization_id: 'org-2', site_id: 'g1', hostname: 'h', os: 'linux', agent_version: '1', capabilities: [], status: 'online' as const, last_seen: '', created_at: '', updated_at: '' };
    mockPut.mockResolvedValue({ data: moved, response: { ok: true } });
    useDeviceStore.setState({
      devices: [{ ...moved, organization_id: 'org-1' }],
      selectedDevice: { ...moved, organization_id: 'org-1' },
    });

    const ok = await useDeviceStore.getState().moveDeviceOrganization('d1', 'org-2');

    expect(ok).toBe(true);
    expect(mockPut).toHaveBeenCalledWith('/api/v1/devices/{id}/organization', {
      params: { path: { id: 'd1' } },
      body: { organization_id: 'org-2' },
    });
    expect(useDeviceStore.getState().devices[0]?.organization_id).toBe('org-2');
    expect(useDeviceStore.getState().selectedDevice?.organization_id).toBe('org-2');
  });

  it('leaves both views alone when a move is refused', async () => {
    const before = { id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'h', os: 'linux', agent_version: '1', capabilities: [], status: 'online' as const, last_seen: '', created_at: '', updated_at: '' };
    mockPut.mockResolvedValue({ error: { error: 'organization not found' }, response: { ok: false, status: 404 } });
    useDeviceStore.setState({ devices: [before], selectedDevice: before });

    const ok = await useDeviceStore.getState().moveDeviceOrganization('d1', 'org-nope');

    expect(ok).toBe(false);
    expect(useDeviceStore.getState().devices[0]?.organization_id).toBe('org-1');
  });
});

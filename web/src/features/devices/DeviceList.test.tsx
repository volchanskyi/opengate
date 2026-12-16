import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { createMemoryRouter, RouterProvider } from 'react-router';
import { useDeviceStore } from './state/device-store';
import { useUpdateStore } from './state/update-store';
import { useInventoryStore } from './state/inventory-store';
import { useToastStore } from '../../lib/feedback/toast-store';
import { useOrganizationStore } from '../organizations';
import { NOT_ASSIGNED_SITE_ID } from './device-drag';
import { DeviceList } from './DeviceList';

vi.mock('../../lib/api', () => ({
  api: {
    GET: vi.fn().mockResolvedValue({ data: [], error: undefined }),
    POST: vi.fn().mockResolvedValue({ data: { id: 'new', name: 'New' }, error: undefined }),
    DELETE: vi.fn().mockResolvedValue({ error: undefined }),
  },
}));

// The store's own query action, which the narrowing tests run so the read they watch happens.
const { setDeviceQuery: storeSetDeviceQuery } = useDeviceStore.getState();

function renderDeviceList(initialEntry = '/devices') {
  const router = createMemoryRouter(
    [
      { path: '/devices', element: <DeviceList /> },
      { path: '/devices/:id', element: <p>Device Detail</p> },
    ],
    { initialEntries: [initialEntry] },
  );
  return render(<RouterProvider router={router} />);
}

describe('DeviceList', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useDeviceStore.setState({
      sites: [{ id: 'g1', organization_id: 'org-1', name: 'Site A', created_at: '', updated_at: '' }],
      devices: [],
      selectedSiteId: null,
      selectedDevice: null,
      isLoading: false,
      error: null,
      fetchSites: vi.fn(),
      fetchDevices: vi.fn(),
      setDeviceQuery: vi.fn(),
      refreshDevices: vi.fn(),
      fetchMoreDevices: vi.fn(),
      nextCursor: null,
      deviceTotal: null,
      deviceScopeTotal: null,
    });
    useUpdateStore.setState({ manifests: [], fetchManifests: vi.fn(), pushToFleet: vi.fn() });
    useInventoryStore.setState({ byDevice: new Map(), loading: new Map(), errors: new Map(), fetchInventory: vi.fn() });
  });

  it('shows welcome message when no devices exist', () => {
    renderDeviceList();
    expect(screen.getByText('Welcome to OpenGate')).toBeInTheDocument();
    expect(screen.getByText('Add Device')).toBeInTheDocument();
  });

  it('shows empty site message when site selected but empty', () => {
    useDeviceStore.setState({ selectedSiteId: 'g1' });
    renderDeviceList();
    expect(screen.getByText('No devices in this site')).toBeInTheDocument();
    expect(screen.getByText('Add Device')).toBeInTheDocument();
  });

  it('renders devices', () => {
    useDeviceStore.setState({
      devices: [
        { id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'host-1', os: 'linux', agent_version: '1.0.0', capabilities: [], status: 'online', last_seen: new Date().toISOString(), created_at: '', updated_at: '' },
        { id: 'd2', organization_id: 'org-1', site_id: 'g1', hostname: 'host-2', os: 'windows', agent_version: '', capabilities: [], status: 'offline', last_seen: new Date().toISOString(), created_at: '', updated_at: '' },
      ],
    });
    renderDeviceList();
    expect(screen.getByText('host-1')).toBeInTheDocument();
    expect(screen.getByText('host-2')).toBeInTheDocument();
  });

  it('lazily fetches inventory for the rendered devices', async () => {
    const fetchInventory = vi.fn();
    useInventoryStore.setState({ fetchInventory });
    useDeviceStore.setState({
      devices: [
        { id: 'd1', organization_id: 'org-1', site_id: 'g1', hostname: 'host-1', os: 'linux', agent_version: '1.0.0', capabilities: [], status: 'online', last_seen: new Date().toISOString(), created_at: '', updated_at: '' },
        { id: 'd2', organization_id: 'org-1', site_id: 'g1', hostname: 'host-2', os: 'windows', agent_version: '', capabilities: [], status: 'offline', last_seen: new Date().toISOString(), created_at: '', updated_at: '' },
      ],
    });
    renderDeviceList();
    await waitFor(() => {
      expect(fetchInventory).toHaveBeenCalledWith('d1');
      expect(fetchInventory).toHaveBeenCalledWith('d2');
    });
  });

  it('shows loading skeleton', () => {
    useDeviceStore.setState({ isLoading: true });
    renderDeviceList();
    const skeletons = document.querySelectorAll('.animate-pulse');
    expect(skeletons.length).toBeGreaterThan(0);
  });

  it('reads the sites and the first page of the grid on mount', () => {
    const fetchSites = vi.fn();
    const setDeviceQuery = vi.fn();
    useDeviceStore.setState({ fetchSites, setDeviceQuery });
    renderDeviceList();
    expect(fetchSites).toHaveBeenCalled();
    expect(setDeviceQuery).toHaveBeenCalledWith({ q: '', filter: {} });
  });

  it('reads the loaded pages again every 15 seconds', () => {
    vi.useFakeTimers();
    const refreshDevices = vi.fn();
    useDeviceStore.setState({ refreshDevices });
    renderDeviceList();

    expect(refreshDevices).not.toHaveBeenCalled();
    vi.advanceTimersByTime(15_000);
    expect(refreshDevices).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(15_000);
    expect(refreshDevices).toHaveBeenCalledTimes(2);

    vi.useRealTimers();
  });

  describe('search', () => {
    it('typing a search sends it to the server once typing pauses', async () => {
      const setDeviceQuery = vi.fn();
      useDeviceStore.setState({ setDeviceQuery });
      renderDeviceList();

      await userEvent.type(screen.getByPlaceholderText(/search/i), 'WEB');

      await waitFor(() => {
        expect(setDeviceQuery).toHaveBeenLastCalledWith({ q: 'WEB', filter: {} });
      });
    });

    it("shows the server's count of matches beside the count of the scope", async () => {
      useDeviceStore.setState({ deviceTotal: 3, deviceScopeTotal: 250 });
      renderDeviceList();

      await userEvent.type(screen.getByPlaceholderText(/search/i), 'web');

      expect(screen.getByText('3 of 250')).toBeInTheDocument();
    });

    it('shows search-no-match message when the server finds nothing', async () => {
      renderDeviceList();
      await userEvent.type(screen.getByPlaceholderText(/search/i), 'nonexistent-xyz');
      await waitFor(() => {
        expect(screen.getByText('No devices match your search')).toBeInTheDocument();
      });
    });
  });

  describe('more pages', () => {
    const cards = (n: number) => Array.from({ length: n }, (_, i) => ({
      id: 'd' + String(i), organization_id: 'org-1', site_id: 'g1', hostname: 'host-' + String(i), os: 'linux',
      agent_version: '1.0.0', capabilities: [], status: 'online' as const, last_seen: '', created_at: '', updated_at: '',
    }));

    it('asks for the next page once the grid shows the end of what it holds', async () => {
      const fetchMoreDevices = vi.fn();
      useDeviceStore.setState({ devices: cards(2), nextCursor: 'c1', fetchMoreDevices });
      renderDeviceList();
      await waitFor(() => { expect(fetchMoreDevices).toHaveBeenCalled(); });
    });

    it('asks for nothing more once the last page is read', () => {
      const fetchMoreDevices = vi.fn();
      useDeviceStore.setState({ devices: cards(2), nextCursor: null, fetchMoreDevices });
      renderDeviceList();
      expect(fetchMoreDevices).not.toHaveBeenCalled();
    });

    it('waits while the reader is far from the end', () => {
      const fetchMoreDevices = vi.fn();
      useDeviceStore.setState({ devices: cards(300), nextCursor: 'c1', fetchMoreDevices });
      renderDeviceList();
      expect(fetchMoreDevices).not.toHaveBeenCalled();
    });
  });

  describe('upgrade-all flow', () => {
    const linux = { version: '2.0.0', os: 'linux', arch: 'amd64', sha256: '', url: '', released_at: '', signed: true } as never;
    const windows = { version: '2.0.0', os: 'windows', arch: 'amd64', sha256: '', url: '', released_at: '', signed: true } as never;

    beforeEach(() => {
      useToastStore.setState({ toasts: [] });
      useUpdateStore.setState({ manifests: [linux, windows], fetchManifests: vi.fn(), pushToFleet: vi.fn().mockResolvedValue(3) });
    });

    it('shows Upgrade All Agents while the server holds a build', () => {
      renderDeviceList();
      expect(screen.getByRole('button', { name: 'Upgrade All Agents' })).toBeInTheDocument();
    });

    it('hides Upgrade All Agents when the server holds no build', () => {
      useUpdateStore.setState({ manifests: [] });
      renderDeviceList();
      expect(screen.queryByText(/Upgrade All/)).toBeNull();
    });

    it('sends one push per build, naming no machine', async () => {
      const pushToFleet = vi.fn().mockResolvedValue(3);
      useUpdateStore.setState({ pushToFleet });
      renderDeviceList();

      await userEvent.click(screen.getByText(/Upgrade All Agents/));

      expect(pushToFleet).toHaveBeenCalledTimes(2);
      expect(pushToFleet).toHaveBeenCalledWith(linux);
      expect(pushToFleet).toHaveBeenCalledWith(windows);
    });

    it('reports the machines the pushes reached', async () => {
      const addToast = vi.fn();
      useToastStore.setState({ addToast });
      renderDeviceList();
      await userEvent.click(screen.getByText(/Upgrade All Agents/));
      expect(addToast).toHaveBeenCalledWith('Upgrade pushed to 6 devices', 'success');
    });

    it('uses singular phrasing when exactly one machine is reached', async () => {
      const addToast = vi.fn();
      useToastStore.setState({ addToast });
      useUpdateStore.setState({ manifests: [linux], pushToFleet: vi.fn().mockResolvedValue(1) });
      renderDeviceList();
      await userEvent.click(screen.getByText(/Upgrade All Agents/));
      expect(addToast).toHaveBeenCalledWith('Upgrade pushed to 1 device', 'success');
    });

    it('names the builds whose push was refused', async () => {
      const addToast = vi.fn();
      useToastStore.setState({ addToast });
      useUpdateStore.setState({ pushToFleet: vi.fn().mockResolvedValueOnce(4).mockResolvedValueOnce(null) });
      renderDeviceList();
      await userEvent.click(screen.getByText(/Upgrade All Agents/));
      expect(addToast).toHaveBeenCalledWith('Upgrade pushed to 4 devices; windows/amd64 was refused', 'error');
    });

    it('flips to "Upgrading..." while the pushes are in flight', async () => {
      let resolve: (v: number) => void = () => undefined;
      useUpdateStore.setState({ manifests: [linux], pushToFleet: vi.fn().mockReturnValue(new Promise<number>((r) => { resolve = r; })) });
      renderDeviceList();
      await userEvent.click(screen.getByText(/Upgrade All Agents/));
      expect(await screen.findByText('Upgrading...')).toBeInTheDocument();
      const btn = screen.getByText('Upgrading...').closest('button') as HTMLButtonElement;
      expect(btn.disabled).toBe(true);
      resolve(1);
    });
  });

  describe('empty-state messaging', () => {
    it('uses different copy when filtering vs. browsing', async () => {
      renderDeviceList();
      const search = screen.getByPlaceholderText(/search/i);
      await userEvent.type(search, 'zzznomatch');
      await waitFor(() => {
        expect(screen.getByText('Try a different search term.')).toBeInTheDocument();
      });
      expect(screen.queryByText(/Download and install/)).toBeNull();
    });

    it('uses site-specific copy when a site is selected but empty', () => {
      useDeviceStore.setState({ selectedSiteId: 'g1', devices: [] });
      renderDeviceList();
      expect(screen.getByText('No devices in this site')).toBeInTheDocument();
      expect(screen.getByText('Download and install the agent to add devices.')).toBeInTheDocument();
    });

    it('uses welcome copy when no site is selected and no devices exist', () => {
      useDeviceStore.setState({ selectedSiteId: null, devices: [] });
      renderDeviceList();
      expect(screen.getByText('Welcome to OpenGate')).toBeInTheDocument();
      expect(screen.getByText('Select a site to filter devices, or add a new device to get started.')).toBeInTheDocument();
    });
  });

  describe('URL filter', () => {
    it.each([
      ['/devices?status=online', { status: 'online' }],
      ['/devices?status=offline', { status: 'offline' }],
      ['/devices?maintenance=true', { maintenance: true }],
      ['/devices?health=anomalous', { health: 'anomalous' }],
    ])('a dashboard link %s sends its filter to the server', (path, filter) => {
      const setDeviceQuery = vi.fn();
      useDeviceStore.setState({ setDeviceQuery });
      renderDeviceList(path);
      expect(setDeviceQuery).toHaveBeenCalledWith({ q: '', filter });
    });

    it('renders a removable filter chip describing the active filter', () => {
      renderDeviceList('/devices?status=online');
      const chip = screen.getByRole('button', { name: /clear filter/i });
      expect(chip).toBeInTheDocument();
      expect(chip).toHaveTextContent('Online');
    });

    it('clearing the chip asks the server for the unfiltered list', async () => {
      const setDeviceQuery = vi.fn();
      useDeviceStore.setState({ setDeviceQuery });
      renderDeviceList('/devices?status=online');
      await userEvent.click(screen.getByRole('button', { name: /clear filter/i }));
      expect(setDeviceQuery).toHaveBeenLastCalledWith({ q: '', filter: {} });
      expect(screen.queryByRole('button', { name: /clear filter/i })).toBeNull();
    });

    it('ignores a garbage filter param (no chip, no narrowing)', () => {
      const setDeviceQuery = vi.fn();
      useDeviceStore.setState({ setDeviceQuery });
      renderDeviceList('/devices?status=bogus');
      expect(setDeviceQuery).toHaveBeenCalledWith({ q: '', filter: {} });
      expect(screen.queryByRole('button', { name: /clear filter/i })).toBeNull();
    });
  });

  describe('virtualization', () => {
    it('windows a large device list (renders a subset, not every card)', () => {
      const many = Array.from({ length: 300 }, (_, i) => ({
        id: 'd' + String(i),
        organization_id: 'org-1', site_id: 'g1',
        hostname: 'host-' + String(i),
        os: 'linux',
        agent_version: '1.0.0',
        capabilities: [],
        status: 'online' as const,
        last_seen: '',
        created_at: '',
        updated_at: '',
      }));
      useDeviceStore.setState({ devices: many });
      renderDeviceList();

      expect(screen.getByText('host-0')).toBeInTheDocument();
      expect(screen.queryByText('host-299')).toBeNull();
      const renderedHostnames = document.querySelectorAll('h3');
      expect(renderedHostnames.length).toBeGreaterThan(0);
      expect(renderedHostnames.length).toBeLessThan(300);
    });
  });

  it('Device grid is hidden while isLoading is true', () => {
    useDeviceStore.setState({
      isLoading: true,
      devices: [
        { id: 'd', organization_id: 'org-1', site_id: 'g1', hostname: 'visible-host', os: 'linux', agent_version: '1.0.0', capabilities: [], status: 'online', last_seen: '', created_at: '', updated_at: '' },
      ],
    });
    renderDeviceList();
    expect(screen.queryByText('visible-host')).toBeNull();
  });

  describe('virtualized grid layout', () => {
    function makeDevices(n: number) {
      return Array.from({ length: n }, (_, i) => ({
        id: 'd' + String(i),
        organization_id: 'org-1', site_id: 'g1',
        hostname: 'host-' + String(i),
        os: 'linux',
        agent_version: '1.0.0',
        capabilities: [],
        status: 'online' as const,
        last_seen: '',
        created_at: '',
        updated_at: '',
      }));
    }

    it('lays out cards in 3 responsive columns and ceil(n/columns) rows at desktop width', () => {
      useDeviceStore.setState({ devices: makeDevices(6) });
      renderDeviceList();

      const firstRow = screen.getByText('host-0').closest('div.grid.gap-4') as HTMLElement;
      expect(firstRow).not.toBeNull();
      expect(firstRow).toHaveStyle({ gridTemplateColumns: 'repeat(3, minmax(0, 1fr))' });
      expect(within(firstRow).getByText('host-0')).toBeInTheDocument();
      expect(within(firstRow).getByText('host-2')).toBeInTheDocument();
      expect(within(firstRow).queryByText('host-3')).toBeNull();

      const container = firstRow.parentElement as HTMLElement;
      const rows = container.querySelectorAll(':scope > div.grid.gap-4');
      expect(rows).toHaveLength(2);
    });

    it('absolutely positions each virtual row by translateY inside a relative, sized container', () => {
      useDeviceStore.setState({ devices: makeDevices(6) });
      renderDeviceList();

      const firstRow = screen.getByText('host-0').closest('div.grid.gap-4') as HTMLElement;
      const container = firstRow.parentElement as HTMLElement;

      expect(container).toHaveStyle({ position: 'relative', width: '100%' });
      expect(Number.parseFloat(container.style.height)).toBeGreaterThan(0);

      expect(firstRow).toHaveStyle({
        position: 'absolute',
        width: '100%',
        transform: 'translateY(0px)',
      });
    });

    it('drops to 2 columns at the md breakpoint (>= is inclusive; > would fall through to 1)', () => {
      const originalRect = Element.prototype.getBoundingClientRect;
      try {
        Element.prototype.getBoundingClientRect = () =>
          ({ width: 768, height: 800, top: 0, left: 0, right: 768, bottom: 800, x: 0, y: 0, toJSON: () => ({}) }) as DOMRect;
        useDeviceStore.setState({ devices: makeDevices(2) });
        renderDeviceList();
        const firstRow = screen.getByText('host-0').closest('div.grid.gap-4') as HTMLElement;
        expect(firstRow).toHaveStyle({ gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' });
      } finally {
        Element.prototype.getBoundingClientRect = originalRect;
      }
    });

    describe('sizing the grid', () => {
      class RecordingObserver {
        static instances: RecordingObserver[] = [];
        readonly targets = new Set<Element>();
        disconnected = false;
        private readonly callback: ResizeObserverCallback;
        constructor(callback: ResizeObserverCallback) {
          this.callback = callback;
          RecordingObserver.instances.push(this);
        }
        observe(target: Element) { this.targets.add(target); }
        unobserve(target: Element) { this.targets.delete(target); }
        disconnect() { this.disconnected = true; }
        static resize(target: Element) {
          for (const observer of RecordingObserver.instances) {
            if (!observer.targets.has(target)) continue;
            observer.callback(
              [{ target, contentRect: target.getBoundingClientRect() } as unknown as ResizeObserverEntry],
              observer as unknown as ResizeObserver,
            );
          }
        }
      }

      const gridColumns = () =>
        (screen.getByText('host-0').closest('div.grid.gap-4') as HTMLElement).style.gridTemplateColumns;

      beforeEach(() => {
        RecordingObserver.instances = [];
        vi.stubGlobal('ResizeObserver', RecordingObserver);
        useDeviceStore.setState({ devices: makeDevices(2) });
      });

      afterEach(() => {
        vi.unstubAllGlobals();
      });

      it('measures itself on mount, before any resize is reported', () => {
        renderDeviceList();
        expect(gridColumns()).toBe('repeat(3, minmax(0, 1fr))');
      });

      it('follows its own width when it is resized', () => {
        renderDeviceList();
        const scrollParent = screen.getByText('host-0').closest('div.overflow-auto') as HTMLElement;
        const originalRect = Element.prototype.getBoundingClientRect;
        try {
          Element.prototype.getBoundingClientRect = () =>
            ({ width: 768, height: 800, top: 0, left: 0, right: 768, bottom: 800, x: 0, y: 0, toJSON: () => ({}) }) as DOMRect;
          act(() => { RecordingObserver.resize(scrollParent); });
          expect(gridColumns()).toBe('repeat(2, minmax(0, 1fr))');
        } finally {
          Element.prototype.getBoundingClientRect = originalRect;
        }
      });

      it('stops watching when it leaves', () => {
        const { unmount } = renderDeviceList();
        unmount();
        const watching = RecordingObserver.instances.filter((o) => o.targets.size > 0 && !o.disconnected);
        expect(watching).toEqual([]);
      });
    });
  });

  it('opening the list requests the update manifests', () => {
    const fetchManifests = vi.fn();
    useUpdateStore.setState({ manifests: [], fetchManifests });
    renderDeviceList();
    expect(fetchManifests).toHaveBeenCalledTimes(1);
  });
});

describe('DeviceList — what the grid is narrowed to', () => {
  const device = (id: string, hostname: string) => ({
    id, organization_id: 'org-1', site_id: 'g1', hostname, os: 'linux', agent_version: '1.0.0',
    capabilities: [], status: 'online' as const, last_seen: new Date().toISOString(), created_at: '', updated_at: '',
  });

  beforeEach(() => {
    vi.clearAllMocks();
    useOrganizationStore.setState({ selectedOrganizationId: 'org-1' });
    useDeviceStore.setState({
      sites: [{ id: 'g1', organization_id: 'org-1', name: 'Front Desk', created_at: '', updated_at: '' }],
      devices: [], selectedSiteId: null, isLoading: false, error: null,
      fetchSites: vi.fn(), fetchDevices: vi.fn(), setDeviceQuery: storeSetDeviceQuery,
      refreshDevices: vi.fn(), fetchMoreDevices: vi.fn(), deviceQuery: {},
    });
    useInventoryStore.setState({ byDevice: new Map(), loading: new Map(), errors: new Map(), fetchInventory: vi.fn() });
  });

  it('names the picked site on its very first read', () => {
    const fetchDevices = vi.fn();
    useDeviceStore.setState({ selectedSiteId: 'g1', fetchDevices });
    renderDeviceList();
    expect(fetchDevices).toHaveBeenCalledWith('g1');
    expect(fetchDevices).not.toHaveBeenCalledWith(undefined);
  });

  it('says so when no device is left without a site', () => {
    useDeviceStore.setState({ selectedSiteId: NOT_ASSIGNED_SITE_ID });
    renderDeviceList();
    expect(screen.getByText('No devices without a site')).toBeInTheDocument();
  });

  it('Show All Devices empties the site, the address-bar filter and the search together', async () => {
    const user = userEvent.setup();
    const selectSite = vi.fn((id: string | null) => { useDeviceStore.setState({ selectedSiteId: id }); });
    useDeviceStore.setState({ selectedSiteId: 'g1', selectSite, devices: [device('d1', 'web-01'), device('d2', 'db-01')] });
    renderDeviceList('/devices?status=offline');

    await user.type(screen.getByPlaceholderText('Search Devices...'), 'web');
    expect(screen.getByRole('button', { name: /Clear filter/ })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Show All Devices' }));

    expect(selectSite).toHaveBeenCalledWith(null);
    expect(screen.queryByRole('button', { name: /Clear filter/ })).toBeNull();
    expect(screen.getByPlaceholderText('Search Devices...')).toHaveValue('');
    expect(screen.getByRole('button', { name: 'Show All Devices' })).toBeDisabled();
  });

  it('keeps Show All Devices on screen but idle when every device is already shown', () => {
    renderDeviceList();
    expect(screen.getByRole('button', { name: 'Show All Devices' })).toBeDisabled();
  });

  it('a customer switch clears the picked site before the grid is read again', async () => {
    const fetchDevices = vi.fn();
    useDeviceStore.setState({ selectedSiteId: 'g1', fetchDevices });
    renderDeviceList();
    fetchDevices.mockClear();

    act(() => { useOrganizationStore.setState({ selectedOrganizationId: 'org-2' }); });

    await waitFor(() => { expect(fetchDevices).toHaveBeenCalled(); });
    expect(fetchDevices).toHaveBeenLastCalledWith(undefined);
    expect(useDeviceStore.getState().selectedSiteId).toBeNull();
  });
});

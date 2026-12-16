import { create } from 'zustand';
import { api } from '../../../lib/api';
import { apiAction } from '../../../state/api-action';
import { isTokenExpired, isTokenExhausted } from '../../../lib/token-status';
import type { components } from '../../../types/api';

type AgentManifest = components['schemas']['AgentManifest'];
type EnrollmentToken = components['schemas']['EnrollmentToken'];
type Site = components['schemas']['Site'];

interface UpdateState {
  manifests: AgentManifest[];
  enrollmentTokens: EnrollmentToken[];
  /** Every site of the tenant, which a new token may place its machines in. */
  tokenSites: Site[];
  isLoading: boolean;
  error: string | null;
  fetchManifests: () => Promise<void>;
  /** Pushes manifest's build to every connected machine of the tenant not on it, returning how
   * many it reached, or null when the push is refused. */
  pushToFleet: (manifest: AgentManifest) => Promise<number | null>;
  fetchEnrollmentTokens: () => Promise<void>;
  fetchTokenSites: () => Promise<void>;
  createEnrollmentToken: (body: components['schemas']['CreateEnrollmentTokenRequest']) => Promise<void>;
  deleteEnrollmentToken: (id: string) => Promise<void>;
  cleanupInactiveTokens: () => Promise<number>;
}

export const useUpdateStore = create<UpdateState>((set, get) => ({
  manifests: [],
  enrollmentTokens: [],
  tokenSites: [],
  isLoading: false,
  error: null,

  fetchManifests: async () => {
    const res = await apiAction(set, () => api.GET('/api/v1/updates/manifests'));
    if (res.ok) set({ manifests: res.data });
  },

  pushToFleet: async (manifest) => {
    const res = await apiAction(set, () =>
      api.POST('/api/v1/updates/push', {
        body: { version: manifest.version, os: manifest.os, arch: manifest.arch },
      }), false,
    );
    return res.ok ? res.data.pushed_count : null;
  },

  fetchEnrollmentTokens: async () => {
    const res = await apiAction(set, () => api.GET('/api/v1/enrollment-tokens'));
    if (res.ok) set({ enrollmentTokens: res.data });
  },

  fetchTokenSites: async () => {
    const res = await apiAction(set, () => api.GET('/api/v1/sites'));
    if (res.ok) set({ tokenSites: res.data });
  },

  createEnrollmentToken: async (body) => {
    const res = await apiAction(set, () =>
      api.POST('/api/v1/enrollment-tokens', { body }), false,
    );
    if (res.ok) await get().fetchEnrollmentTokens();
  },

  deleteEnrollmentToken: async (id) => {
    const res = await apiAction(set, () =>
      api.DELETE('/api/v1/enrollment-tokens/{id}', { params: { path: { id } } }), false,
    );
    if (res.ok) await get().fetchEnrollmentTokens();
  },

  cleanupInactiveTokens: async () => {
    const { enrollmentTokens } = get();
    const inactive = enrollmentTokens.filter(
      (t) => isTokenExpired(t.expires_at) || isTokenExhausted(t.max_uses, t.use_count),
    );
    let deleted = 0;
    for (const t of inactive) {
      const res = await apiAction(set, () =>
        api.DELETE('/api/v1/enrollment-tokens/{id}', { params: { path: { id: t.id } } }), false,
      );
      if (res.ok) deleted++;
    }
    await get().fetchEnrollmentTokens();
    return deleted;
  },
}));

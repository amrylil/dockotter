import { tr, trServer } from './i18n.svelte';
import type {
  ActiveContainer,
  ContainerInfo,
  ContainerSummary,
  CreateNodeResult,
  Deployment,
  DeployOptions,
  DirListResponse,
  DomainItem,
  DomainPayload,
  DomainPreview,
  DomainProvider,
  DomainProviderInfo,
  EnvVarItem,
  HealthInfo,
  HostMetrics,
  NodeInfo,
  PanelSettings,
  Project,
  ProjectPayload,
  Registry,
  RegistryPayload,
  RegistryTestResult,
  Release,
  SaveDomainProviderPayload,
  Target,
  TargetPayload,
  TwoFactorSetup,
  TwoFactorStatus,
  User,
} from './types';

export class ApiError extends Error {
  status: number;
  payload?: unknown;

  constructor(status: number, message: string, payload?: unknown) {
    super(message);
    this.status = status;
    this.payload = payload;
  }
}

/** Tells whether a login failed only because the two-factor code was missing. */
export function needsTwoFactorCode(err: unknown): boolean {
  const payload = err instanceof ApiError ? err.payload : null;
  return typeof payload === 'object' && payload !== null && 'two_factor_required' in payload;
}

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(fn: (() => void) | null) {
  unauthorizedHandler = fn;
}

export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  const isBodyPlain = !(init.body instanceof Blob) && !(init.body instanceof FormData);
  if (init.body && isBodyPlain && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(path, {
    ...init,
    headers,
    credentials: 'include',
  });

  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }

  if (!res.ok) throw failure(path, res.status, data);

  return data as T;
}

function failure(path: string, status: number, data: unknown): ApiError {
  if (status === 401 && !path.startsWith('/api/auth/login') && unauthorizedHandler) {
    unauthorizedHandler();
  }
  const msg =
    typeof data === 'object' && data !== null && 'error' in data && typeof (data as { error: unknown }).error === 'string'
      ? trServer((data as { error: string }).error)
      : tr('Request failed with status {status}', { status });
  return new ApiError(status, msg, data);
}

/** `deployment` is the first of `deployments`. */
interface StartedDeployments {
  deployment: Deployment;
  deployments: Deployment[];
}

export const api = {
  getSettings: () => apiFetch<{ settings: PanelSettings }>('/api/settings'),

  getHealth: () => apiFetch<HealthInfo>('/api/health'),

  /** Without a code it fails with needsTwoFactorCode() if the user has to send one. */
  login: (username: string, password: string, code: string) =>
    apiFetch<{ user: User }>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password, code }),
    }),

  logout: () =>
    apiFetch<{ status: string }>('/api/auth/logout', {
      method: 'POST',
    }),

  changePassword: (currentPassword: string, newPassword: string) =>
    apiFetch<{ status: string }>('/api/auth/password', {
      method: 'PUT',
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    }),

  createBackup: async (password: string, backupPassword: string): Promise<{ file: Blob; name: string }> => {
    const path = '/api/backup';
    const res = await fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify({ password, backup_password: backupPassword }),
    });
    if (!res.ok) throw failure(path, res.status, await res.json().catch(() => null));
    const name = /filename="([^"]+)"/.exec(res.headers.get('Content-Disposition') ?? '')?.[1];
    return { file: await res.blob(), name: name ?? 'dockotter.backup' };
  },

  /** Ends all sessions, including this one. */
  restoreBackup: (file: File, backupPassword: string, password: string) => {
    const form = new FormData();
    form.set('password', password);
    form.set('backup_password', backupPassword);
    form.set('file', file);
    return apiFetch<{ status: string; previous_data: string }>('/api/backup/restore', { method: 'POST', body: form });
  },

  getTwoFactor: () => apiFetch<{ two_factor: TwoFactorStatus }>('/api/auth/2fa'),

  setupTwoFactor: (password: string) =>
    apiFetch<{ setup: TwoFactorSetup }>('/api/auth/2fa/setup', {
      method: 'POST',
      body: JSON.stringify({ password }),
    }),

  enableTwoFactor: (code: string) =>
    apiFetch<{ recovery_codes: string[] }>('/api/auth/2fa/enable', {
      method: 'POST',
      body: JSON.stringify({ code }),
    }),

  disableTwoFactor: (password: string, code: string) =>
    apiFetch<{ status: string }>('/api/auth/2fa/disable', {
      method: 'POST',
      body: JSON.stringify({ password, code }),
    }),

  getMe: () => apiFetch<{ user: User }>('/api/auth/me'),

  getHostMetrics: (nodeId?: number) =>
    apiFetch<HostMetrics>(nodeId && nodeId > 1 ? `/api/host/metrics?node_id=${nodeId}` : '/api/host/metrics'),

  listContainers: (nodeId = 1) => apiFetch<{ containers: ActiveContainer[] }>(`/api/containers?node_id=${nodeId}`),

  listDirs: (path?: string, showHidden = false) => {
    const params = new URLSearchParams();
    if (path) params.set('path', path);
    if (showHidden) params.set('show_hidden', 'true');
    const qs = params.toString();
    return apiFetch<DirListResponse>(qs ? `/api/fs/dirs?${qs}` : '/api/fs/dirs');
  },

  createDir: (parentPath: string, name: string) =>
    apiFetch<{ name: string; path: string }>('/api/fs/dirs', {
      method: 'POST',
      body: JSON.stringify({ parent_path: parentPath, name }),
    }),

  listNodes: () => apiFetch<{ nodes: NodeInfo[] }>('/api/nodes'),

  /** An empty baseDir uses the folder of the panel. */
  createNode: (name: string, baseDir: string) =>
    apiFetch<CreateNodeResult>('/api/nodes', {
      method: 'POST',
      body: JSON.stringify({ name, base_dir: baseDir }),
    }),

  /** Also replaces the agent token, because the agent has to be installed again. */
  moveNodeBaseDir: (id: number, baseDir: string) =>
    apiFetch<CreateNodeResult>(`/api/nodes/${id}/base-dir`, {
      method: 'PUT',
      body: JSON.stringify({ base_dir: baseDir }),
    }),

  rotateNodeToken: (id: number | string) =>
    apiFetch<CreateNodeResult>(`/api/nodes/${id}/rotate-token`, {
      method: 'POST',
    }),

  deleteNode: (id: number | string) =>
    apiFetch<{ status: string }>(`/api/nodes/${id}`, {
      method: 'DELETE',
    }),

  getNodeMetrics: (id: number | string) => apiFetch<HostMetrics>(`/api/nodes/${id}/metrics`),

  listRegistries: () => apiFetch<{ registries: Registry[] }>('/api/registries'),

  createRegistry: (payload: RegistryPayload) =>
    apiFetch<{ registry: Registry }>('/api/registries', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateRegistry: (id: number | string, payload: RegistryPayload) =>
    apiFetch<{ registry: Registry }>(`/api/registries/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  deleteRegistry: (id: number | string) =>
    apiFetch<{ status: string }>(`/api/registries/${id}`, {
      method: 'DELETE',
    }),

  testRegistry: (id: number | string, nodeId: number) =>
    apiFetch<{ results: RegistryTestResult[] }>(`/api/registries/${id}/test`, {
      method: 'POST',
      body: JSON.stringify({ node_id: nodeId }),
    }),

  listDomainProviders: () => apiFetch<{ providers: DomainProviderInfo[] }>('/api/domains/providers'),

  saveDomainProvider: (provider: DomainProvider, payload: SaveDomainProviderPayload) =>
    apiFetch<{ provider: DomainProviderInfo }>(`/api/domains/providers/${provider}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  testDomainProvider: (provider: DomainProvider) =>
    apiFetch<{ ok: boolean; message: string }>(`/api/domains/providers/${provider}/test`, {
      method: 'POST',
    }),

  listDomains: (projectId?: number | string) =>
    apiFetch<{ domains: DomainItem[] }>(
      projectId !== undefined && projectId !== '' ? `/api/domains?project_id=${projectId}` : '/api/domains',
    ),

  createDomain: (payload: DomainPayload) =>
    apiFetch<{ domain: DomainItem; sync_error?: string }>('/api/domains', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateDomain: (id: number | string, payload: DomainPayload) =>
    apiFetch<{ domain: DomainItem; sync_error?: string }>(`/api/domains/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  syncDomain: (id: number | string) =>
    apiFetch<{ domain: DomainItem; sync_error?: string }>(`/api/domains/${id}/sync`, {
      method: 'POST',
    }),

  previewDomain: (id: number | string) => apiFetch<DomainPreview>(`/api/domains/${id}/preview`),

  deleteDomain: (id: number | string, force = false) =>
    apiFetch<{ status: string }>(`/api/domains/${id}${force ? '?force=true' : ''}`, {
      method: 'DELETE',
    }),

  listProjects: () => apiFetch<{ projects: Project[] }>('/api/projects'),

  getProject: (id: number | string) => apiFetch<{ project: Project }>(`/api/projects/${id}`),

  createProject: (payload: ProjectPayload) =>
    apiFetch<{ project: Project }>('/api/projects', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateProject: (id: number | string, payload: ProjectPayload) =>
    apiFetch<{ project: Project }>(`/api/projects/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  deleteProject: (id: number | string) =>
    apiFetch<{ status: string }>(`/api/projects/${id}`, {
      method: 'DELETE',
    }),

  projectAction: (id: number | string, action: 'start' | 'stop' | 'restart') =>
    apiFetch<{
      status: string;
      action: string;
      containers: ContainerInfo[];
      container_summary: ContainerSummary;
      output: string[];
    }>(`/api/projects/${id}/actions/${action}`, {
      method: 'POST',
    }),

  triggerDeploy: (id: number | string, options: DeployOptions = {}) =>
    apiFetch<StartedDeployments>(`/api/projects/${id}/deploy`, {
      method: 'POST',
      body: JSON.stringify(options),
    }),

  listReleases: (id: number | string, limit = 15, offset = 0) =>
    apiFetch<{ releases: Release[]; total: number; limit: number; offset: number }>(
      `/api/projects/${id}/releases?limit=${limit}&offset=${offset}`,
    ),

  retryRelease: (id: number) => apiFetch<StartedDeployments>(`/api/releases/${id}/retry`, { method: 'POST' }),

  rollbackRelease: (id: number) => apiFetch<StartedDeployments>(`/api/releases/${id}/rollback`, { method: 'POST' }),

  rollbackProject: (id: number | string, payload: { deployment_id?: number; image_tag?: string }) =>
    apiFetch<StartedDeployments>(`/api/projects/${id}/rollback`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  listDeployments: (id: number | string, limit = 20, offset = 0) =>
    apiFetch<{ deployments: Deployment[]; total: number; limit: number; offset: number }>(
      `/api/projects/${id}/deployments?limit=${limit}&offset=${offset}`,
    ),

  getDeployment: (id: number | string) => apiFetch<{ deployment: Deployment }>(`/api/deployments/${id}`),

  getProjectEnv: (id: number | string, reveal = true) =>
    apiFetch<{ env_vars: EnvVarItem[] }>(`/api/projects/${id}/env?reveal=${reveal ? 'true' : 'false'}`),

  putProjectEnv: (id: number | string, envVars: EnvVarItem[]) =>
    apiFetch<{ count: number; env_vars: EnvVarItem[] }>(`/api/projects/${id}/env`, {
      method: 'PUT',
      body: JSON.stringify({ env_vars: envVars }),
    }),

  listTargets: (projectId: number | string) =>
    apiFetch<{ targets: Target[] }>(`/api/projects/${projectId}/targets`),

  createTarget: (projectId: number | string, payload: TargetPayload) =>
    apiFetch<{ target: Target }>(`/api/projects/${projectId}/targets`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateTarget: (id: number | string, payload: TargetPayload) =>
    apiFetch<{ target: Target }>(`/api/targets/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  deleteTarget: (id: number | string) =>
    apiFetch<{ status: string }>(`/api/targets/${id}`, {
      method: 'DELETE',
    }),

  runMigration: (targetId: number) =>
    apiFetch<StartedDeployments>(`/api/targets/${targetId}/migrate`, { method: 'POST' }),

  testTargetTunnel: (targetId: number) =>
    apiFetch<{ ok: boolean; message: string }>(`/api/targets/${targetId}/tunnel/test`, { method: 'POST' }),

  getTargetEnv: (id: number | string, reveal = true) =>
    apiFetch<{ env_vars: EnvVarItem[] }>(`/api/targets/${id}/env?reveal=${reveal ? 'true' : 'false'}`),

  putTargetEnv: (id: number | string, envVars: EnvVarItem[]) =>
    apiFetch<{ count: number; env_vars: EnvVarItem[] }>(`/api/targets/${id}/env`, {
      method: 'PUT',
      body: JSON.stringify({ env_vars: envVars }),
    }),

  initChunkUpload: (id: number | string, filename: string, totalSize: number, totalChunks: number) =>
    apiFetch<{ upload_id: string; total_chunks: number }>(`/api/projects/${id}/upload-image/init`, {
      method: 'POST',
      body: JSON.stringify({
        filename,
        total_size: totalSize,
        total_chunks: totalChunks,
      }),
    }),

  uploadChunk: (
    id: number | string,
    uploadId: string,
    index: number,
    chunk: Blob,
    signal?: AbortSignal,
  ) =>
    apiFetch<{ upload_id: string; index: number; received_chunks: number; total_chunks: number }>(
      `/api/projects/${id}/upload-image/${uploadId}/chunk/${index}`,
      {
        method: 'PUT',
        body: chunk,
        signal,
      },
    ),

  completeChunkUpload: (id: number | string, uploadId: string, signal?: AbortSignal) =>
    apiFetch<{ deployment: Deployment }>(`/api/projects/${id}/upload-image/${uploadId}/complete`, {
      method: 'POST',
      signal,
    }),
};

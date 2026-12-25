export type DeployMode = 'build' | 'pull' | 'upload';
export type LogParserType = 'plain' | 'laravel' | 'json';

export interface HealthInfo {
  status: string;
  database: string;
  version: string;
  commit: string;
  build_date: string;
}

export interface User {
  id: number;
  username: string;
  role: string;
  created_at: string;
}

export interface MemoryStats {
  used_bytes: number;
  total_bytes: number;
  used_percent: number;
}

export interface DiskStats {
  path: string;
  used_bytes: number;
  total_bytes: number;
  used_percent: number;
}

export interface HostMetrics {
  cpu_percent: number;
  cpu_cores: number;
  memory: MemoryStats;
  disk_root: DiskStats;
  disk_data: DiskStats;
  uptime_seconds: number;
  hostname: string;
  os: string;
  platform: string;
  arch: string;
  collected_at: string;
}

export interface PortBinding {
  ip?: string;
  private_port: number;
  public_port?: number;
  type: string;
}

export interface ContainerInfo {
  id: string;
  short_id: string;
  name: string;
  service: string;
  image: string;
  state: string;
  status: string;
  ports: PortBinding[];
  created_at: string;
}

/** A container that is up on a node, whether or not Dockotter runs it. */
export interface ActiveContainer extends ContainerInfo {
  compose_project?: string;
  project: { id: number; name: string } | null;
}

export interface ContainerSummary {
  total: number;
  running: number;
  stopped: number;
  state: string;
}

export interface Project {
  id: number;
  name: string;
  slug: string;
  deploy_mode: DeployMode;
  work_dir: string;
  compose_file: string;
  git_repo_url: string;
  git_branch: string;
  has_git_token: boolean;
  webhook_secret: string;
  registry_url: string;
  registry_user: string;
  has_registry_pass: boolean;
  /** 0 uses the login stored on the project itself. */
  registry_id: number;
  image_ref: string;
  /** Whether deployments send the Compose file of the repository to the servers. */
  compose_from_git: boolean;
  /** Compose service and command that migrate the database. Both are empty if there is none. */
  migrate_service: string;
  migrate_command: string;
  custom_log_path: string;
  log_parser_type: LogParserType;
  node_id: number;
  status: string;
  containers: ContainerInfo[];
  container_summary: ContainerSummary;
  created_at: string;
  updated_at: string;
}

export interface ProjectPayload {
  name: string;
  slug?: string;
  deploy_mode: DeployMode;
  work_dir: string;
  compose_file?: string;
  git_repo_url?: string;
  git_branch?: string;
  git_token?: string;
  clear_git_token?: boolean;
  registry_url?: string;
  registry_user?: string;
  registry_pass?: string;
  clear_registry_pass?: boolean;
  registry_id?: number;
  image_ref?: string;
  compose_from_git?: boolean;
  migrate_service?: string;
  migrate_command?: string;
  custom_log_path?: string;
  log_parser_type?: LogParserType;
  node_id?: number;
  rotate_webhook_secret?: boolean;
}

export interface NodeInfo {
  id: number;
  name: string;
  is_local: boolean;
  status: string;
  last_seen_at?: string;
  agent_version?: string;
  /** All apps on the server are in this folder. */
  base_dir: string;
}

export interface PanelSettings {
  /** Internet address of webhooks and agents. Empty if it is the address of the panel itself. */
  public_url: string;
}

export interface TwoFactorStatus {
  enabled: boolean;
  recovery_codes_left: number;
}

export interface TwoFactorSetup {
  secret: string;
  /** otpauth:// address for the QR code. */
  uri: string;
}

export interface CreateNodeResult {
  node: NodeInfo;
  agent_token: string;
  install_command: string;
}

export type DomainProvider = 'cloudflare' | 'caddy' | 'nginx';
export type DomainTLSMode = 'auto' | 'off' | 'custom';

export interface DomainProviderInfo {
  provider: DomainProvider;
  enabled: boolean;
  has_api_token?: boolean;
  account_id?: string;
  tunnel_id?: string;
  zone_id?: string;
  api_base_url?: string;
  sites_dir?: string;
  admin_url?: string;
  reload_cmd?: string;
  auto_reload?: boolean;
  default_ssl_cert?: string;
  default_ssl_key?: string;
  updated_at?: string;
}

export interface SaveDomainProviderPayload {
  enabled: boolean;
  api_token?: string;
  clear_api_token?: boolean;
  account_id?: string;
  tunnel_id?: string;
  zone_id?: string;
  api_base_url?: string;
  sites_dir?: string;
  admin_url?: string;
  reload_cmd?: string;
  auto_reload?: boolean;
  default_ssl_cert?: string;
  default_ssl_key?: string;
}

export interface DomainItem {
  id: number;
  project_id: number | null;
  project_name?: string;
  /** 0 is served by the panel's own tunnel or proxy. */
  target_id: number;
  target_name?: string;
  target_label: string;
  hostname: string;
  provider: DomainProvider;
  target_url: string;
  tls_mode: DomainTLSMode;
  websocket_enabled: boolean;
  sse_enabled: boolean;
  status: 'pending' | 'active' | 'error' | string;
  last_error?: string;
  provider_record_id?: string;
  created_at: string;
  updated_at: string;
}

export interface DomainPayload {
  project_id: number | null;
  target_id?: number;
  hostname: string;
  provider: DomainProvider;
  target_url: string;
  tls_mode: DomainTLSMode;
  websocket_enabled: boolean;
  sse_enabled: boolean;
}

export interface DomainPreview {
  provider: DomainProvider;
  format: string;
  target_path?: string;
  config_text: string;
}

export interface Registry {
  id: number;
  name: string;
  host: string;
  /** Used on the panel only. */
  push_user: string;
  has_push_token: boolean;
  /** Sent to every node that pulls. */
  pull_user: string;
  has_pull_token: boolean;
  project_count: number;
  created_at: string;
  updated_at: string;
}

/** An empty user removes that login; an empty token keeps the stored one. */
export interface RegistryPayload {
  name: string;
  host: string;
  push_user: string;
  push_token?: string;
  pull_user: string;
  pull_token?: string;
}

export interface RegistryTestResult {
  login: 'push' | 'pull';
  ok: boolean;
  error?: string;
}

/** manual: only on request. auto: on every deployment, before the new version starts. */
export type MigrateMode = 'off' | 'manual' | 'auto';

/** One place a project is deployed to. The primary target follows the project settings. */
export interface Target {
  id: number;
  project_id: number;
  name: string;
  node_id: number;
  branch: string;
  work_dir: string;
  compose_file: string;
  compose_name: string;
  migrate_mode: MigrateMode;
  /** Cloudflare Tunnel running on this server, and the zone of its domains. Empty uses the panel's own. */
  tunnel_id: string;
  zone_id: string;
  is_primary: boolean;
  /** Number of environment variables overridden for this target. */
  env_count: number;
  created_at: string;
  updated_at: string;
}

/** Fields left out keep their current value, or the project's value on a new target. */
export interface TargetPayload {
  name?: string;
  node_id?: number;
  branch?: string;
  work_dir?: string;
  compose_file?: string;
  compose_name?: string;
  migrate_mode?: MigrateMode;
  tunnel_id?: string;
  zone_id?: string;
}

export interface EnvVarItem {
  key: string;
  value: string;
  is_secret: boolean;
  updated_at?: string;
}

export type DeploymentStepStatus = 'pending' | 'running' | 'success' | 'warning' | 'failed' | 'skipped';

export interface DeploymentStep {
  name: string;
  status: DeploymentStepStatus;
  error?: string;
  started_at?: string;
  finished_at?: string;
}

export interface Deployment {
  id: number;
  project_id: number;
  /** 'build' builds the image of a release on the panel; it has no target. */
  kind: 'deploy' | 'build' | 'migrate';
  /** Absent on builds and once the target is deleted. */
  target_id?: number;
  target_name?: string;
  /** Absent on deployments recorded before releases existed. */
  release_id?: number;
  trigger_type: string;
  deploy_mode: DeployMode;
  commit_hash?: string;
  commit_message?: string;
  image_tag?: string;
  status: string;
  log_file_path?: string;
  started_at: string;
  finished_at?: string;
  /** Absent on deployments recorded before steps existed, and while queued. */
  steps?: DeploymentStep[];
}

/** One push or deploy click, with every deployment it started, oldest first. */
export interface Release {
  /** 0 for a deployment recorded before releases existed. */
  id: number;
  project_id: number;
  trigger_type: string;
  branch?: string;
  commit_hash?: string;
  commit_message?: string;
  image_tag?: string;
  image?: string;
  created_at: string;
  deployments: Deployment[];
  /** Failed targets that a retry would deploy to. */
  retry_count: number;
  /** Targets that rolling back to this release would change. */
  rollback_count: number;
}

export interface DeployOptions {
  image_tag?: string;
  /** Deploys to every target that follows this branch. */
  branch?: string;
  target_ids?: number[];
}

export interface LogEvent {
  timestamp?: string;
  stream?: string;
  env?: string;
  level?: string;
  message: string;
  stacktrace?: string;
  is_error: boolean;
}

export interface DirEntry {
  name: string;
  path: string;
  has_compose: boolean;
  compose_file?: string;
}

export interface DirListResponse {
  base_dir: string;
  current_path: string;
  parent_path?: string;
  exists: boolean;
  compose_file?: string;
  entries: DirEntry[];
}

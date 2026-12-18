<script lang="ts">
  import StatusPill from '../components/StatusPill.svelte';
  import UploadModal from '../components/UploadModal.svelte';
  import { api } from '../lib/api';
  import { formatBytes, formatDateTime, formatUptime } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import type { DomainItem, HostMetrics, NodeInfo, Project } from '../lib/types';

  let metrics = $state<HostMetrics | null>(null);
  let projects = $state<Project[]>([]);
  let nodes = $state<NodeInfo[]>([]);
  let domains = $state<DomainItem[]>([]);
  let loading = $state(true);
  let search = $state('');
  let busyId = $state<number | null>(null);
  let uploadTarget = $state<Project | null>(null);
  let error = $state('');

  async function loadOverviewData() {
    try {
      const [projRes, nodeRes, domRes] = await Promise.all([
        api.listProjects(),
        api.listNodes().catch(() => ({ nodes: [] as NodeInfo[] })),
        api.listDomains().catch(() => ({ domains: [] as DomainItem[] })),
      ]);
      projects = projRes.projects ?? [];
      nodes = nodeRes.nodes ?? [];
      domains = domRes.domains ?? [];
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load workspace data';
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    let active = true;

    const loadMetrics = () => {
      api
        .getHostMetrics()
        .then((snap) => {
          if (active) metrics = snap;
        })
        .catch(() => {});
    };

    loadMetrics();
    void loadOverviewData();

    const timer = window.setInterval(loadMetrics, 4000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  });

  let nodeMap = $derived.by(() => {
    const map: Record<number, NodeInfo> = {};
    for (const n of nodes) {
      map[n.id] = n;
    }
    return map;
  });

  let onlineNodesCount = $derived(nodes.filter((n) => n.status === 'online').length);
  let activeDomainsCount = $derived(domains.filter((d) => d.status === 'active').length);

  let filtered = $derived.by(() => {
    const q = search.trim().toLowerCase();
    if (!q) return projects;
    return projects.filter(
      (p) =>
        p.name.toLowerCase().includes(q) ||
        p.slug.toLowerCase().includes(q) ||
        p.deploy_mode.toLowerCase().includes(q) ||
        (nodeMap[p.node_id]?.name.toLowerCase().includes(q) ?? false),
    );
  });

  async function handleQuickDeploy(proj: Project) {
    if (proj.deploy_mode === 'upload') {
      uploadTarget = proj;
      return;
    }
    busyId = proj.id;
    error = '';
    try {
      const res = await api.triggerDeploy(proj.id);
      router.navigate(`/projects/${proj.id}/logs?tab=build&deployment=${res.deployment.id}`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to trigger deployment';
    } finally {
      busyId = null;
    }
  }

  function goLink(e: MouseEvent, path: string) {
    e.preventDefault();
    router.navigate(path);
  }
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-end justify-between gap-4">
    <div class="space-y-1">
      <h1>Overview</h1>
      <p class="text-[14px] text-[var(--ink-secondary)]">
        Manage your Docker Compose stacks, host telemetry, and outbound worker nodes.
      </p>
    </div>
    <a
      href="/projects/new"
      onclick={(e) => goLink(e, '/projects/new')}
      class="inline-flex items-center rounded-md bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] transition-colors duration-150"
    >
      Add a project
    </a>
  </div>

  {#if error}
    <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-2.5 text-[13px] text-[var(--status-err-fg)]">
      {error}
    </div>
  {/if}

  <div class="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
    <!-- Left Primary Workspace (8 cols) -->
    <div class="lg:col-span-8 space-y-6">
      <!-- Host Telemetry Card -->
      <section aria-label="Host telemetry" class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
        <div class="px-5 py-3 border-b border-[var(--border)] flex items-center justify-between gap-2">
          <h2>Host telemetry</h2>
          <span class="font-mono text-[13px] text-[var(--ink-muted)] truncate">
            {metrics ? `${metrics.hostname} (${metrics.arch})` : 'Collecting...'}
          </span>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-4 divide-y sm:divide-y-0 sm:divide-x divide-[var(--border)]">
          <div class="p-4 space-y-2">
            <div class="text-[13px] text-[var(--ink-secondary)]">CPU load</div>
            <div class="text-[22px] font-semibold text-[var(--ink-primary)] tabular-nums">
              {metrics ? `${metrics.cpu_percent.toFixed(1)}%` : '-'}
            </div>
            <div class="h-1 w-full rounded-full bg-[var(--bg-subtle)] overflow-hidden">
              <div
                class="h-full bg-[var(--accent)] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
                style="width: {Math.max(0, Math.min(100, metrics?.cpu_percent ?? 0))}%"
              ></div>
            </div>
            <div class="text-[13px] text-[var(--ink-muted)] tabular-nums">
              {metrics ? `${metrics.cpu_cores} cores` : 'Measuring'}
            </div>
          </div>

          <div class="p-4 space-y-2">
            <div class="text-[13px] text-[var(--ink-secondary)]">Memory</div>
            <div class="text-[22px] font-semibold text-[var(--ink-primary)] tabular-nums">
              {metrics ? `${metrics.memory.used_percent.toFixed(1)}%` : '-'}
            </div>
            <div class="h-1 w-full rounded-full bg-[var(--bg-subtle)] overflow-hidden">
              <div
                class="h-full bg-[var(--status-ok-dot)] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
                style="width: {Math.max(0, Math.min(100, metrics?.memory.used_percent ?? 0))}%"
              ></div>
            </div>
            <div class="text-[13px] text-[var(--ink-muted)] tabular-nums truncate">
              {metrics ? `${formatBytes(metrics.memory.used_bytes)} / ${formatBytes(metrics.memory.total_bytes)}` : 'Measuring'}
            </div>
          </div>

          <div class="p-4 space-y-2">
            <div class="text-[13px] text-[var(--ink-secondary)]">Root disk</div>
            <div class="text-[22px] font-semibold text-[var(--ink-primary)] tabular-nums">
              {metrics ? `${metrics.disk_root.used_percent.toFixed(1)}%` : '-'}
            </div>
            <div class="h-1 w-full rounded-full bg-[var(--bg-subtle)] overflow-hidden">
              <div
                class="h-full bg-[var(--ink-secondary)] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
                style="width: {Math.max(0, Math.min(100, metrics?.disk_root.used_percent ?? 0))}%"
              ></div>
            </div>
            <div class="text-[13px] text-[var(--ink-muted)] tabular-nums truncate">
              {metrics ? `${formatBytes(metrics.disk_root.used_bytes)} / ${formatBytes(metrics.disk_root.total_bytes)}` : 'Measuring'}
            </div>
          </div>

          <div class="p-4 space-y-2">
            <div class="text-[13px] text-[var(--ink-secondary)]">Uptime</div>
            <div class="text-[22px] font-semibold text-[var(--ink-primary)] tabular-nums">
              {metrics ? formatUptime(metrics.uptime_seconds) : '-'}
            </div>
            <div class="h-1 w-full rounded-full bg-[var(--bg-subtle)] overflow-hidden">
              <div class="h-full bg-[var(--status-ok-dot)] w-full"></div>
            </div>
            <div class="text-[13px] text-[var(--ink-muted)] truncate">
              {metrics ? (metrics.platform || metrics.os) : 'Measuring'}
            </div>
          </div>
        </div>
      </section>

      <!-- Projects Table Card (Cloudflare Websites list style) -->
      <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
        <div class="px-5 py-3.5 border-b border-[var(--border)] flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-baseline gap-2">
            <h2>Projects</h2>
            <span class="text-[13px] text-[var(--ink-muted)] tabular-nums">({projects.length})</span>
          </div>

          <input
            type="text"
            bind:value={search}
            placeholder="Search your projects..."
            class="rounded-md border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none w-full sm:w-64"
          />
        </div>

        {#if loading}
          <div class="p-8 text-center text-[14px] text-[var(--ink-secondary)]">Loading projects...</div>
        {:else if filtered.length === 0}
          <div class="p-10 text-center space-y-3">
            <p class="text-[14px] text-[var(--ink-secondary)]">
              {projects.length === 0 ? 'No projects added to this server yet.' : 'No projects match your filter.'}
            </p>
            {#if projects.length === 0}
              <a
                href="/projects/new"
                onclick={(e) => goLink(e, '/projects/new')}
                class="inline-flex items-center rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
              >
                Add your first project
              </a>
            {/if}
          </div>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full text-left border-collapse">
              <thead>
                <tr class="border-b border-[var(--border)] bg-[var(--bg-subtle)]/70 text-[13px] font-medium text-[var(--ink-secondary)]">
                  <th class="px-5 py-2.5">Project</th>
                  <th class="px-4 py-2.5">Node &amp; mode</th>
                  <th class="px-4 py-2.5">Status</th>
                  <th class="px-4 py-2.5">Containers</th>
                  <th class="px-5 py-2.5 text-right">Actions</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border)] text-[14px]">
                {#each filtered as proj (proj.id)}
                  <tr class="hover:bg-[var(--bg-page)] transition-colors duration-150">
                    <td class="px-5 py-3.5">
                      <a
                        href="/projects/{proj.id}"
                        onclick={(e) => goLink(e, `/projects/${proj.id}`)}
                        class="font-semibold text-[var(--accent)] hover:underline"
                      >
                        {proj.name}
                      </a>
                      <div class="font-mono text-[13px] text-[var(--ink-muted)]">
                        {proj.slug} · updated {formatDateTime(proj.updated_at)}
                      </div>
                    </td>
                    <td class="px-4 py-3.5 text-[13px] text-[var(--ink-secondary)] whitespace-nowrap">
                      <div class="font-medium text-[var(--ink-primary)]">
                        {nodeMap[proj.node_id]?.name ?? `node-${proj.node_id}`}
                      </div>
                      <div class="font-mono text-[var(--ink-muted)]">{proj.deploy_mode}</div>
                    </td>
                    <td class="px-4 py-3.5">
                      <StatusPill status={proj.status} />
                    </td>
                    <td class="px-4 py-3.5 text-[13px] text-[var(--ink-secondary)] tabular-nums whitespace-nowrap">
                      <span class="font-semibold text-[var(--ink-primary)]">
                        {proj.container_summary?.running ?? 0}/{proj.container_summary?.total ?? 0}
                      </span>
                      up
                    </td>
                    <td class="px-5 py-3.5 text-right whitespace-nowrap space-x-2">
                      <button
                        type="button"
                        disabled={busyId === proj.id}
                        onclick={() => handleQuickDeploy(proj)}
                        class="rounded-md border border-[var(--accent)]/35 bg-[var(--accent-tint)] px-3 py-1 text-[13px] font-medium text-[var(--accent)] hover:bg-[var(--accent-solid)] hover:text-white disabled:opacity-45 transition-colors duration-150"
                      >
                        {#if proj.deploy_mode === 'upload'}
                          Upload
                        {:else if busyId === proj.id}
                          Queueing...
                        {:else}
                          Deploy
                        {/if}
                      </button>
                      <a
                        href="/projects/{proj.id}/logs"
                        onclick={(e) => goLink(e, `/projects/${proj.id}/logs`)}
                        class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
                      >
                        Logs
                      </a>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </section>
    </div>

    <!-- Right Contextual Rail (4 cols, Cloudflare Quick Actions & Details look) -->
    <aside class="lg:col-span-4 space-y-6">
      <!-- Quick Actions -->
      <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
        <div class="px-5 py-3 border-b border-[var(--border)]">
          <h2>Quick actions</h2>
        </div>
        <div class="divide-y divide-[var(--border)]">
          {#each [
            { href: '/projects/new', title: 'Add a project', desc: 'Configure build, pull, or air-gapped tarball deploy' },
            { href: '/domains', title: 'Attach a domain', desc: 'Route Cloudflare Tunnel, Caddy, or Nginx HTTPS' },
            { href: '/nodes', title: 'Register worker node', desc: 'Connect another server via outbound WebSocket' },
          ] as act (act.href)}
            <a
              href={act.href}
              onclick={(e) => goLink(e, act.href)}
              class="flex items-center justify-between gap-3 px-5 py-3.5 hover:bg-[var(--bg-page)] transition-colors duration-150"
            >
              <div>
                <div class="text-[14px] font-medium text-[var(--accent)]">{act.title}</div>
                <div class="text-[13px] text-[var(--ink-secondary)]">{act.desc}</div>
              </div>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--ink-muted)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                <path d="m9 18 6-6-6-6" />
              </svg>
            </a>
          {/each}
        </div>
      </section>

      <!-- Account & Cluster Summary -->
      <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
        <div class="px-5 py-3 border-b border-[var(--border)]">
          <h2>Cluster summary</h2>
        </div>
        <dl class="divide-y divide-[var(--border)] text-[13px]">
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-[var(--ink-secondary)]">Managed projects</dt>
            <dd class="font-semibold text-[var(--ink-primary)] tabular-nums">{projects.length}</dd>
          </div>
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-[var(--ink-secondary)]">Online nodes</dt>
            <dd class="font-semibold text-[var(--ink-primary)] tabular-nums">
              {onlineNodesCount} / {nodes.length || 1}
            </dd>
          </div>
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-[var(--ink-secondary)]">Active domains</dt>
            <dd class="font-semibold text-[var(--ink-primary)] tabular-nums">
              {activeDomainsCount} / {domains.length}
            </dd>
          </div>
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-[var(--ink-secondary)]">Host OS</dt>
            <dd class="font-mono text-[var(--ink-primary)] truncate">
              {metrics ? `${metrics.platform || metrics.os} (${metrics.arch})` : '-'}
            </dd>
          </div>
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-[var(--ink-secondary)]">Data volume</dt>
            <dd class="font-mono text-[var(--ink-primary)] tabular-nums">
              {metrics ? `${formatBytes(metrics.disk_data.used_bytes)} / ${formatBytes(metrics.disk_data.total_bytes)}` : '-'}
            </dd>
          </div>
        </dl>
      </section>
    </aside>
  </div>

  {#if uploadTarget}
    {@const activeUpload = uploadTarget}
    <UploadModal
      projectId={activeUpload.id}
      projectName={activeUpload.name}
      onClose={() => (uploadTarget = null)}
      onSuccess={(dep) => {
        const pid = activeUpload.id;
        uploadTarget = null;
        router.navigate(`/projects/${pid}/logs?tab=build&deployment=${dep.id}`);
      }}
    />
  {/if}
</div>

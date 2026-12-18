<script lang="ts">
  import StatusPill from '../components/StatusPill.svelte';
  import UploadModal from '../components/UploadModal.svelte';
  import { api } from '../lib/api';
  import { formatBytes, formatDateTime, formatUptime } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import type { HostMetrics, NodeInfo, Project } from '../lib/types';

  let metrics = $state<HostMetrics | null>(null);
  let projects = $state<Project[]>([]);
  let nodes = $state<NodeInfo[]>([]);
  let loading = $state(true);
  let search = $state('');
  let busyId = $state<number | null>(null);
  let uploadTarget = $state<Project | null>(null);
  let error = $state('');

  async function loadProjects() {
    try {
      const [projRes, nodeRes] = await Promise.all([
        api.listProjects(),
        api.listNodes().catch(() => ({ nodes: [] as NodeInfo[] })),
      ]);
      projects = projRes.projects ?? [];
      nodes = nodeRes.nodes ?? [];
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load projects';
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
    void loadProjects();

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
      <h1>Dashboard overview</h1>
      <p class="text-[14px] text-[var(--ink-secondary)]">
        Host resource telemetry and managed Docker Compose stacks across your nodes.
      </p>
    </div>
    <a
      href="/projects/new"
      onclick={(e) => goLink(e, '/projects/new')}
      class="sm:hidden inline-flex items-center rounded-lg bg-[var(--accent)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] transition-colors duration-150"
    >
      New project
    </a>
  </div>

  <!-- 4-Card Admin KPI Grid -->
  <section aria-label="Host telemetry" class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
    <div class="rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] p-4.5 space-y-2.5">
      <div class="flex items-center justify-between text-[13px] font-medium text-[var(--ink-secondary)]">
        <span>CPU load</span>
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--accent)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="4" y="4" width="16" height="16" rx="2" />
          <rect x="9" y="9" width="6" height="6" />
          <path d="M9 1v3M15 1v3M9 20v3M15 20v3M20 9h3M20 14h3M1 9h3M1 14h3" />
        </svg>
      </div>
      <div class="flex items-baseline justify-between gap-2 tabular-nums">
        <span class="text-[24px] font-semibold tracking-[-0.02em] text-[var(--ink-primary)]">
          {metrics ? `${metrics.cpu_percent.toFixed(1)}%` : '-'}
        </span>
        <span class="text-[13px] text-[var(--ink-muted)]">
          {metrics ? `${metrics.cpu_cores} cores` : 'Measuring'}
        </span>
      </div>
      <div class="h-1 w-full rounded-full bg-[var(--bg-subtle)] overflow-hidden">
        <div
          class="h-full bg-[var(--accent)] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
          style="width: {Math.max(0, Math.min(100, metrics?.cpu_percent ?? 0))}%"
        ></div>
      </div>
    </div>

    <div class="rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] p-4.5 space-y-2.5">
      <div class="flex items-center justify-between text-[13px] font-medium text-[var(--ink-secondary)]">
        <span>Memory usage</span>
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#0e7c47" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M6 19v-3M10 19v-3M14 19v-3M18 19v-3M8 11V9M16 11V9M12 11V9M2 15h20M2 7a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v8H2V7Z" />
        </svg>
      </div>
      <div class="flex items-baseline justify-between gap-2 tabular-nums">
        <span class="text-[24px] font-semibold tracking-[-0.02em] text-[var(--ink-primary)]">
          {metrics ? `${metrics.memory.used_percent.toFixed(1)}%` : '-'}
        </span>
        <span class="text-[13px] text-[var(--ink-muted)] truncate">
          {metrics ? `${formatBytes(metrics.memory.used_bytes)} / ${formatBytes(metrics.memory.total_bytes)}` : 'Measuring'}
        </span>
      </div>
      <div class="h-1 w-full rounded-full bg-[var(--bg-subtle)] overflow-hidden">
        <div
          class="h-full bg-[#0e7c47] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
          style="width: {Math.max(0, Math.min(100, metrics?.memory.used_percent ?? 0))}%"
        ></div>
      </div>
    </div>

    <div class="rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] p-4.5 space-y-2.5">
      <div class="flex items-center justify-between text-[13px] font-medium text-[var(--ink-secondary)]">
        <span>Root disk</span>
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#475569" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <line x1="22" x2="2" y1="12" y2="12" />
          <path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z" />
        </svg>
      </div>
      <div class="flex items-baseline justify-between gap-2 tabular-nums">
        <span class="text-[24px] font-semibold tracking-[-0.02em] text-[var(--ink-primary)]">
          {metrics ? `${metrics.disk_root.used_percent.toFixed(1)}%` : '-'}
        </span>
        <span class="text-[13px] text-[var(--ink-muted)] truncate">
          {metrics ? `${formatBytes(metrics.disk_root.used_bytes)} / ${formatBytes(metrics.disk_root.total_bytes)}` : 'Measuring'}
        </span>
      </div>
      <div class="h-1 w-full rounded-full bg-[var(--bg-subtle)] overflow-hidden">
        <div
          class="h-full bg-[#475569] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
          style="width: {Math.max(0, Math.min(100, metrics?.disk_root.used_percent ?? 0))}%"
        ></div>
      </div>
    </div>

    <div class="rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] p-4.5 space-y-2.5">
      <div class="flex items-center justify-between text-[13px] font-medium text-[var(--ink-secondary)]">
        <span>Controller uptime</span>
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#0b57d0" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="2" y="2" width="20" height="8" rx="2" />
          <rect x="2" y="14" width="20" height="8" rx="2" />
          <path d="M6 6h.01M6 18h.01" />
        </svg>
      </div>
      <div class="flex items-baseline justify-between gap-2 tabular-nums">
        <span class="text-[24px] font-semibold tracking-[-0.02em] text-[var(--ink-primary)]">
          {metrics ? formatUptime(metrics.uptime_seconds) : '-'}
        </span>
        <span class="text-[13px] text-[var(--ink-muted)] truncate">
          {metrics ? `${metrics.os}/${metrics.arch}` : 'Measuring'}
        </span>
      </div>
      <div class="text-[13px] text-[var(--ink-secondary)] truncate">
        {metrics ? metrics.hostname : 'Waiting for host metrics'}
      </div>
    </div>
  </section>

  {#if error}
    <div class="rounded-lg border border-[#c62828]/30 bg-[#fdecec] px-4 py-2.5 text-[13px] text-[#c62828]">
      {error}
    </div>
  {/if}

  <!-- Projects Table Surface -->
  <section class="rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 border-b border-[var(--border)]">
      <div class="flex items-baseline gap-2.5">
        <h2>Managed projects</h2>
        <span class="text-[13px] text-[var(--ink-muted)] tabular-nums">({projects.length})</span>
      </div>

      <input
        type="text"
        bind:value={search}
        placeholder="Filter by name, slug, mode, or node..."
        class="rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none w-full sm:w-72"
      />
    </div>

    {#if loading}
      <div class="p-8 text-center text-[14px] text-[var(--ink-secondary)]">Loading projects...</div>
    {:else if filtered.length === 0}
      <div class="p-8 text-center space-y-3">
        <p class="text-[14px] text-[var(--ink-secondary)]">
          {projects.length === 0 ? 'No projects configured yet.' : 'No projects match your filter.'}
        </p>
        {#if projects.length === 0}
          <a
            href="/projects/new"
            onclick={(e) => goLink(e, '/projects/new')}
            class="inline-flex items-center rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3.5 py-2 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
          >
            Create first project
          </a>
        {/if}
      </div>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-[var(--border)] bg-[var(--bg-page)] text-[13px] font-medium text-[var(--ink-secondary)]">
              <th class="px-5 py-2.5">Project</th>
              <th class="px-4 py-2.5">Target &amp; mode</th>
              <th class="px-4 py-2.5">Status</th>
              <th class="px-4 py-2.5">Containers</th>
              <th class="px-4 py-2.5">Updated</th>
              <th class="px-5 py-2.5 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)] text-[14px]">
            {#each filtered as proj (proj.id)}
              <tr class="hover:bg-[var(--bg-page)]/70 transition-colors duration-150">
                <td class="px-5 py-3.5">
                  <a
                    href="/projects/{proj.id}"
                    onclick={(e) => goLink(e, `/projects/${proj.id}`)}
                    class="font-semibold text-[var(--ink-primary)] hover:text-[var(--accent)] transition-colors duration-150"
                  >
                    {proj.name}
                  </a>
                  <div class="font-mono text-[13px] text-[var(--ink-muted)]">{proj.slug}</div>
                </td>
                <td class="px-4 py-3.5 text-[13px] text-[var(--ink-secondary)] whitespace-nowrap">
                  <span class="font-medium text-[var(--ink-primary)]">
                    {nodeMap[proj.node_id]?.name ?? `node-${proj.node_id}`}
                  </span>
                  <span class="mx-1 text-[var(--ink-muted)]">/</span>
                  <span class="font-mono">{proj.deploy_mode}</span>
                </td>
                <td class="px-4 py-3.5">
                  <StatusPill status={proj.status} />
                </td>
                <td class="px-4 py-3.5 text-[13px] text-[var(--ink-secondary)] tabular-nums whitespace-nowrap">
                  <span class="font-medium text-[var(--ink-primary)]">
                    {proj.container_summary?.running ?? 0}/{proj.container_summary?.total ?? 0}
                  </span>
                  running
                </td>
                <td class="px-4 py-3.5 text-[13px] text-[var(--ink-secondary)] tabular-nums whitespace-nowrap">
                  {formatDateTime(proj.updated_at)}
                </td>
                <td class="px-5 py-3.5 text-right whitespace-nowrap">
                  <div class="inline-flex items-center gap-2">
                    <button
                      type="button"
                      disabled={busyId === proj.id}
                      onclick={() => handleQuickDeploy(proj)}
                      class="rounded-lg border border-[var(--accent)]/30 bg-[var(--accent-tint)] px-3 py-1.5 text-[13px] font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-white disabled:opacity-45 transition-colors duration-150"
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
                      class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
                    >
                      Logs
                    </a>
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>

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

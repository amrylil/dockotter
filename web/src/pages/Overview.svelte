<script lang="ts">
  import ActiveContainers from '../components/ActiveContainers.svelte';
  import Icon from '../components/Icon.svelte';
  import StatusPill from '../components/StatusPill.svelte';
  import UploadModal from '../components/UploadModal.svelte';
  import { api } from '../lib/api';
  import { formatBytes, formatDateTime, formatUptime } from '../lib/format';
  import { tr } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import type { DomainItem, HostMetrics, NodeInfo, Project } from '../lib/types';
  import { alert, btn, card, inputField } from '../lib/ui';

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
      error = err instanceof Error ? err.message : tr('Failed to load workspace data');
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
      error = err instanceof Error ? err.message : tr('Failed to trigger deployment');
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
      <h1>{tr('Overview')}</h1>
      <p class="text-sm text-body">
        {tr('Manage your Docker Compose stacks, host telemetry, and outbound worker nodes.')}
      </p>
    </div>
    <a
      href="/projects/new"
      onclick={(e) => goLink(e, '/projects/new')}
      class={btn('primary')}
    >
      {tr('Add a project')}
    </a>
  </div>

  {#if error}
    <div class="{alert('danger')} px-4 py-2.5">
      {error}
    </div>
  {/if}

  <div class="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
    <!-- Left Primary Workspace (8 cols) -->
    <div class="lg:col-span-8 space-y-6">
      <!-- Host Telemetry Card -->
      <section aria-label={tr('Host telemetry')} class="{card} overflow-hidden">
        <div class="px-5 py-3 border-b border-default flex items-center justify-between gap-2">
          <h2>{tr('Host telemetry')}</h2>
          <span class="font-mono text-sm text-body-subtle truncate">
            {metrics ? `${metrics.hostname} (${metrics.arch})` : tr('Collecting...')}
          </span>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-4 divide-y sm:divide-y-0 sm:divide-x divide-default">
          <div class="p-4 space-y-2">
            <div class="text-sm text-body">{tr('CPU load')}</div>
            <div class="text-2xl font-semibold text-heading tabular-nums">
              {metrics ? `${metrics.cpu_percent.toFixed(1)}%` : '-'}
            </div>
            <div class="h-1 w-full rounded-full bg-neutral-tertiary overflow-hidden">
              <div
                class="h-full bg-brand transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
                style="width: {Math.max(0, Math.min(100, metrics?.cpu_percent ?? 0))}%"
              ></div>
            </div>
            <div class="text-sm text-body-subtle tabular-nums">
              {metrics ? tr('{count} cores', { count: metrics.cpu_cores }) : tr('Measuring')}
            </div>
          </div>

          <div class="p-4 space-y-2">
            <div class="text-sm text-body">{tr('Memory')}</div>
            <div class="text-2xl font-semibold text-heading tabular-nums">
              {metrics ? `${metrics.memory.used_percent.toFixed(1)}%` : '-'}
            </div>
            <div class="h-1 w-full rounded-full bg-neutral-tertiary overflow-hidden">
              <div
                class="h-full bg-success transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
                style="width: {Math.max(0, Math.min(100, metrics?.memory.used_percent ?? 0))}%"
              ></div>
            </div>
            <div class="text-sm text-body-subtle tabular-nums truncate">
              {metrics ? `${formatBytes(metrics.memory.used_bytes)} / ${formatBytes(metrics.memory.total_bytes)}` : tr('Measuring')}
            </div>
          </div>

          <div class="p-4 space-y-2">
            <div class="text-sm text-body">{tr('Root disk')}</div>
            <div class="text-2xl font-semibold text-heading tabular-nums">
              {metrics ? `${metrics.disk_root.used_percent.toFixed(1)}%` : '-'}
            </div>
            <div class="h-1 w-full rounded-full bg-neutral-tertiary overflow-hidden">
              <div
                class="h-full bg-neutral-quaternary-medium transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]"
                style="width: {Math.max(0, Math.min(100, metrics?.disk_root.used_percent ?? 0))}%"
              ></div>
            </div>
            <div class="text-sm text-body-subtle tabular-nums truncate">
              {metrics ? `${formatBytes(metrics.disk_root.used_bytes)} / ${formatBytes(metrics.disk_root.total_bytes)}` : tr('Measuring')}
            </div>
          </div>

          <div class="p-4 space-y-2">
            <div class="text-sm text-body">{tr('Uptime')}</div>
            <div class="text-2xl font-semibold text-heading tabular-nums">
              {metrics ? formatUptime(metrics.uptime_seconds) : '-'}
            </div>
            <div class="h-1 w-full rounded-full bg-neutral-tertiary overflow-hidden">
              <div class="h-full bg-success w-full"></div>
            </div>
            <div class="text-sm text-body-subtle truncate">
              {metrics ? (metrics.platform || metrics.os) : tr('Measuring')}
            </div>
          </div>
        </div>
      </section>

      <!-- Projects Table Card (Cloudflare Websites list style) -->
      <section class="{card} overflow-hidden">
        <div class="px-5 py-3.5 border-b border-default flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-baseline gap-2">
            <h2>{tr('Projects')}</h2>
            <span class="text-sm text-body-subtle tabular-nums">({projects.length})</span>
          </div>

          <input
            type="text"
            bind:value={search}
            placeholder={tr('Search your projects...')}
            class="{inputField} w-full sm:w-64"
          />
        </div>

        {#if loading}
          <div class="p-8 text-center text-sm text-body">{tr('Loading projects...')}</div>
        {:else if filtered.length === 0}
          <div class="p-10 text-center space-y-3">
            <p class="text-sm text-body">
              {projects.length === 0 ? tr('No projects added to this server yet.') : tr('No projects match your filter.')}
            </p>
            {#if projects.length === 0}
              <a
                href="/projects/new"
                onclick={(e) => goLink(e, '/projects/new')}
                class={btn('secondary')}
              >
                {tr('Add your first project')}
              </a>
            {/if}
          </div>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full text-left border-collapse">
              <thead>
                <tr class="border-b border-default bg-neutral-secondary-medium text-sm font-medium text-body whitespace-nowrap">
                  <th class="px-5 py-2.5">{tr('Project')}</th>
                  <th class="px-4 py-2.5">{tr('Node & mode')}</th>
                  <th class="px-4 py-2.5">{tr('Status')}</th>
                  <th class="px-4 py-2.5">{tr('Containers')}</th>
                  <th class="px-5 py-2.5 text-right">{tr('Actions')}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-default text-sm">
                {#each filtered as proj (proj.id)}
                  <tr class="hover:bg-neutral-secondary">
                    <td class="px-5 py-3.5">
                      <a
                        href="/projects/{proj.id}"
                        onclick={(e) => goLink(e, `/projects/${proj.id}`)}
                        class="font-semibold text-fg-brand hover:underline"
                      >
                        {proj.name}
                      </a>
                      <div class="font-mono text-xs text-body">{proj.slug}</div>
                      <div class="text-xs text-body-subtle">{tr('Updated {time}', { time: formatDateTime(proj.updated_at) })}</div>
                    </td>
                    <td class="px-4 py-3.5 text-sm text-body whitespace-nowrap">
                      <div class="font-medium text-heading">
                        {nodeMap[proj.node_id]?.name ?? `node-${proj.node_id}`}
                      </div>
                      <div class="font-mono text-body-subtle">{proj.deploy_mode}</div>
                    </td>
                    <td class="px-4 py-3.5">
                      <StatusPill status={proj.status} />
                    </td>
                    <td class="px-4 py-3.5 text-sm text-body tabular-nums whitespace-nowrap">
                      <span class="font-semibold text-heading">
                        {proj.container_summary?.running ?? 0}/{proj.container_summary?.total ?? 0}
                      </span>
                      {tr('up')}
                    </td>
                    <td class="px-5 py-3.5 text-right whitespace-nowrap space-x-2">
                      <button
                        type="button"
                        disabled={busyId === proj.id}
                        onclick={() => handleQuickDeploy(proj)}
                        class={btn('brand-soft', 'xs')}
                      >
                        {#if proj.deploy_mode === 'upload'}
                          {tr('Upload')}
                        {:else if busyId === proj.id}
                          {tr('Queueing...')}
                        {:else}
                          {tr('Deploy')}
                        {/if}
                      </button>
                      <a
                        href="/projects/{proj.id}/logs"
                        onclick={(e) => goLink(e, `/projects/${proj.id}/logs`)}
                        class={btn('secondary', 'xs')}
                      >
                        {tr('Logs')}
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
      <section class="{card} overflow-hidden">
        <div class="px-5 py-3 border-b border-default">
          <h2>{tr('Quick actions')}</h2>
        </div>
        <div class="divide-y divide-default">
          {#each [
            { href: '/projects/new', title: tr('Add a project'), desc: tr('Configure build, pull, or air-gapped tarball deploy') },
            { href: '/domains', title: tr('Attach a domain'), desc: tr('Route Cloudflare Tunnel, Caddy, or Nginx HTTPS') },
            { href: '/nodes', title: tr('Register worker node'), desc: tr('Connect another server via outbound WebSocket') },
          ] as act (act.href)}
            <a
              href={act.href}
              onclick={(e) => goLink(e, act.href)}
              class="flex items-center justify-between gap-3 px-5 py-3.5 hover:bg-neutral-secondary"
            >
              <div>
                <div class="text-sm font-medium text-fg-brand">{act.title}</div>
                <div class="text-sm text-body">{act.desc}</div>
              </div>
              <Icon name="chevron-right" class="w-4 h-4 text-body-subtle" />
            </a>
          {/each}
        </div>
      </section>

      <!-- Account & Cluster Summary -->
      <section class="{card} overflow-hidden">
        <div class="px-5 py-3 border-b border-default">
          <h2>{tr('Cluster summary')}</h2>
        </div>
        <dl class="divide-y divide-default text-sm">
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-body">{tr('Managed projects')}</dt>
            <dd class="font-semibold text-heading tabular-nums">{projects.length}</dd>
          </div>
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-body">{tr('Online nodes')}</dt>
            <dd class="font-semibold text-heading tabular-nums">
              {onlineNodesCount} / {nodes.length || 1}
            </dd>
          </div>
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-body">{tr('Active domains')}</dt>
            <dd class="font-semibold text-heading tabular-nums">
              {activeDomainsCount} / {domains.length}
            </dd>
          </div>
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-body">{tr('Host OS')}</dt>
            <dd class="font-mono text-heading truncate">
              {metrics ? `${metrics.platform || metrics.os} (${metrics.arch})` : '-'}
            </dd>
          </div>
          <div class="px-5 py-3 flex items-center justify-between gap-2">
            <dt class="text-body">{tr('Data volume')}</dt>
            <dd class="font-mono text-heading tabular-nums">
              {metrics ? `${formatBytes(metrics.disk_data.used_bytes)} / ${formatBytes(metrics.disk_data.total_bytes)}` : '-'}
            </dd>
          </div>
        </dl>
      </section>
    </aside>
  </div>

  <ActiveContainers {nodes} />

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

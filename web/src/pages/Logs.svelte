<script lang="ts">
  import DeploymentPipeline from '../components/DeploymentPipeline.svelte';
  import TerminalLogViewer from '../components/TerminalLogViewer.svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import { SSEStream } from '../lib/sse.svelte';
  import type { Deployment, LogEvent, Project } from '../lib/types';

  type LogTab = 'build' | 'container' | 'applog';

  interface Props {
    projectId: string;
  }

  let { projectId }: Props = $props();

  let project = $state<Project | null>(null);
  let deployments = $state<Deployment[]>([]);
  let tab = $state<LogTab>('build');
  let selectedDepId = $state('');
  let activeDeployment = $state<Deployment | null>(null);
  let selectedContainerId = $state('');

  let filter = $state<'all' | 'error'>('all');
  let query = $state('');
  let paused = $state(false);
  let events = $state<LogEvent[]>([]);
  let loadError = $state('');
  let streamNonce = $state(0);

  let multiTarget = $derived(new Set(deployments.filter((d) => d.kind === 'deploy').map((d) => d.target_id)).size > 1);

  const sse = new SSEStream({
    onEvent: (ev) => {
      if (events.length >= 4000) {
        events = [...events.slice(events.length - 3999), ev];
      } else {
        events = [...events, ev];
      }
    },
  });

  // Sync URL query params into local state.
  $effect(() => {
    const paramTab = router.queryParam('tab');
    if (paramTab === 'build' || paramTab === 'container' || paramTab === 'applog') {
      tab = paramTab;
    }
    const paramDep = router.queryParam('deployment');
    if (paramDep) selectedDepId = paramDep;
    const paramCont = router.queryParam('container');
    if (paramCont) selectedContainerId = paramCont;
  });

  // Load project + deployments list when projectId changes.
  $effect(() => {
    if (!projectId) return;
    loadError = '';
    Promise.all([api.getProject(projectId), api.listDeployments(projectId, 50, 0)])
      .then(([projRes, depRes]) => {
        const proj = projRes.project;
        const deps = depRes.deployments ?? [];
        project = proj;
        deployments = deps;

        if (!(selectedDepId && deps.some((d) => String(d.id) === selectedDepId))) {
          selectedDepId = deps.length > 0 ? String(deps[0].id) : '';
        }

        const list = proj.containers ?? [];
        if (!(selectedContainerId && list.some((c) => c.short_id === selectedContainerId || c.id === selectedContainerId))) {
          selectedContainerId = list.length > 0 ? list[0].short_id : '';
        }
      })
      .catch((err) => {
        loadError = err instanceof Error ? err.message : 'Failed to load log targets';
      });
  });

  // Poll the selected deployment while it is active. The log stream may drop lines, so it cannot carry step status.
  $effect(() => {
    const id = selectedDepId;
    if (tab !== 'build' || !id) {
      activeDeployment = null;
      return;
    }
    let cancelled = false;
    let timer: number | undefined;

    async function poll() {
      let active = true;
      try {
        const { deployment } = await api.getDeployment(id);
        if (cancelled) return;
        activeDeployment = deployment;
        deployments = deployments.map((d) => (d.id === deployment.id ? deployment : d));
        active = deployment.status === 'pending' || deployment.status === 'running';
      } catch {
        // Transient failure: keep the last known state and retry.
      }
      if (active && !cancelled) timer = window.setTimeout(poll, 1500);
    }

    void poll();
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  });

  let sseUrl = $derived.by(() => {
    if (!projectId || !project) return null;

    const params = new URLSearchParams();
    params.set('filter', filter);

    if (tab === 'build') {
      if (!selectedDepId) return null;
      return `/api/deployments/${selectedDepId}/logs/stream?${params.toString()}`;
    }
    if (tab === 'container') {
      if (!selectedContainerId) return null;
      params.set('tail', '200');
      return `/api/projects/${projectId}/containers/${encodeURIComponent(selectedContainerId)}/logs/stream?${params.toString()}`;
    }
    if (!project.custom_log_path) return null;
    params.set('tail', '150');
    return `/api/projects/${projectId}/applog/stream?${params.toString()}`;
  });

  let prevUrl: string | null = null;
  $effect(() => {
    const url = sseUrl;
    const isPaused = paused;
    void streamNonce;

    if (url !== prevUrl) {
      events = [];
      prevUrl = url;
    }

    sse.connect(url, isPaused);
    return () => {
      sse.close();
    };
  });

  function switchTab(next: LogTab) {
    tab = next;
    paused = false;
    router.setQuery({ tab: next }, true);
  }

  function goSettings(e: MouseEvent) {
    e.preventDefault();
    router.navigate(`/projects/${projectId}/settings`);
  }
</script>

<div class="space-y-5">
  <div class="space-y-1">
    <h1>{project ? `Logs: ${project.name}` : 'Unified logs'}</h1>
    <p class="text-[14px] text-[var(--ink-secondary)]">
      Real-time Server-Sent Events stream for builds, containers, and application files.
    </p>
  </div>

  <!-- Cloudflare-style underline tab bar -->
  <div class="border-b border-[var(--border)] flex items-center gap-6" role="tablist" aria-label="Log source tabs">
    <button
      type="button"
      role="tab"
      aria-selected={tab === 'build'}
      onclick={() => switchTab('build')}
      class="-mb-px border-b-2 py-2.5 text-[14px] transition-colors duration-150 {tab === 'build'
        ? 'border-[var(--accent)] font-semibold text-[var(--accent)]'
        : 'border-transparent font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
    >
      Build logs
    </button>
    <button
      type="button"
      role="tab"
      aria-selected={tab === 'container'}
      onclick={() => switchTab('container')}
      class="-mb-px border-b-2 py-2.5 text-[14px] transition-colors duration-150 {tab === 'container'
        ? 'border-[var(--accent)] font-semibold text-[var(--accent)]'
        : 'border-transparent font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
    >
      Container logs
    </button>
    <button
      type="button"
      role="tab"
      aria-selected={tab === 'applog'}
      onclick={() => switchTab('applog')}
      class="-mb-px border-b-2 py-2.5 text-[14px] transition-colors duration-150 {tab === 'applog'
        ? 'border-[var(--accent)] font-semibold text-[var(--accent)]'
        : 'border-transparent font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
    >
      App logs
    </button>
  </div>

  {#if loadError}
    <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-2.5 text-[13px] text-[var(--status-err-fg)]">
      {loadError}
    </div>
  {/if}

  <!-- Target selector strip -->
  <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-4 py-3 text-[13px]">
    {#if tab === 'build'}
      <div class="flex flex-wrap items-center gap-3">
        <span class="font-medium text-[var(--ink-secondary)]">Deployment</span>
        {#if deployments.length === 0}
          <span class="text-[var(--ink-muted)]">No deployments recorded yet.</span>
        {:else}
          <select
            value={selectedDepId}
            onchange={(e) => {
              selectedDepId = e.currentTarget.value;
              router.setQuery({ deployment: selectedDepId }, true);
            }}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 font-mono text-[13px] text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
          >
            {#each deployments as d (d.id)}
              <option value={String(d.id)}>
                #{d.id}{d.kind === 'build' ? ' Build' : ''}{d.kind === 'migrate' ? ' Migration' : ''}{d.kind !== 'build' && multiTarget ? ` ${d.target_name ?? 'Deleted target'}` : ''} ({d.trigger_type} / {d.status}{d.commit_hash ? ` / ${d.commit_hash.slice(0, 7)}` : ''})
              </option>
            {/each}
          </select>
        {/if}
      </div>
    {:else if tab === 'container'}
      <div class="flex flex-wrap items-center gap-3">
        <span class="font-medium text-[var(--ink-secondary)]">Container target</span>
        {#if !project?.containers || project.containers.length === 0}
          <span class="text-[var(--ink-muted)]">No containers found for this project.</span>
        {:else}
          <select
            value={selectedContainerId}
            onchange={(e) => {
              selectedContainerId = e.currentTarget.value;
              router.setQuery({ container: selectedContainerId }, true);
            }}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 font-mono text-[13px] text-[var(--ink-primary)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
          >
            {#each project.containers as c (c.id)}
              <option value={c.short_id}>
                {c.name || c.short_id} ({c.service || 'service'} / {c.state})
              </option>
            {/each}
          </select>
        {/if}
      </div>
    {:else}
      <div class="flex flex-wrap items-center gap-3">
        <span class="font-medium text-[var(--ink-secondary)]">Application log path</span>
        {#if project?.custom_log_path}
          <code class="font-mono text-[13px] text-[var(--ink-primary)]">{project.custom_log_path}</code>
          <span class="text-[13px] text-[var(--ink-secondary)]">
            Parser: <strong class="font-mono text-[var(--ink-primary)]">{project.log_parser_type}</strong>
          </span>
        {:else}
          <span class="text-[var(--status-warn-fg)]">
            Custom log path is not configured.
            <a href="/projects/{projectId}/settings" onclick={goSettings} class="underline font-medium hover:text-[var(--ink-primary)]">
              Configure in Settings
            </a>
          </span>
        {/if}
      </div>
    {/if}
  </div>

  {#if tab === 'build' && activeDeployment && String(activeDeployment.id) === selectedDepId}
    <DeploymentPipeline deployment={activeDeployment} />
  {/if}

  <TerminalLogViewer
    {events}
    sseStatus={sse.status}
    {filter}
    onFilterChange={(next) => (filter = next)}
    {query}
    onQueryChange={(next) => (query = next)}
    {paused}
    onTogglePause={() => (paused = !paused)}
    onClear={() => (events = [])}
    onReconnect={() => {
      events = [];
      paused = false;
      streamNonce += 1;
    }}
    filenamePrefix={`${project?.slug || 'project'}-${tab}`}
  />
</div>

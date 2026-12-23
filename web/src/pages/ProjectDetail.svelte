<script lang="ts">
  import DeploymentMatrix from '../components/DeploymentMatrix.svelte';
  import StatusPill from '../components/StatusPill.svelte';
  import UploadModal from '../components/UploadModal.svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import type { Deployment, DeployOptions, DomainItem, Project, Release, Target } from '../lib/types';

  interface Props {
    projectId: string;
  }

  let { projectId }: Props = $props();

  let project = $state<Project | null>(null);
  let releases = $state<Release[]>([]);
  let targets = $state<Target[]>([]);
  let domains = $state<DomainItem[]>([]);
  let totalReleases = $state(0);
  let loading = $state(true);
  let busyAction = $state('');
  let imageTagInput = $state('');
  let showUpload = $state(false);
  /** What "Deploy now" reaches: "branch:<name>" or "target:<id>". Empty until the user picks something. */
  let deployScope = $state('');
  let rollbackTo = $state<{ deployment: Deployment } | { release: Release } | null>(null);
  let error = $state('');
  let notice = $state('');

  async function loadData(silent = false) {
    if (!projectId) return;
    if (!silent) loading = true;
    try {
      const [projRes, relRes, targetRes, domRes] = await Promise.all([
        api.getProject(projectId),
        api.listReleases(projectId),
        api.listTargets(projectId),
        api.listDomains(projectId).catch(() => ({ domains: [] as DomainItem[] })),
      ]);
      project = projRes.project;
      releases = relRes.releases;
      totalReleases = relRes.total;
      targets = targetRes.targets;
      domains = domRes.domains ?? [];
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load project';
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void projectId;
    let stopped = false;
    let timer: number | undefined;
    async function poll(silent: boolean) {
      await loadData(silent);
      if (stopped) return;
      const active = releases.some((r) => r.deployments.some((d) => d.status === 'pending' || d.status === 'running'));
      timer = window.setTimeout(() => void poll(true), active ? 2000 : 5000);
    }
    void poll(false);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  });

  let branches = $derived([...new Set(targets.map((t) => t.branch))]);

  function deployOptions(): DeployOptions {
    const options: DeployOptions = {};
    if (imageTagInput.trim()) options.image_tag = imageTagInput.trim();
    if (deployScope.startsWith('branch:')) options.branch = deployScope.slice('branch:'.length);
    if (deployScope.startsWith('target:')) options.target_ids = [Number(deployScope.slice('target:'.length))];
    return options;
  }

  /** One deployment opens its log; several are followed in the matrix. */
  async function followDeployments(started: Deployment[]) {
    if (started.length === 1) {
      router.navigate(`/projects/${projectId}/logs?tab=build&deployment=${started[0].id}`);
      return;
    }
    const count = started.filter((d) => d.kind === 'deploy').length;
    notice = `Deployment to ${count} ${count === 1 ? 'target' : 'targets'} started. Progress is shown in the deployment history below.`;
    busyAction = '';
    await loadData(true);
  }

  async function handleAction(action: 'start' | 'stop' | 'restart') {
    if (!projectId) return;
    busyAction = action;
    error = '';
    notice = '';
    try {
      const res = await api.projectAction(projectId, action);
      notice = `Action "${action}" finished (${res.status}).`;
      await loadData(true);
    } catch (err) {
      error = err instanceof Error ? err.message : `Failed to ${action} project`;
    } finally {
      busyAction = '';
    }
  }

  async function handleDeploy() {
    if (!projectId || !project) return;
    if (project.deploy_mode === 'upload') {
      showUpload = true;
      return;
    }
    busyAction = 'deploy';
    error = '';
    notice = '';
    try {
      await followDeployments((await api.triggerDeploy(projectId, deployOptions())).deployments);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to trigger deploy';
      busyAction = '';
    }
  }

  async function confirmRollback() {
    if (!projectId || !rollbackTo) return;
    const to = rollbackTo;
    busyAction = 'rollback';
    error = '';
    notice = '';
    try {
      const res =
        'release' in to
          ? await api.rollbackRelease(to.release.id)
          : await api.rollbackProject(projectId, { deployment_id: to.deployment.id });
      await followDeployments(res.deployments);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Rollback failed';
      busyAction = '';
    } finally {
      rollbackTo = null;
    }
  }

  async function handleRetry(release: Release) {
    busyAction = 'retry';
    error = '';
    notice = '';
    try {
      await followDeployments((await api.retryRelease(release.id)).deployments);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Retry failed';
      busyAction = '';
    }
  }

  function goLink(e: MouseEvent, path: string) {
    e.preventDefault();
    router.navigate(path);
  }
</script>

{#if loading}
  <div class="p-8 text-[14px] text-[var(--ink-secondary)]">Loading project detail...</div>
{:else if !project}
  <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-3 text-[14px] text-[var(--status-err-fg)]">
    {error || 'Project not found'}
  </div>
{:else}
  <div class="space-y-6">
    <!-- Zone Header & Primary Controls -->
    <div class="flex flex-col lg:flex-row lg:items-end justify-between gap-4">
      <div class="space-y-1">
        <div class="flex flex-wrap items-center gap-3">
          <h1>{project.name}</h1>
          <StatusPill status={project.status} />
        </div>
        <div class="font-mono text-[13px] text-[var(--ink-secondary)]">
          {project.slug} · {project.deploy_mode} · {project.work_dir}
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2.5">
        {#if project.deploy_mode === 'pull'}
          <input
            type="text"
            bind:value={imageTagInput}
            placeholder="Optional IMAGE_TAG"
            class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-2 font-mono text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] w-44 focus:border-[var(--accent)] focus:outline-none"
          />
        {/if}

        {#if targets.length > 1 && project.deploy_mode !== 'upload'}
          <select
            aria-label="Deploy to"
            value={deployScope || `branch:${targets[0].branch}`}
            onchange={(e) => (deployScope = e.currentTarget.value)}
            class="max-w-[220px] rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-2 text-[13px] text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
          >
            <optgroup label="Every target of a branch">
              {#each branches as b (b)}
                {@const count = targets.filter((t) => t.branch === b).length}
                <option value={`branch:${b}`}>{b} ({count} {count === 1 ? 'target' : 'targets'})</option>
              {/each}
            </optgroup>
            <optgroup label="One target">
              {#each targets as t (t.id)}
                <option value={`target:${t.id}`}>{t.name}</option>
              {/each}
            </optgroup>
          </select>
        {/if}

        <button
          type="button"
          disabled={busyAction !== ''}
          onclick={handleDeploy}
          class="rounded-md bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
        >
          {#if project.deploy_mode === 'upload'}
            Upload image
          {:else if busyAction === 'deploy'}
            Starting deploy...
          {:else}
            Deploy now
          {/if}
        </button>

        <div class="inline-flex rounded-md border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden divide-x divide-[var(--border)]" role="group" aria-label="Container stack actions">
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('start')}
            class="px-3 py-2 text-[13px] font-medium text-[var(--status-ok-fg)] hover:bg-[var(--status-ok-bg)] disabled:opacity-45 transition-colors duration-150"
          >
            Start
          </button>
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('stop')}
            class="px-3 py-2 text-[13px] font-medium text-[var(--status-err-fg)] hover:bg-[var(--status-err-bg)] disabled:opacity-45 transition-colors duration-150"
          >
            Stop
          </button>
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('restart')}
            class="px-3 py-2 text-[13px] font-medium text-[var(--status-warn-fg)] hover:bg-[var(--status-warn-bg)] disabled:opacity-45 transition-colors duration-150"
          >
            Restart
          </button>
        </div>
      </div>
    </div>

    {#if notice}
      <div class="rounded-lg border border-[var(--status-ok-border)] bg-[var(--status-ok-bg)] px-4 py-2.5 text-[13px] text-[var(--status-ok-fg)]">
        {notice}
      </div>
    {/if}
    {#if error}
      <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-2.5 text-[13px] text-[var(--status-err-fg)]">
        {error}
      </div>
    {/if}

    <div class="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
      <!-- Left Primary Column (8 cols) -->
      <div class="lg:col-span-8 space-y-6">
        <!-- Containers table -->
        <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
          <div class="px-5 py-3.5 border-b border-[var(--border)] flex items-center justify-between">
            <h2>Containers</h2>
            <span class="text-[13px] text-[var(--ink-secondary)] tabular-nums">
              {project.container_summary?.running ?? 0} running / {project.container_summary?.total ?? 0} total
            </span>
          </div>

          {#if !project.containers || project.containers.length === 0}
            <div class="p-6 text-center text-[14px] text-[var(--ink-muted)]">
              No containers found for Compose project <span class="font-mono">{project.slug}</span>.
            </div>
          {:else}
            <div class="overflow-x-auto">
              <table class="w-full text-left border-collapse">
                <thead>
                  <tr class="border-b border-[var(--border)] bg-[var(--bg-subtle)]/70 text-[13px] font-medium text-[var(--ink-secondary)]">
                    <th class="px-5 py-2.5">Name</th>
                    <th class="px-4 py-2.5">Image</th>
                    <th class="px-4 py-2.5">State</th>
                    <th class="px-4 py-2.5">Ports</th>
                    <th class="px-5 py-2.5 text-right">Logs</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-[var(--border)] text-[13px]">
                  {#each project.containers as c (c.id)}
                    <tr class="hover:bg-[var(--bg-page)] transition-colors duration-150">
                      <td class="px-5 py-3">
                        <div class="font-mono font-medium text-[var(--ink-primary)]">{c.name || c.short_id}</div>
                        <div class="font-mono text-[var(--ink-muted)]">{c.service || '-'}</div>
                      </td>
                      <td class="px-4 py-3 font-mono text-[var(--ink-secondary)] max-w-[200px] truncate">{c.image}</td>
                      <td class="px-4 py-3">
                        <StatusPill status={c.state} />
                      </td>
                      <td class="px-4 py-3 font-mono text-[var(--ink-secondary)] tabular-nums">
                        {c.ports && c.ports.length > 0
                          ? c.ports
                              .map((p) =>
                                p.public_port ? `${p.public_port}->${p.private_port}/${p.type}` : `${p.private_port}/${p.type}`,
                              )
                              .join(', ')
                          : '-'}
                      </td>
                      <td class="px-5 py-3 text-right">
                        <a
                          href="/projects/{project.id}/logs?tab=container&container={encodeURIComponent(c.short_id)}"
                          onclick={(e) =>
                            goLink(e, `/projects/${project!.id}/logs?tab=container&container=${encodeURIComponent(c.short_id)}`)}
                          class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[13px] font-medium text-[var(--accent)] hover:bg-[var(--accent-tint)] transition-colors duration-150"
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

      <!-- Right Zone Rail (4 cols) -->
      <aside class="lg:col-span-4 space-y-6">
        <!-- Quick Links -->
        <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
          <div class="px-5 py-3 border-b border-[var(--border)]">
            <h2>Quick actions</h2>
          </div>
          <div class="divide-y divide-[var(--border)]">
            {#each [
              { href: `/projects/${project.id}/logs`, title: 'Live logs', desc: 'Build, container, and file logs via SSE' },
              { href: `/projects/${project.id}/env`, title: 'Environment vault', desc: 'Edit AES-256-GCM encrypted .env keys' },
              { href: `/domains?project=${project.id}`, title: 'Attach domain', desc: 'Expose app via Cloudflare, Caddy, or Nginx' },
              { href: `/projects/${project.id}/settings`, title: 'Project settings', desc: 'Webhooks, git source, and target node' },
            ] as link (link.href)}
              <a
                href={link.href}
                onclick={(e) => goLink(e, link.href)}
                class="flex items-center justify-between gap-3 px-5 py-3 hover:bg-[var(--bg-page)] transition-colors duration-150"
              >
                <div>
                  <div class="text-[14px] font-medium text-[var(--accent)]">{link.title}</div>
                  <div class="text-[13px] text-[var(--ink-secondary)]">{link.desc}</div>
                </div>
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="var(--ink-muted)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <path d="m9 18 6-6-6-6" />
                </svg>
              </a>
            {/each}
          </div>
        </section>

        <!-- Attached Domains -->
        <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
          <div class="px-5 py-3 border-b border-[var(--border)] flex items-center justify-between">
            <h2>Attached domains</h2>
            <a
              href="/domains?project={project.id}"
              onclick={(e) => goLink(e, `/domains?project=${project!.id}`)}
              class="text-[13px] font-medium text-[var(--accent)] hover:underline"
            >
              Manage
            </a>
          </div>
          {#if domains.length === 0}
            <div class="p-5 text-[13px] text-[var(--ink-muted)]">No domains attached yet.</div>
          {:else}
            <div class="divide-y divide-[var(--border)]">
              {#each domains as d (d.id)}
                <div class="px-5 py-3 flex items-center justify-between gap-2 text-[13px]">
                  <div class="min-w-0">
                    <a
                      href="{d.tls_mode === 'off' ? 'http' : 'https'}://{d.hostname}"
                      target="_blank"
                      rel="noopener noreferrer"
                      class="font-mono font-semibold text-[var(--accent)] hover:underline block truncate"
                    >
                      {d.hostname}
                    </a>
                    <div class="text-[var(--ink-secondary)] truncate">
                      {#if d.target_name && targets.length > 1}{d.target_name}{/if}
                      <span class="font-mono">{d.target_url}</span>
                    </div>
                  </div>
                  <StatusPill status={d.status} />
                </div>
              {/each}
            </div>
          {/if}
        </section>

        <!-- Stack Configuration -->
        <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
          <div class="px-5 py-3 border-b border-[var(--border)]">
            <h2>Stack details</h2>
          </div>
          <dl class="divide-y divide-[var(--border)] text-[13px]">
            <div class="px-5 py-2.5 flex items-center justify-between gap-2">
              <dt class="text-[var(--ink-secondary)]">Slug</dt>
              <dd class="font-mono text-[var(--ink-primary)]">{project.slug}</dd>
            </div>
            <div class="px-5 py-2.5 flex items-center justify-between gap-2">
              <dt class="text-[var(--ink-secondary)]">Deploy mode</dt>
              <dd class="font-mono text-[var(--ink-primary)]">{project.deploy_mode}</dd>
            </div>
            <div class="px-5 py-2.5 flex items-center justify-between gap-2">
              <dt class="text-[var(--ink-secondary)]">Node ID</dt>
              <dd class="font-mono text-[var(--ink-primary)] tabular-nums">#{project.node_id}</dd>
            </div>
            <div class="px-5 py-2.5 space-y-0.5">
              <dt class="text-[var(--ink-secondary)]">Work directory</dt>
              <dd class="font-mono text-[var(--ink-primary)] break-all">{project.work_dir}</dd>
            </div>
            <div class="px-5 py-2.5 flex items-center justify-between gap-2">
              <dt class="text-[var(--ink-secondary)]">Compose file</dt>
              <dd class="font-mono text-[var(--ink-primary)]">{project.compose_file}</dd>
            </div>
          </dl>
        </section>
      </aside>
    </div>

    <!-- Deployments history -->
    <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
      <div class="px-5 py-3.5 border-b border-[var(--border)] flex items-center justify-between">
        <h2>Deployment history</h2>
        <span class="text-[13px] text-[var(--ink-muted)] tabular-nums">{totalReleases} recorded</span>
      </div>

      {#if releases.length === 0}
        <div class="p-6 text-center text-[14px] text-[var(--ink-muted)]">No deployments recorded yet.</div>
      {:else}
        <DeploymentMatrix
          projectId={project.id}
          {releases}
          showTargets={targets.length > 1}
          busy={busyAction !== ''}
          onRollback={(deployment) => (rollbackTo = { deployment })}
          onRollbackRelease={(release) => (rollbackTo = { release })}
          onRetry={(release) => void handleRetry(release)}
        />
      {/if}
    </section>

    {#if showUpload}
      <UploadModal
        projectId={project.id}
        projectName={project.name}
        onClose={() => (showUpload = false)}
        onSuccess={(dep) => {
          showUpload = false;
          router.navigate(`/projects/${project!.id}/logs?tab=build&deployment=${dep.id}`);
        }}
      />
    {/if}

    {#if rollbackTo}
      {@const version =
        'release' in rollbackTo
          ? rollbackTo.release.commit_hash?.slice(0, 8) || rollbackTo.release.image_tag
          : rollbackTo.deployment.commit_hash?.slice(0, 8) || rollbackTo.deployment.image_tag}
      <div
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
        role="dialog"
        aria-modal="true"
        aria-labelledby="rollback-title"
      >
        <div class="w-full max-w-md rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-5 shadow-xl space-y-4">
          <h2 id="rollback-title">Confirm rollback</h2>
          <p class="text-[14px] text-[var(--ink-secondary)]">
            Roll back
            {#if 'release' in rollbackTo}
              <strong class="text-[var(--ink-primary)]">{rollbackTo.release.rollback_count} targets</strong>
              of {project.name} to the version of this release
            {:else}
              <strong class="text-[var(--ink-primary)]">{project.name}</strong>
              {#if targets.length > 1 && rollbackTo.deployment.target_name}
                on <strong class="text-[var(--ink-primary)]">{rollbackTo.deployment.target_name}</strong>
              {/if}
              to deployment <span class="font-mono text-[var(--ink-primary)]">#{rollbackTo.deployment.id}</span>
            {/if}
            {#if version}(<span class="font-mono text-[var(--accent)] break-all">{version}</span>){/if}?
          </p>
          <div class="flex justify-end gap-2.5">
            <button
              type="button"
              onclick={() => (rollbackTo = null)}
              class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={busyAction === 'rollback'}
              onclick={confirmRollback}
              class="rounded-md bg-[#b46900] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[#965500] disabled:opacity-50 transition-colors duration-150"
            >
              {busyAction === 'rollback' ? 'Rolling back...' : 'Confirm rollback'}
            </button>
          </div>
        </div>
      </div>
    {/if}
  </div>
{/if}

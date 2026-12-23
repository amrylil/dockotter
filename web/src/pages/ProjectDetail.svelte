<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import DeploymentMatrix from '../components/DeploymentMatrix.svelte';
  import StatusPill from '../components/StatusPill.svelte';
  import UploadModal from '../components/UploadModal.svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import type { Deployment, DeployOptions, DomainItem, Project, Release, Target } from '../lib/types';
  import { alert, btn, card, inputField, selectField } from '../lib/ui';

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
  <div class="p-8 text-sm text-body">Loading project detail...</div>
{:else if !project}
  <div class="{alert('danger')} px-4 py-3">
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
        <div class="font-mono text-sm text-body break-all">
          {project.slug} · {project.deploy_mode} · {project.work_dir}
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2.5">
        {#if project.deploy_mode === 'pull'}
          <input
            type="text"
            bind:value={imageTagInput}
            placeholder="Optional IMAGE_TAG"
            class="{inputField} font-mono w-44"
          />
        {/if}

        {#if targets.length > 1 && project.deploy_mode !== 'upload'}
          <select
            aria-label="Deploy to"
            value={deployScope || `branch:${targets[0].branch}`}
            onchange={(e) => (deployScope = e.currentTarget.value)}
            class="{selectField} max-w-[220px]"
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
          class={btn('primary')}
        >
          {#if project.deploy_mode === 'upload'}
            Upload image
          {:else if busyAction === 'deploy'}
            Starting deploy...
          {:else}
            Deploy now
          {/if}
        </button>

        <div class="{card} inline-flex overflow-hidden divide-x divide-default" role="group" aria-label="Container stack actions">
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('start')}
            class="px-3 py-2 text-sm font-medium text-fg-success-strong hover:bg-success-soft disabled:opacity-45"
          >
            Start
          </button>
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('stop')}
            class="px-3 py-2 text-sm font-medium text-fg-danger-strong hover:bg-danger-soft disabled:opacity-45"
          >
            Stop
          </button>
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('restart')}
            class="px-3 py-2 text-sm font-medium text-fg-warning hover:bg-warning-soft disabled:opacity-45"
          >
            Restart
          </button>
        </div>
      </div>
    </div>

    {#if notice}
      <div class="{alert('success')} px-4 py-2.5">
        {notice}
      </div>
    {/if}
    {#if error}
      <div class="{alert('danger')} px-4 py-2.5">
        {error}
      </div>
    {/if}

    <div class="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
      <!-- Left Primary Column (8 cols) -->
      <div class="lg:col-span-8 space-y-6">
        <!-- Containers table -->
        <section class="{card} overflow-hidden">
          <div class="px-5 py-3.5 border-b border-default flex items-center justify-between">
            <h2>Containers</h2>
            <span class="text-sm text-body tabular-nums">
              {project.container_summary?.running ?? 0} running / {project.container_summary?.total ?? 0} total
            </span>
          </div>

          {#if !project.containers || project.containers.length === 0}
            <div class="p-6 text-center text-sm text-body-subtle">
              No containers found for Compose project <span class="font-mono">{project.slug}</span>.
            </div>
          {:else}
            <div class="overflow-x-auto">
              <table class="w-full text-left border-collapse">
                <thead>
                  <tr class="border-b border-default bg-neutral-secondary-medium text-sm font-medium text-body">
                    <th class="px-5 py-2.5">Name</th>
                    <th class="px-4 py-2.5">Image</th>
                    <th class="px-4 py-2.5">State</th>
                    <th class="px-4 py-2.5">Ports</th>
                    <th class="px-5 py-2.5 text-right">Logs</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-default text-sm">
                  {#each project.containers as c (c.id)}
                    <tr class="hover:bg-neutral-secondary">
                      <td class="px-5 py-3">
                        <div class="font-mono font-medium text-heading">{c.name || c.short_id}</div>
                        <div class="font-mono text-body-subtle">{c.service || '-'}</div>
                      </td>
                      <td class="px-4 py-3 font-mono text-body max-w-[200px] truncate">{c.image}</td>
                      <td class="px-4 py-3">
                        <StatusPill status={c.state} />
                      </td>
                      <td class="px-4 py-3 font-mono text-body tabular-nums">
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
                          class={btn('secondary', 'xs')}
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
        <section class="{card} overflow-hidden">
          <div class="px-5 py-3 border-b border-default">
            <h2>Quick actions</h2>
          </div>
          <div class="divide-y divide-default">
            {#each [
              { href: `/projects/${project.id}/logs`, title: 'Live logs', desc: 'Build, container, and file logs via SSE' },
              { href: `/projects/${project.id}/env`, title: 'Environment vault', desc: 'Edit AES-256-GCM encrypted .env keys' },
              { href: `/domains?project=${project.id}`, title: 'Attach domain', desc: 'Expose app via Cloudflare, Caddy, or Nginx' },
              { href: `/projects/${project.id}/settings`, title: 'Project settings', desc: 'Webhooks, git source, and target node' },
            ] as link (link.href)}
              <a
                href={link.href}
                onclick={(e) => goLink(e, link.href)}
                class="flex items-center justify-between gap-3 px-5 py-3 hover:bg-neutral-secondary"
              >
                <div>
                  <div class="text-sm font-medium text-fg-brand">{link.title}</div>
                  <div class="text-sm text-body">{link.desc}</div>
                </div>
                <Icon name="chevron-right" class="w-4 h-4 text-body-subtle" />
              </a>
            {/each}
          </div>
        </section>

        <!-- Attached Domains -->
        <section class="{card} overflow-hidden">
          <div class="px-5 py-3 border-b border-default flex items-center justify-between">
            <h2>Attached domains</h2>
            <a
              href="/domains?project={project.id}"
              onclick={(e) => goLink(e, `/domains?project=${project!.id}`)}
              class="text-sm font-medium text-fg-brand hover:underline"
            >
              Manage
            </a>
          </div>
          {#if domains.length === 0}
            <div class="p-5 text-sm text-body-subtle">No domains attached yet.</div>
          {:else}
            <div class="divide-y divide-default">
              {#each domains as d (d.id)}
                <div class="px-5 py-3 flex items-center justify-between gap-2 text-sm">
                  <div class="min-w-0">
                    <a
                      href="{d.tls_mode === 'off' ? 'http' : 'https'}://{d.hostname}"
                      target="_blank"
                      rel="noopener noreferrer"
                      class="font-mono font-semibold text-fg-brand hover:underline block truncate"
                    >
                      {d.hostname}
                    </a>
                    <div class="text-body truncate">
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
        <section class="{card} overflow-hidden">
          <div class="px-5 py-3 border-b border-default">
            <h2>Stack details</h2>
          </div>
          <dl class="divide-y divide-default text-sm">
            <div class="px-5 py-2.5 flex items-center justify-between gap-2">
              <dt class="text-body">Slug</dt>
              <dd class="font-mono text-heading">{project.slug}</dd>
            </div>
            <div class="px-5 py-2.5 flex items-center justify-between gap-2">
              <dt class="text-body">Deploy mode</dt>
              <dd class="font-mono text-heading">{project.deploy_mode}</dd>
            </div>
            <div class="px-5 py-2.5 flex items-center justify-between gap-2">
              <dt class="text-body">Node ID</dt>
              <dd class="font-mono text-heading tabular-nums">#{project.node_id}</dd>
            </div>
            <div class="px-5 py-2.5 space-y-0.5">
              <dt class="text-body">Work directory</dt>
              <dd class="font-mono text-heading break-all">{project.work_dir}</dd>
            </div>
            <div class="px-5 py-2.5 flex items-center justify-between gap-2">
              <dt class="text-body">Compose file</dt>
              <dd class="font-mono text-heading">{project.compose_file}</dd>
            </div>
          </dl>
        </section>
      </aside>
    </div>

    <!-- Deployments history -->
    <section class="{card} overflow-hidden">
      <div class="px-5 py-3.5 border-b border-default flex items-center justify-between">
        <h2>Deployment history</h2>
        <span class="text-sm text-body-subtle tabular-nums">{totalReleases} recorded</span>
      </div>

      {#if releases.length === 0}
        <div class="p-6 text-center text-sm text-body-subtle">No deployments recorded yet.</div>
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
        class="fixed inset-0 z-50 flex items-center justify-center bg-dark-backdrop/70 p-4"
        role="dialog"
        aria-modal="true"
        aria-labelledby="rollback-title"
      >
        <div class="{card} w-full max-w-md p-5 space-y-4">
          <h2 id="rollback-title">Confirm rollback</h2>
          <p class="text-sm text-body">
            Roll back
            {#if 'release' in rollbackTo}
              <strong class="text-heading">{rollbackTo.release.rollback_count} targets</strong>
              of {project.name} to the version of this release
            {:else}
              <strong class="text-heading">{project.name}</strong>
              {#if targets.length > 1 && rollbackTo.deployment.target_name}
                on <strong class="text-heading">{rollbackTo.deployment.target_name}</strong>
              {/if}
              to deployment <span class="font-mono text-heading">#{rollbackTo.deployment.id}</span>
            {/if}
            {#if version}(<span class="font-mono text-fg-brand break-all">{version}</span>){/if}?
          </p>
          <div class="flex justify-end gap-2.5">
            <button
              type="button"
              onclick={() => (rollbackTo = null)}
              class={btn('secondary')}
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={busyAction === 'rollback'}
              onclick={confirmRollback}
              class={btn('warning-soft')}
            >
              {busyAction === 'rollback' ? 'Rolling back...' : 'Confirm rollback'}
            </button>
          </div>
        </div>
      </div>
    {/if}
  </div>
{/if}

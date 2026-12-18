<script lang="ts">
  import StatusPill from '../components/StatusPill.svelte';
  import UploadModal from '../components/UploadModal.svelte';
  import { api } from '../lib/api';
  import { formatDateTime, formatDuration } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import type { Deployment, DomainItem, Project } from '../lib/types';

  interface Props {
    projectId: string;
  }

  let { projectId }: Props = $props();

  let project = $state<Project | null>(null);
  let deployments = $state<Deployment[]>([]);
  let domains = $state<DomainItem[]>([]);
  let totalDeps = $state(0);
  let loading = $state(true);
  let busyAction = $state('');
  let imageTagInput = $state('');
  let showUpload = $state(false);
  let rollbackTarget = $state<Deployment | null>(null);
  let error = $state('');
  let notice = $state('');

  async function loadData(silent = false) {
    if (!projectId) return;
    if (!silent) loading = true;
    try {
      const [projRes, depRes, domRes] = await Promise.all([
        api.getProject(projectId),
        api.listDeployments(projectId, 25, 0),
        api.listDomains(projectId).catch(() => ({ domains: [] as DomainItem[] })),
      ]);
      project = projRes.project;
      deployments = depRes.deployments ?? [];
      totalDeps = depRes.total ?? 0;
      domains = domRes.domains ?? [];
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load project';
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void projectId;
    void loadData(false);
    const timer = window.setInterval(() => {
      void loadData(true);
    }, 5000);
    return () => window.clearInterval(timer);
  });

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
    try {
      const res = await api.triggerDeploy(projectId, imageTagInput.trim() || undefined);
      router.navigate(`/projects/${projectId}/logs?tab=build&deployment=${res.deployment.id}`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to trigger deploy';
      busyAction = '';
    }
  }

  async function confirmRollback() {
    if (!projectId || !rollbackTarget) return;
    busyAction = 'rollback';
    error = '';
    try {
      const res = await api.rollbackProject(projectId, { deployment_id: rollbackTarget.id });
      rollbackTarget = null;
      router.navigate(`/projects/${projectId}/logs?tab=build&deployment=${res.deployment.id}`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Rollback failed';
      busyAction = '';
      rollbackTarget = null;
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
  <div class="rounded-lg border border-[#c62828]/30 bg-[#fdecec] px-4 py-3 text-[14px] text-[#c62828]">
    {error || 'Project not found'}
  </div>
{:else}
  <div class="space-y-8">
    <!-- Header & action bar -->
    <div class="flex flex-col lg:flex-row lg:items-end justify-between gap-4">
      <div class="space-y-1.5">
        <div class="flex flex-wrap items-center gap-3">
          <h1>{project.name}</h1>
          <StatusPill status={project.status} />
        </div>
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1 font-mono text-[13px] text-[var(--ink-secondary)]">
          <span>{project.slug}</span>
          <span>{project.deploy_mode}</span>
          <span>{project.work_dir}</span>
          <span>{project.compose_file}</span>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2.5">
        {#if project.deploy_mode === 'pull'}
          <input
            type="text"
            bind:value={imageTagInput}
            placeholder="Optional IMAGE_TAG"
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-2 font-mono text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] w-44 focus:border-[var(--accent)] focus:outline-none"
          />
        {/if}

        <button
          type="button"
          disabled={busyAction !== ''}
          onclick={handleDeploy}
          class="rounded-lg bg-[var(--accent)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
        >
          {#if project.deploy_mode === 'upload'}
            Upload image
          {:else if busyAction === 'deploy'}
            Starting deploy...
          {:else}
            Deploy now
          {/if}
        </button>

        <!-- Connected segmented control for stack lifecycle -->
        <div class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden divide-x divide-[var(--border)]" role="group" aria-label="Container stack actions">
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('start')}
            class="px-3 py-2 text-[13px] font-medium text-[#0e7c47] hover:bg-[#e7f6ee] disabled:opacity-45 transition-colors duration-150"
          >
            Start
          </button>
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('stop')}
            class="px-3 py-2 text-[13px] font-medium text-[#c62828] hover:bg-[#fdecec] disabled:opacity-45 transition-colors duration-150"
          >
            Stop
          </button>
          <button
            type="button"
            disabled={busyAction !== ''}
            onclick={() => handleAction('restart')}
            class="px-3 py-2 text-[13px] font-medium text-[#9a5b00] hover:bg-[#fef4e2] disabled:opacity-45 transition-colors duration-150"
          >
            Restart
          </button>
        </div>
      </div>
    </div>

    {#if notice}
      <div class="rounded-lg border border-[#0e7c47]/30 bg-[#e7f6ee] px-4 py-2.5 text-[13px] text-[#0e7c47]">
        {notice}
      </div>
    {/if}
    {#if error}
      <div class="rounded-lg border border-[#c62828]/30 bg-[#fdecec] px-4 py-2.5 text-[13px] text-[#c62828]">
        {error}
      </div>
    {/if}

    <!-- Containers table -->
    <section class="rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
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
              <tr class="border-b border-[var(--border)] bg-[var(--bg-page)] text-[13px] font-medium text-[var(--ink-secondary)]">
                <th class="px-5 py-2.5">Name</th>
                <th class="px-4 py-2.5">Service</th>
                <th class="px-4 py-2.5">Image</th>
                <th class="px-4 py-2.5">State</th>
                <th class="px-4 py-2.5">Ports</th>
                <th class="px-5 py-2.5 text-right">Logs</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] text-[13px]">
              {#each project.containers as c (c.id)}
                <tr class="hover:bg-[var(--bg-page)]/70 transition-colors duration-150">
                  <td class="px-5 py-3 font-mono font-medium text-[var(--ink-primary)]">
                    {c.name || c.short_id}
                  </td>
                  <td class="px-4 py-3 font-mono text-[var(--ink-secondary)]">{c.service || '-'}</td>
                  <td class="px-4 py-3 font-mono text-[var(--ink-secondary)] max-w-xs truncate">{c.image}</td>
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
                      View logs
                    </a>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </section>

    <!-- Attached domains -->
    <section class="rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
      <div class="px-5 py-3.5 border-b border-[var(--border)] flex items-center justify-between">
        <h2>Attached domains</h2>
        <a
          href="/domains?project={project.id}"
          onclick={(e) => goLink(e, `/domains?project=${project!.id}`)}
          class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1 text-[13px] font-medium text-[var(--accent)] hover:bg-[var(--accent-tint)] transition-colors duration-150"
        >
          Manage domains
        </a>
      </div>

      {#if domains.length === 0}
        <div class="p-6 text-center text-[14px] text-[var(--ink-muted)]">
          No domains attached to this project yet.
        </div>
      {:else}
        <div class="divide-y divide-[var(--border)]">
          {#each domains as d (d.id)}
            <div class="px-5 py-3 flex flex-wrap items-center justify-between gap-3 text-[13px]">
              <div class="space-y-0.5">
                <a
                  href="{d.tls_mode === 'off' ? 'http' : 'https'}://{d.hostname}"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="font-mono text-[14px] font-semibold text-[var(--accent)] hover:underline"
                >
                  {d.hostname}
                </a>
                <div class="font-mono text-[var(--ink-secondary)]">
                  {d.target_url} ({d.provider} / TLS {d.tls_mode})
                </div>
              </div>
              <StatusPill status={d.status} />
            </div>
          {/each}
        </div>
      {/if}
    </section>

    <!-- Deployments history -->
    <section class="rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
      <div class="px-5 py-3.5 border-b border-[var(--border)] flex items-center justify-between">
        <h2>Deployment history</h2>
        <span class="text-[13px] text-[var(--ink-muted)] tabular-nums">{totalDeps} recorded</span>
      </div>

      {#if deployments.length === 0}
        <div class="p-6 text-center text-[14px] text-[var(--ink-muted)]">No deployments recorded yet.</div>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="border-b border-[var(--border)] bg-[var(--bg-page)] text-[13px] font-medium text-[var(--ink-secondary)]">
                <th class="px-5 py-2.5">ID</th>
                <th class="px-4 py-2.5">Trigger</th>
                <th class="px-4 py-2.5">Commit or image tag</th>
                <th class="px-4 py-2.5">Status</th>
                <th class="px-4 py-2.5">Started</th>
                <th class="px-4 py-2.5">Duration</th>
                <th class="px-5 py-2.5 text-right">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] text-[13px]">
              {#each deployments as d (d.id)}
                <tr class="hover:bg-[var(--bg-page)]/70 transition-colors duration-150">
                  <td class="px-5 py-3 font-mono font-medium text-[var(--ink-primary)] tabular-nums">#{d.id}</td>
                  <td class="px-4 py-3 text-[var(--ink-secondary)]">{d.trigger_type}</td>
                  <td class="px-4 py-3 max-w-xs">
                    <div class="font-mono text-[var(--ink-primary)] truncate">
                      {d.commit_hash ? d.commit_hash.slice(0, 8) : d.image_tag || '-'}
                    </div>
                    {#if d.commit_message}
                      <div class="text-[13px] text-[var(--ink-secondary)] truncate">{d.commit_message}</div>
                    {/if}
                    {#if d.commit_hash && d.image_tag}
                      <div class="font-mono text-[13px] text-[var(--ink-muted)] truncate">{d.image_tag}</div>
                    {/if}
                  </td>
                  <td class="px-4 py-3">
                    <StatusPill status={d.status} />
                  </td>
                  <td class="px-4 py-3 text-[var(--ink-secondary)] tabular-nums whitespace-nowrap">
                    {formatDateTime(d.started_at)}
                  </td>
                  <td class="px-4 py-3 font-mono text-[var(--ink-secondary)] tabular-nums whitespace-nowrap">
                    {formatDuration(d.started_at, d.finished_at)}
                  </td>
                  <td class="px-5 py-3 text-right whitespace-nowrap space-x-2">
                    <a
                      href="/projects/{project.id}/logs?tab=build&deployment={d.id}"
                      onclick={(e) => goLink(e, `/projects/${project!.id}/logs?tab=build&deployment=${d.id}`)}
                      class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
                    >
                      View log
                    </a>
                    {#if d.status === 'success'}
                      <button
                        type="button"
                        onclick={() => (rollbackTarget = d)}
                        class="rounded-md border border-[#9a5b00]/30 bg-[#fef4e2] px-2.5 py-1 text-[13px] font-medium text-[#9a5b00] hover:bg-[#fde7c0] transition-colors duration-150"
                      >
                        Rollback
                      </button>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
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

    {#if rollbackTarget}
      <div
        class="fixed inset-0 z-50 flex items-center justify-center bg-[#0f172a]/50 p-4"
        role="dialog"
        aria-modal="true"
        aria-labelledby="rollback-title"
      >
        <div class="w-full max-w-md rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] p-5 shadow-xl space-y-4">
          <h2 id="rollback-title">Confirm rollback</h2>
          <p class="text-[14px] text-[var(--ink-secondary)]">
            Roll back <strong class="text-[var(--ink-primary)]">{project.name}</strong> to deployment
            <span class="font-mono text-[var(--ink-primary)]">#{rollbackTarget.id}</span>
            {#if rollbackTarget.image_tag}
              (<span class="font-mono text-[var(--accent)]">{rollbackTarget.image_tag}</span>)
            {:else if rollbackTarget.commit_hash}
              (<span class="font-mono text-[var(--accent)]">{rollbackTarget.commit_hash.slice(0, 8)}</span>)
            {/if}
            ?
          </p>
          <div class="flex justify-end gap-2.5">
            <button
              type="button"
              onclick={() => (rollbackTarget = null)}
              class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={busyAction === 'rollback'}
              onclick={confirmRollback}
              class="rounded-lg bg-[#b46900] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[#965500] disabled:opacity-50 transition-colors duration-150"
            >
              {busyAction === 'rollback' ? 'Rolling back...' : 'Confirm rollback'}
            </button>
          </div>
        </div>
      </div>
    {/if}
  </div>
{/if}

<script lang="ts">
  import { formatDateTime, formatDuration } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import { columnLabel, stepColumns, stepInColumn, stepLabel, stepStatusLabels } from '../lib/steps';
  import type { Deployment, Release } from '../lib/types';
  import StatusPill from './StatusPill.svelte';
  import StepIcon from './StepIcon.svelte';

  interface Props {
    projectId: number | string;
    releases: Release[];
    /** Names the target on releases that have only one. */
    showTargets: boolean;
    busy: boolean;
    onRollback: (deployment: Deployment) => void;
    onRollbackRelease: (release: Release) => void;
    onRetry: (release: Release) => void;
  }

  let { projectId, releases, showTargets, busy, onRollback, onRollbackRelease, onRetry }: Props = $props();

  interface Row {
    deployment: Deployment;
    attempts: number;
  }

  let columns = $derived(stepColumns(releases.flatMap((r) => r.deployments)));

  /** The latest attempt per target, with the build first. */
  function rowsOf(release: Release): Row[] {
    const rows = new Map<string, Row>();
    for (const d of release.deployments) {
      const key = d.kind === 'build' ? 'build' : d.kind === 'deploy' && d.target_id ? `target-${d.target_id}` : `deployment-${d.id}`;
      rows.set(key, { deployment: d, attempts: (rows.get(key)?.attempts ?? 0) + 1 });
    }
    return [...rows.values()].sort((a, b) => Number(b.deployment.kind === 'build') - Number(a.deployment.kind === 'build'));
  }

  function rowName(d: Deployment): string {
    if (d.kind === 'build') return 'Build';
    const target = d.target_name ?? 'Deleted target';
    return d.kind === 'migrate' ? `Migration, ${target}` : target;
  }

  function emptyText(d: Deployment, release: Release): string {
    if (d.status === 'pending') {
      const building = release.deployments.some(
        (x) => x.kind === 'build' && x.id < d.id && (x.status === 'pending' || x.status === 'running'),
      );
      return building ? 'Waiting for the build' : 'Waiting in queue';
    }
    if (d.status === 'running') return 'Preparing steps';
    return d.status === 'failed' && release.id ? 'Not started' : 'No step details';
  }

  function logPath(d: Deployment): string {
    return `/projects/${projectId}/logs?tab=build&deployment=${d.id}`;
  }

  function openLog(e: MouseEvent, d: Deployment) {
    e.preventDefault();
    router.navigate(logPath(d));
  }

  /** Pull mode redeploys an image tag, so a version without a recorded one cannot be brought back. */
  function versionUnknown(d: Deployment, release: Release): boolean {
    return d.deploy_mode === 'pull' && !release.image && !/^\w[\w.-]{0,127}$/.test(d.image_tag ?? '');
  }

  const buttonCls =
    'rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-50 transition-colors duration-150';
  const warnButtonCls =
    'rounded-md border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-2.5 py-1 text-[13px] font-medium text-[var(--status-warn-fg)] hover:opacity-85 disabled:opacity-50 transition-colors duration-150';
</script>

{#snippet logLink(d: Deployment)}
  <a
    href={logPath(d)}
    onclick={(e) => openLog(e, d)}
    class="font-mono font-medium text-[var(--accent)] hover:underline tabular-nums">#{d.id}</a
  >
{/snippet}

{#snippet version(item: Release | Deployment)}
  <span class="font-mono text-[var(--ink-primary)]">
    {item.commit_hash ? item.commit_hash.slice(0, 8) : item.image_tag || ''}
  </span>
{/snippet}

{#snippet retryButton(release: Release)}
  {#if release.retry_count > 0}
    <button type="button" disabled={busy} onclick={() => onRetry(release)} class={buttonCls}>
      {release.retry_count > 1 ? `Retry ${release.retry_count} failed` : 'Retry failed'}
    </button>
  {/if}
{/snippet}

{#snippet progress(d: Deployment, release: Release)}
  <td class="px-3 py-3">
    <StatusPill status={d.status} />
  </td>
  {#if d.steps && d.steps.length > 0}
    {#each columns as column (column)}
      {@const step = stepInColumn(d, column)}
      <td
        class="px-2 py-3 text-center"
        title={step && `${stepLabel(step.name)}: ${step.error || stepStatusLabels[step.status]}`}
      >
        {#if step}
          <div class="inline-flex flex-col items-center gap-0.5">
            <StepIcon status={step.status} small />
            <span class="sr-only">{stepLabel(step.name)}: {stepStatusLabels[step.status]}</span>
            {#if step.started_at}
              <span class="text-[var(--ink-secondary)] tabular-nums whitespace-nowrap">
                {formatDuration(step.started_at, step.finished_at)}
              </span>
            {/if}
          </div>
        {:else}
          <span class="text-[var(--ink-muted)]" aria-label="Not part of this deployment">–</span>
        {/if}
      </td>
    {/each}
  {:else if columns.length > 0}
    <td colspan={columns.length} class="px-2 py-3 text-center text-[var(--ink-muted)]">{emptyText(d, release)}</td>
  {/if}
  <td class="px-3 py-3 text-[var(--ink-secondary)] tabular-nums">
    <!-- Wide enough for the date; the time goes on the second line. -->
    <div class="w-32">{formatDateTime(d.started_at)}</div>
    <div class="font-mono text-[var(--ink-muted)]">{formatDuration(d.started_at, d.finished_at)}</div>
  </td>
{/snippet}

{#snippet rowActions(d: Deployment, release: Release)}
  <a href={logPath(d)} onclick={(e) => openLog(e, d)} aria-label="Log of deployment #{d.id}" class={buttonCls}>Log</a>
  {#if d.status === 'success' && d.kind === 'deploy' && d.target_id}
    {@const unknown = versionUnknown(d, release)}
    <button
      type="button"
      disabled={busy || unknown}
      title={unknown ? 'This deployment did not record an image tag, so its version is unknown' : undefined}
      onclick={() => onRollback(d)}
      aria-label="Roll back to deployment #{d.id}"
      class={warnButtonCls}
    >
      Rollback
    </button>
  {/if}
{/snippet}

<!-- relative: keeps the absolutely positioned sr-only text inside the scroll area -->
<div class="relative overflow-x-auto">
  <table class="w-full text-left border-collapse text-[13px]">
    <thead>
      <tr class="border-b border-[var(--border)] bg-[var(--bg-subtle)]/70 font-medium text-[var(--ink-secondary)]">
        <th class="px-5 py-2.5">Deployment</th>
        <th class="px-3 py-2.5">Status</th>
        {#each columns as column (column)}
          <th class="px-2 py-2.5 text-center">{columnLabel(column)}</th>
        {/each}
        <th class="px-3 py-2.5">Started</th>
        <th class="px-5 py-2.5 text-right">Actions</th>
      </tr>
    </thead>
    {#each releases as release (release.id || `old-${release.deployments[0].id}`)}
      {@const rows = rowsOf(release)}
      <tbody class="border-b border-[var(--border)] last:border-b-0">
        {#if rows.length === 1}
          {@const d = rows[0].deployment}
          <tr class="hover:bg-[var(--bg-page)] transition-colors duration-150">
            <td class="px-5 py-3 min-w-[180px] max-w-[260px]">
              <div class="truncate">
                {@render logLink(d)}
                {#if showTargets || d.kind === 'migrate'}<span class="font-medium text-[var(--ink-primary)]">{rowName(d)}</span>{/if}
                <span class="text-[var(--ink-muted)]">{d.trigger_type}</span>
                {@render version(d)}
              </div>
              {#if d.commit_message}
                <div class="text-[var(--ink-secondary)] truncate" title={d.commit_message}>{d.commit_message}</div>
              {/if}
            </td>
            {@render progress(d, release)}
            <td class="px-5 py-3 text-right whitespace-nowrap space-x-2">
              {@render retryButton(release)}
              {@render rowActions(d, release)}
            </td>
          </tr>
        {:else}
          <tr class="bg-[var(--bg-page)]">
            <th scope="rowgroup" colspan={columns.length + 4} class="px-5 py-2.5 font-normal">
              <div class="flex flex-wrap items-center gap-x-2 gap-y-1.5">
                {@render version(release)}
                {#if release.commit_message}
                  <span class="font-medium text-[var(--ink-primary)] break-words">{release.commit_message}</span>
                {/if}
                <span class="text-[var(--ink-secondary)]">
                  {release.trigger_type}{release.branch ? ` on ${release.branch}` : ''}
                </span>
                <!-- Next to the text, so they stay in view when the table scrolls sideways. -->
                {@render retryButton(release)}
                {#if release.rollback_count > 1}
                  <button type="button" disabled={busy} onclick={() => onRollbackRelease(release)} class={warnButtonCls}>
                    Rollback {release.rollback_count} targets
                  </button>
                {/if}
              </div>
            </th>
          </tr>
          {#each rows as row (row.deployment.id)}
            {@const d = row.deployment}
            <tr class="border-t border-[var(--border)] hover:bg-[var(--bg-page)] transition-colors duration-150">
              <td class="py-3 pl-9 pr-5 min-w-[180px] max-w-[260px]">
                <div class="truncate font-medium text-[var(--ink-primary)]" title={rowName(d)}>{rowName(d)}</div>
                <div class="text-[var(--ink-muted)]">
                  {@render logLink(d)}
                  {#if row.attempts > 1}attempt {row.attempts}{/if}
                </div>
              </td>
              {@render progress(d, release)}
              <td class="px-5 py-3 text-right whitespace-nowrap space-x-2">{@render rowActions(d, release)}</td>
            </tr>
          {/each}
        {/if}
      </tbody>
    {/each}
  </table>
</div>

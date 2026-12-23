<script lang="ts">
  import { formatDateTime, formatDuration } from '../lib/format';
  import { tr } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import { columnLabel, stepColumns, stepInColumn, stepLabel, stepStatusLabel } from '../lib/steps';
  import type { Deployment, Release } from '../lib/types';
  import StatusPill from './StatusPill.svelte';
  import StepIcon from './StepIcon.svelte';
  import { btn } from '../lib/ui';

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
    if (d.kind === 'build') return tr('Build');
    const target = d.target_name ?? tr('Deleted target');
    return d.kind === 'migrate' ? `${tr('Migration')}, ${target}` : target;
  }

  function emptyText(d: Deployment, release: Release): string {
    if (d.status === 'pending') {
      const building = release.deployments.some(
        (x) => x.kind === 'build' && x.id < d.id && (x.status === 'pending' || x.status === 'running'),
      );
      return building ? tr('Waiting for the build') : tr('Waiting in queue');
    }
    if (d.status === 'running') return tr('Preparing steps');
    return d.status === 'failed' && release.id ? tr('Not started') : tr('No step details');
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

  const buttonCls = btn('secondary', 'xs');
  const warnButtonCls = btn('warning-soft', 'xs');
</script>

{#snippet logLink(d: Deployment)}
  <a
    href={logPath(d)}
    onclick={(e) => openLog(e, d)}
    class="font-mono font-medium text-fg-brand hover:underline tabular-nums">#{d.id}</a
  >
{/snippet}

{#snippet version(item: Release | Deployment)}
  <span class="font-mono text-heading">
    {item.commit_hash ? item.commit_hash.slice(0, 8) : item.image_tag || ''}
  </span>
{/snippet}

{#snippet retryButton(release: Release)}
  {#if release.retry_count > 0}
    <button type="button" disabled={busy} onclick={() => onRetry(release)} class={buttonCls}>
      {release.retry_count > 1 ? tr('Retry {count} failed', { count: release.retry_count }) : tr('Retry failed')}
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
        title={step && `${stepLabel(step.name)}: ${step.error || stepStatusLabel(step.status)}`}
      >
        {#if step}
          <div class="inline-flex flex-col items-center gap-0.5">
            <StepIcon status={step.status} small />
            <span class="sr-only">{stepLabel(step.name)}: {stepStatusLabel(step.status)}</span>
            {#if step.started_at}
              <span class="text-body tabular-nums whitespace-nowrap">
                {formatDuration(step.started_at, step.finished_at)}
              </span>
            {/if}
          </div>
        {:else}
          <span class="text-body-subtle" aria-label={tr('Not part of this deployment')}>–</span>
        {/if}
      </td>
    {/each}
  {:else if columns.length > 0}
    <td colspan={columns.length} class="px-2 py-3 text-center text-body-subtle">{emptyText(d, release)}</td>
  {/if}
  <td class="px-3 py-3 text-body tabular-nums">
    <!-- Wide enough for the date; the time goes on the second line. -->
    <div class="w-32">{formatDateTime(d.started_at)}</div>
    <div class="font-mono text-body-subtle">{formatDuration(d.started_at, d.finished_at)}</div>
  </td>
{/snippet}

{#snippet rowActions(d: Deployment, release: Release)}
  <a href={logPath(d)} onclick={(e) => openLog(e, d)} aria-label={tr('Log of deployment #{id}', { id: d.id })} class={buttonCls}>{tr('Log')}</a>
  {#if d.status === 'success' && d.kind === 'deploy' && d.target_id}
    {@const unknown = versionUnknown(d, release)}
    <button
      type="button"
      disabled={busy || unknown}
      title={unknown ? tr('This deployment did not record an image tag, so its version is unknown') : undefined}
      onclick={() => onRollback(d)}
      aria-label={tr('Roll back to deployment #{id}', { id: d.id })}
      class={warnButtonCls}
    >
      {tr('Rollback')}
    </button>
  {/if}
{/snippet}

<!-- relative: keeps the absolutely positioned sr-only text inside the scroll area -->
<div class="relative overflow-x-auto">
  <table class="w-full text-left border-collapse text-sm">
    <thead>
      <tr class="border-b border-default bg-neutral-secondary-medium font-medium text-body">
        <th class="px-5 py-2.5">{tr('Deployment')}</th>
        <th class="px-3 py-2.5">{tr('Status')}</th>
        {#each columns as column (column)}
          <th class="px-2 py-2.5 text-center">{columnLabel(column)}</th>
        {/each}
        <th class="px-3 py-2.5">{tr('Started')}</th>
        <th class="px-5 py-2.5 text-right">{tr('Actions')}</th>
      </tr>
    </thead>
    {#each releases as release (release.id || `old-${release.deployments[0].id}`)}
      {@const rows = rowsOf(release)}
      <tbody class="border-b border-default last:border-b-0">
        {#if rows.length === 1}
          {@const d = rows[0].deployment}
          <tr class="hover:bg-neutral-secondary">
            <td class="px-5 py-3 min-w-[180px] max-w-[260px]">
              <div class="truncate">
                {@render logLink(d)}
                {#if showTargets || d.kind === 'migrate'}<span class="font-medium text-heading">{rowName(d)}</span>{/if}
                <span class="text-body-subtle">{d.trigger_type}</span>
                {@render version(d)}
              </div>
              {#if d.commit_message}
                <div class="text-body truncate" title={d.commit_message}>{d.commit_message}</div>
              {/if}
            </td>
            {@render progress(d, release)}
            <td class="px-5 py-3 text-right whitespace-nowrap space-x-2">
              {@render retryButton(release)}
              {@render rowActions(d, release)}
            </td>
          </tr>
        {:else}
          <tr class="bg-neutral-secondary">
            <th scope="rowgroup" colspan={columns.length + 4} class="px-5 py-2.5 font-normal">
              <div class="flex flex-wrap items-center gap-x-2 gap-y-1.5">
                {@render version(release)}
                {#if release.commit_message}
                  <span class="font-medium text-heading break-words">{release.commit_message}</span>
                {/if}
                <span class="text-body">
                  {release.trigger_type}{release.branch ? `, ${release.branch}` : ''}
                </span>
                <!-- Next to the text, so they stay in view when the table scrolls sideways. -->
                {@render retryButton(release)}
                {#if release.rollback_count > 1}
                  <button type="button" disabled={busy} onclick={() => onRollbackRelease(release)} class={warnButtonCls}>
                    {tr('Rollback {count} targets', { count: release.rollback_count })}
                  </button>
                {/if}
              </div>
            </th>
          </tr>
          {#each rows as row (row.deployment.id)}
            {@const d = row.deployment}
            <tr class="border-t border-default hover:bg-neutral-secondary">
              <td class="py-3 pl-9 pr-5 min-w-[180px] max-w-[260px]">
                <div class="truncate font-medium text-heading" title={rowName(d)}>{rowName(d)}</div>
                <div class="text-body-subtle">
                  {@render logLink(d)}
                  {#if row.attempts > 1}{tr('attempt {count}', { count: row.attempts })}{/if}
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

<script lang="ts">
  import { formatDateTime, formatDuration } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import { columnLabel, stepColumns, stepInColumn, stepLabel, stepStatusLabels } from '../lib/steps';
  import type { Deployment } from '../lib/types';
  import StatusPill from './StatusPill.svelte';
  import StepIcon from './StepIcon.svelte';

  interface Props {
    projectId: number | string;
    deployments: Deployment[];
    onRollback: (deployment: Deployment) => void;
  }

  let { projectId, deployments, onRollback }: Props = $props();

  let columns = $derived(stepColumns(deployments));

  function logPath(d: Deployment): string {
    return `/projects/${projectId}/logs?tab=build&deployment=${d.id}`;
  }

  function openLog(e: MouseEvent, d: Deployment) {
    e.preventDefault();
    router.navigate(logPath(d));
  }
</script>

<!-- relative: keeps the absolutely positioned sr-only text inside the scroll area -->
<div class="relative overflow-x-auto">
  <table class="w-full text-left border-collapse">
    <thead>
      <tr class="border-b border-[var(--border)] bg-[var(--bg-subtle)]/70 text-[13px] font-medium text-[var(--ink-secondary)]">
        <th class="px-5 py-2.5">Deployment</th>
        <th class="px-3 py-2.5">Status</th>
        {#each columns as column (column)}
          <th class="px-2 py-2.5 text-center">{columnLabel(column)}</th>
        {/each}
        <th class="px-3 py-2.5">Started</th>
        <th class="px-5 py-2.5 text-right">Actions</th>
      </tr>
    </thead>
    <tbody class="divide-y divide-[var(--border)] text-[13px]">
      {#each deployments as d (d.id)}
        <tr class="hover:bg-[var(--bg-page)] transition-colors duration-150">
          <td class="px-5 py-3 min-w-[180px] max-w-[260px]">
            <div class="truncate">
              <a
                href={logPath(d)}
                onclick={(e) => openLog(e, d)}
                class="font-mono font-medium text-[var(--accent)] hover:underline tabular-nums">#{d.id}</a
              >
              <span class="text-[var(--ink-muted)]">{d.trigger_type}</span>
              <span class="font-mono text-[var(--ink-primary)]">
                {d.commit_hash ? d.commit_hash.slice(0, 8) : d.image_tag || ''}
              </span>
            </div>
            {#if d.commit_message}
              <div class="text-[var(--ink-secondary)] truncate" title={d.commit_message}>{d.commit_message}</div>
            {/if}
          </td>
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
            <td colspan={columns.length} class="px-2 py-3 text-center text-[var(--ink-muted)]">
              {d.status === 'pending' ? 'Waiting in queue' : d.status === 'running' ? 'Preparing steps' : 'No step details'}
            </td>
          {/if}
          <td class="px-3 py-3 text-[var(--ink-secondary)] tabular-nums whitespace-nowrap">
            <div>{formatDateTime(d.started_at)}</div>
            <div class="font-mono text-[var(--ink-muted)]">{formatDuration(d.started_at, d.finished_at)}</div>
          </td>
          <td class="px-5 py-3 text-right whitespace-nowrap space-x-2">
            <a
              href={logPath(d)}
              onclick={(e) => openLog(e, d)}
              class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
            >
              Log
            </a>
            {#if d.status === 'success'}
              <button
                type="button"
                onclick={() => onRollback(d)}
                class="rounded-md border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-2.5 py-1 text-[13px] font-medium text-[var(--status-warn-fg)] hover:opacity-85 transition-colors duration-150"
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

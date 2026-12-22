<script lang="ts">
  import { formatDuration } from '../lib/format';
  import type { Deployment, DeploymentStep, DeploymentStepStatus } from '../lib/types';

  interface Props {
    deployment: Deployment;
  }

  let { deployment }: Props = $props();

  const stepLabels: Record<string, string> = {
    git_sync: 'Git sync',
    git_checkout: 'Git checkout',
    registry_login: 'Registry login',
    load: 'Load image',
    restore_image: 'Restore image',
    env: 'Environment',
    build: 'Build',
    pull: 'Pull',
    snapshot: 'Snapshot',
    up: 'Start',
  };

  const statusLabels: Record<DeploymentStepStatus, string> = {
    pending: 'Waiting',
    running: 'Running',
    success: 'Done',
    warning: 'Warning',
    failed: 'Failed',
    skipped: 'Skipped',
  };

  const tones: Record<DeploymentStepStatus, string> = {
    pending: 'idle',
    running: 'accent',
    success: 'ok',
    warning: 'warn',
    failed: 'err',
    skipped: 'idle',
  };

  let steps = $derived(deployment.steps ?? []);
  let problems = $derived(steps.filter((s) => s.error && (s.status === 'failed' || s.status === 'warning')));

  function label(step: DeploymentStep): string {
    return stepLabels[step.name] ?? step.name;
  }

  function detail(step: DeploymentStep): string {
    return step.started_at
      ? `${statusLabels[step.status]} · ${formatDuration(step.started_at, step.finished_at)}`
      : statusLabels[step.status];
  }

  function toneStyle(status: DeploymentStepStatus): string {
    const tone = tones[status];
    return tone === 'accent'
      ? 'background-color: var(--accent-tint); color: var(--accent);'
      : `background-color: var(--status-${tone}-bg); color: var(--status-${tone}-fg);`;
  }
</script>

<section
  aria-label="Deployment pipeline"
  class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-4 py-4 text-[13px]"
>
  {#if steps.length === 0}
    <p class="text-[var(--ink-muted)]">
      {#if deployment.status === 'pending'}
        Waiting for an earlier deployment to finish.
      {:else if deployment.status === 'running'}
        Preparing steps...
      {:else}
        No step details were recorded for this deployment.
      {/if}
    </p>
  {:else}
    <ol class="flex flex-col gap-3 md:flex-row md:gap-0">
      {#each steps as step, i (`${i}-${step.name}`)}
        <li
          class="flex min-w-0 items-center gap-2.5 md:flex-1 md:flex-col md:items-start md:gap-2"
          aria-current={step.status === 'running' ? 'step' : undefined}
        >
          <div class="flex items-center md:w-full">
            <span
              class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full"
              style={toneStyle(step.status)}
            >
              <svg
                viewBox="0 0 16 16"
                class="h-4 w-4"
                class:animate-spin={step.status === 'running'}
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                {#if step.status === 'success'}
                  <path d="M3.5 8.5l3 3 6-7" />
                {:else if step.status === 'failed'}
                  <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
                {:else if step.status === 'warning'}
                  <path d="M8 3.5v5.5M8 12.25v.01" />
                {:else if step.status === 'running'}
                  <path d="M8 2.5a5.5 5.5 0 1 1-5.5 5.5" />
                {:else if step.status === 'skipped'}
                  <path d="M4.5 8h7" />
                {:else}
                  <circle cx="8" cy="8" r="2" />
                {/if}
              </svg>
            </span>
            {#if i < steps.length - 1}
              <span class="mx-2 hidden h-px flex-1 bg-[var(--border)] md:block" aria-hidden="true"></span>
            {/if}
          </div>
          <div class="min-w-0 md:pr-3">
            <div
              class="font-medium {step.status === 'pending' || step.status === 'skipped'
                ? 'text-[var(--ink-muted)]'
                : 'text-[var(--ink-primary)]'}"
            >
              {label(step)}
            </div>
            <div class="text-[var(--ink-secondary)] tabular-nums">{detail(step)}</div>
          </div>
        </li>
      {/each}
    </ol>

    {#each problems as step (step.name)}
      <div
        class="mt-4 max-h-48 overflow-y-auto rounded-md px-3 py-2"
        style={toneStyle(step.status)}
      >
        <span class="font-medium">{label(step)}:</span>
        <span class="whitespace-pre-wrap break-words font-mono">{step.error}</span>
      </div>
    {/each}
  {/if}
</section>

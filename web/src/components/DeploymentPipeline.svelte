<script lang="ts">
  import { formatDuration } from '../lib/format';
  import { stepLabel, stepStatusLabels, stepToneStyle } from '../lib/steps';
  import type { Deployment, DeploymentStep } from '../lib/types';
  import StepIcon from './StepIcon.svelte';

  interface Props {
    deployment: Deployment;
  }

  let { deployment }: Props = $props();

  let steps = $derived(deployment.steps ?? []);
  let problems = $derived(steps.filter((s) => s.error && (s.status === 'failed' || s.status === 'warning')));

  function detail(step: DeploymentStep): string {
    return step.started_at
      ? `${stepStatusLabels[step.status]} · ${formatDuration(step.started_at, step.finished_at)}`
      : stepStatusLabels[step.status];
  }
</script>

<section
  aria-label="Deployment pipeline"
  class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-4 py-4 text-[13px]"
>
  {#if steps.length === 0}
    <p class="text-[var(--ink-muted)]">
      {#if deployment.status === 'pending'}
        Waiting for the build or an earlier deployment to finish.
      {:else if deployment.status === 'running'}
        Preparing steps...
      {:else if deployment.status === 'failed' && deployment.release_id}
        This deployment stopped before its first step. The log below says why.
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
            <StepIcon status={step.status} />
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
              {stepLabel(step.name)}
            </div>
            <div class="text-[var(--ink-secondary)] tabular-nums">{detail(step)}</div>
          </div>
        </li>
      {/each}
    </ol>

    {#each problems as step (step.name)}
      <div
        class="mt-4 max-h-48 overflow-y-auto rounded-md px-3 py-2"
        style={stepToneStyle(step.status)}
      >
        <span class="font-medium">{stepLabel(step.name)}:</span>
        <span class="whitespace-pre-wrap break-words font-mono">{step.error}</span>
      </div>
    {/each}
  {/if}
</section>

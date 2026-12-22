<script lang="ts">
  import { stepToneStyle } from '../lib/steps';
  import type { DeploymentStepStatus } from '../lib/types';

  interface Props {
    status: DeploymentStepStatus;
    small?: boolean;
  }

  let { status, small = false }: Props = $props();
</script>

<span
  class="inline-flex shrink-0 items-center justify-center rounded-full {small ? 'h-5 w-5' : 'h-7 w-7'}"
  style={stepToneStyle(status)}
  aria-hidden="true"
>
  <svg
    viewBox="0 0 16 16"
    class={small ? 'h-3 w-3' : 'h-4 w-4'}
    class:animate-spin={status === 'running'}
    fill="none"
    stroke="currentColor"
    stroke-width="2"
    stroke-linecap="round"
    stroke-linejoin="round"
  >
    {#if status === 'success'}
      <path d="M3.5 8.5l3 3 6-7" />
    {:else if status === 'failed'}
      <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
    {:else if status === 'warning'}
      <path d="M8 3.5v5.5M8 12.25v.01" />
    {:else if status === 'running'}
      <path d="M8 2.5a5.5 5.5 0 1 1-5.5 5.5" />
    {:else if status === 'skipped'}
      <path d="M4.5 8h7" />
    {:else}
      <circle cx="8" cy="8" r="2" />
    {/if}
  </svg>
</span>

<script lang="ts">
  import { tr, type MessageKey } from '../lib/i18n.svelte';

  interface Props {
    status: string;
  }

  let { status }: Props = $props();

  let normalized = $derived((status || 'idle').trim().toLowerCase());

  const labels: Record<string, MessageKey> = {
    idle: 'Idle',
    running: 'Running',
    deploying: 'Deploying',
    pending: 'Pending',
    success: 'Success',
    partial: 'Partial',
    failed: 'Failed',
    error: 'Error',
    online: 'Online',
    offline: 'Offline',
    active: 'Active',
    created: 'Created',
    restarting: 'Restarting',
    paused: 'Paused',
    exited: 'Exited',
    dead: 'Dead',
  };

  let label = $derived(
    labels[normalized] ? tr(labels[normalized]) : normalized.charAt(0).toUpperCase() + normalized.slice(1),
  );

  let tone = $derived.by(() => {
    if (normalized === 'running' || normalized === 'success' || normalized === 'online') {
      return { badge: 'bg-success-soft border-success-subtle text-fg-success-strong', dot: 'bg-success' };
    }
    if (
      normalized === 'deploying' ||
      normalized === 'pending' ||
      normalized === 'restarting' ||
      normalized === 'partial'
    ) {
      return { badge: 'bg-warning-soft border-warning-subtle text-fg-warning', dot: 'bg-warning animate-pulse' };
    }
    if (normalized === 'error' || normalized === 'failed' || normalized === 'dead') {
      return { badge: 'bg-danger-soft border-danger-subtle text-fg-danger-strong', dot: 'bg-danger' };
    }
    return { badge: 'bg-neutral-secondary-medium border-default-medium text-heading', dot: 'bg-neutral-quaternary-medium' };
  });
</script>

<span
  class="inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium whitespace-nowrap {tone.badge}"
>
  <span class="h-1.5 w-1.5 shrink-0 rounded-full {tone.dot}"></span>
  {label}
</span>

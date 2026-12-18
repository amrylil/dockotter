<script lang="ts">
  interface Props {
    status: string;
  }

  let { status }: Props = $props();

  let normalized = $derived((status || 'idle').trim().toLowerCase());

  let label = $derived(
    normalized ? normalized.charAt(0).toUpperCase() + normalized.slice(1) : 'Idle',
  );

  let tone = $derived.by(() => {
    if (normalized === 'running' || normalized === 'success' || normalized === 'online') {
      return {
        bg: 'var(--status-ok-bg)',
        fg: 'var(--status-ok-fg)',
        dot: 'var(--status-ok-dot)',
        pulse: false,
      };
    }
    if (
      normalized === 'deploying' ||
      normalized === 'pending' ||
      normalized === 'restarting' ||
      normalized === 'partial'
    ) {
      return {
        bg: 'var(--status-warn-bg)',
        fg: 'var(--status-warn-fg)',
        dot: 'var(--status-warn-dot)',
        pulse: true,
      };
    }
    if (normalized === 'error' || normalized === 'failed' || normalized === 'dead') {
      return {
        bg: 'var(--status-err-bg)',
        fg: 'var(--status-err-fg)',
        dot: 'var(--status-err-dot)',
        pulse: false,
      };
    }
    return {
      bg: 'var(--status-idle-bg)',
      fg: 'var(--status-idle-fg)',
      dot: 'var(--status-idle-dot)',
      pulse: false,
    };
  });
</script>

<span
  class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[13px] font-medium whitespace-nowrap"
  style="background-color: {tone.bg}; color: {tone.fg};"
>
  <span
    class="h-1.5 w-1.5 rounded-full shrink-0"
    class:animate-pulse={tone.pulse}
    style="background-color: {tone.dot};"
  ></span>
  {label}
</span>

<script lang="ts">
  import { tr } from '../lib/i18n.svelte';
  import type { SSEStatus } from '../lib/sse.svelte';
  import type { LogEvent } from '../lib/types';
  import { btn, card, inputField } from '../lib/ui';

  interface Props {
    events: LogEvent[];
    sseStatus: SSEStatus;
    filter: 'all' | 'error';
    onFilterChange: (f: 'all' | 'error') => void;
    query: string;
    onQueryChange: (q: string) => void;
    paused: boolean;
    onTogglePause: () => void;
    onClear: () => void;
    onReconnect: () => void;
    filenamePrefix?: string;
  }

  let {
    events,
    sseStatus,
    filter,
    onFilterChange,
    query,
    onQueryChange,
    paused,
    onTogglePause,
    onClear,
    onReconnect,
    filenamePrefix = 'dockpilot',
  }: Props = $props();

  let autoScroll = $state(true);
  let expanded = $state<Record<number, boolean>>({});
  let viewport: HTMLDivElement | undefined = $state();

  let visibleEvents = $derived.by(() => {
    const lq = query.trim().toLowerCase();
    return events.filter((ev) => {
      if (filter === 'error' && !ev.is_error) return false;
      if (!lq) return true;
      return (
        ev.message.toLowerCase().includes(lq) ||
        (ev.stacktrace ?? '').toLowerCase().includes(lq) ||
        (ev.level ?? '').toLowerCase().includes(lq) ||
        (ev.env ?? '').toLowerCase().includes(lq)
      );
    });
  });

  $effect(() => {
    void visibleEvents.length;
    if (autoScroll && viewport) {
      viewport.scrollTop = viewport.scrollHeight;
    }
  });

  function toggleExpand(idx: number) {
    expanded = { ...expanded, [idx]: !expanded[idx] };
  }

  function handleDownload() {
    const lines = visibleEvents.map((ev) => {
      const head = [
        ev.timestamp,
        ev.env && ev.level ? `${ev.env}.${ev.level}` : ev.level || ev.stream,
      ]
        .filter(Boolean)
        .join(' ');
      const base = head ? `[${head}] ${ev.message}` : ev.message;
      return ev.stacktrace ? `${base}\n${ev.stacktrace}` : base;
    });
    const blob = new Blob([lines.join('\n') + '\n'], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${filenamePrefix}-${new Date().toISOString().replace(/[:.]/g, '-')}.log`;
    a.click();
    URL.revokeObjectURL(url);
  }

  function levelColor(level: string): string {
    const u = level.toUpperCase();
    if (['ERROR', 'ERR', 'FATAL', 'PANIC', 'CRITICAL', 'ALERT', 'EMERGENCY'].includes(u)) {
      return 'bg-[#c62828]/25 text-[#fca5a5]';
    }
    if (u === 'WARNING' || u === 'WARN') {
      return 'bg-[#b46900]/25 text-[#fcd34d]';
    }
    if (u === 'INFO' || u === 'NOTICE') {
      return 'bg-[#0b57d0]/30 text-[#93c5fd]';
    }
    return 'bg-[#1e293b] text-[#cbd5e1]';
  }

  let statusMeta = $derived.by(() => {
    switch (sseStatus) {
      case 'open':
        return { text: tr('Streaming'), color: '#34d399' };
      case 'connecting':
        return { text: tr('Connecting'), color: '#fbbf24' };
      case 'error':
        return { text: tr('Disconnected'), color: '#f87171' };
      case 'closed':
        return { text: paused ? tr('Paused') : tr('Completed'), color: '#94a3b8' };
      default:
        return { text: tr('Idle'), color: '#64748b' };
    }
  });
</script>

<div class="{card} overflow-hidden">
  <!-- Toolbar -->
  <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-default bg-neutral-primary-soft">
    <div class="flex flex-wrap items-center gap-3">
      <div class="inline-flex rounded-base border border-default bg-neutral-secondary p-0.5" role="group" aria-label={tr('Log severity filter')}>
        <button
          type="button"
          onclick={() => onFilterChange('all')}
          class="rounded-base px-3 py-1 text-sm font-medium {filter === 'all'
            ? 'bg-neutral-primary-soft text-heading shadow-xs'
            : 'text-body hover:text-heading'}"
        >
          {tr('All')}
        </button>
        <button
          type="button"
          onclick={() => onFilterChange('error')}
          class="rounded-base px-3 py-1 text-sm font-medium {filter === 'error'
            ? 'bg-danger-soft text-fg-danger-strong'
            : 'text-body hover:text-heading'}"
        >
          {tr('Errors')}
        </button>
      </div>

      <input
        type="text"
        value={query}
        oninput={(e) => onQueryChange(e.currentTarget.value)}
        placeholder={tr('Filter lines...')}
        class="{inputField} w-48 sm:w-56"
      />

      <span class="inline-flex items-center gap-1.5 text-sm font-medium text-body">
        <span class="h-2 w-2 rounded-full" style="background-color: {statusMeta.color};"></span>
        {statusMeta.text}
      </span>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        onclick={() => (autoScroll = !autoScroll)}
        class="rounded-base border px-2.5 py-1.5 text-sm font-medium {autoScroll
          ? 'border-brand-subtle bg-brand-softer text-fg-brand-strong'
          : 'border-default bg-neutral-primary-soft text-body hover:text-heading'}"
      >
        {tr('Auto-scroll')}
      </button>

      <div class="{card} inline-flex overflow-hidden divide-x divide-default">
        <button
          type="button"
          onclick={onTogglePause}
          class="px-2.5 py-1.5 text-sm font-medium text-heading hover:bg-neutral-tertiary"
        >
          {paused ? tr('Resume') : tr('Pause')}
        </button>
        <button
          type="button"
          onclick={onReconnect}
          class="px-2.5 py-1.5 text-sm font-medium text-heading hover:bg-neutral-tertiary"
        >
          {tr('Reconnect')}
        </button>
        <button
          type="button"
          onclick={onClear}
          class="px-2.5 py-1.5 text-sm font-medium text-heading hover:bg-neutral-tertiary"
        >
          {tr('Clear')}
        </button>
      </div>

      <button
        type="button"
        onclick={handleDownload}
        disabled={visibleEvents.length === 0}
        class={btn('secondary', 'sm')}
      >
        {tr('Download')}
      </button>
    </div>
  </div>

  <!-- Dark Marine Ink Log Console -->
  <div
    bind:this={viewport}
    class="terminal-scroll h-[62vh] min-h-[360px] overflow-y-auto bg-terminal p-3.5 font-mono text-sm leading-relaxed text-[#e2e8f0] space-y-1"
  >
    {#if visibleEvents.length === 0}
      <div class="h-full flex items-center justify-center text-[#94a3b8]">
        {filter === 'error' ? tr('No errors in the log.') : tr('No log lines to display.')}
      </div>
    {:else}
      {#each visibleEvents as ev, idx (idx)}
        {@const hasStack = Boolean(ev.stacktrace && ev.stacktrace.trim().length > 0)}
        {@const isExpanded = Boolean(expanded[idx])}
        <div
          class="rounded px-2 py-1 {ev.is_error
            ? 'rounded-s-none bg-[#c62828]/15 border-l-2 border-[#f87171]'
            : 'hover:bg-white/5'}"
        >
          <div class="flex items-start gap-2">
            {#if ev.timestamp}
              <span class="shrink-0 text-[#94a3b8] select-none tabular-nums">{ev.timestamp}</span>
            {/if}

            {#if ev.level}
              <span class="shrink-0 rounded px-1.5 py-0.5 text-sm leading-none {levelColor(ev.level)}">
                {ev.env ? `${ev.env}.${ev.level}` : ev.level}
              </span>
            {:else if ev.stream}
              <span
                class="shrink-0 rounded px-1.5 py-0.5 text-sm leading-none {ev.stream === 'stderr'
                  ? 'bg-[#c62828]/25 text-[#fca5a5]'
                  : 'bg-[#1e293b] text-[#94a3b8]'}"
              >
                {ev.stream}
              </span>
            {/if}

            <span class="break-all whitespace-pre-wrap {ev.is_error ? 'text-[#fecaca]' : 'text-[#e2e8f0]'}">
              {ev.message}
            </span>

            {#if hasStack}
              <button
                type="button"
                onclick={() => toggleExpand(idx)}
                class="ml-auto shrink-0 rounded bg-[#1e293b] px-2 py-0.5 text-sm text-[#93c5fd] hover:bg-[#334155]"
              >
                {isExpanded ? tr('Hide stack') : tr('Stack trace')}
              </button>
            {/if}
          </div>

          {#if hasStack && isExpanded}
            <pre class="mt-2 ml-4 overflow-x-auto rounded border border-[#1e293b] bg-[#080e18] p-2.5 text-sm text-[#fca5a5] whitespace-pre-wrap break-all">{ev.stacktrace}</pre>
          {/if}
        </div>
      {/each}
    {/if}
  </div>

  <!-- Footer summary -->
  <div class="flex items-center justify-between px-4 py-2 border-t border-default bg-neutral-primary-soft text-sm text-body tabular-nums">
    <span>{tr('Showing {shown} of {total} lines', { shown: visibleEvents.length, total: events.length })}</span>
    <span>{tr('Max buffer: 4,000 lines')}</span>
  </div>
</div>

<script lang="ts">
  import type { SSEStatus } from '../lib/sse.svelte';
  import type { LogEvent } from '../lib/types';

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
        return { text: 'Streaming', color: '#34d399' };
      case 'connecting':
        return { text: 'Connecting', color: '#fbbf24' };
      case 'error':
        return { text: 'Disconnected', color: '#f87171' };
      case 'closed':
        return { text: paused ? 'Paused' : 'Completed', color: '#94a3b8' };
      default:
        return { text: 'Idle', color: '#64748b' };
    }
  });
</script>

<div class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
  <!-- Toolbar -->
  <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-[var(--border)] bg-[var(--bg-surface)]">
    <div class="flex flex-wrap items-center gap-3">
      <div class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--bg-page)] p-0.5" role="group" aria-label="Log severity filter">
        <button
          type="button"
          onclick={() => onFilterChange('all')}
          class="rounded-md px-3 py-1 text-[13px] font-medium transition-colors duration-150 {filter === 'all'
            ? 'bg-[var(--bg-surface)] text-[var(--ink-primary)] shadow-xs'
            : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
        >
          All
        </button>
        <button
          type="button"
          onclick={() => onFilterChange('error')}
          class="rounded-md px-3 py-1 text-[13px] font-medium transition-colors duration-150 {filter === 'error'
            ? 'bg-[var(--status-err-bg)] text-[var(--status-err-fg)]'
            : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
        >
          Errors
        </button>
      </div>

      <input
        type="text"
        value={query}
        oninput={(e) => onQueryChange(e.currentTarget.value)}
        placeholder="Filter lines..."
        class="rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none w-48 sm:w-56"
      />

      <span class="inline-flex items-center gap-1.5 text-[13px] font-medium text-[var(--ink-secondary)]">
        <span class="h-2 w-2 rounded-full" style="background-color: {statusMeta.color};"></span>
        {statusMeta.text}
      </span>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        onclick={() => (autoScroll = !autoScroll)}
        class="rounded-lg border px-2.5 py-1.5 text-[13px] font-medium transition-colors duration-150 {autoScroll
          ? 'border-[var(--accent)]/40 bg-[var(--accent-tint)] text-[var(--accent)]'
          : 'border-[var(--border)] bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
      >
        Auto-scroll
      </button>

      <div class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden divide-x divide-[var(--border)]">
        <button
          type="button"
          onclick={onTogglePause}
          class="px-2.5 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
        >
          {paused ? 'Resume' : 'Pause'}
        </button>
        <button
          type="button"
          onclick={onReconnect}
          class="px-2.5 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
        >
          Reconnect
        </button>
        <button
          type="button"
          onclick={onClear}
          class="px-2.5 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
        >
          Clear
        </button>
      </div>

      <button
        type="button"
        onclick={handleDownload}
        disabled={visibleEvents.length === 0}
        class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45 transition-colors duration-150"
      >
        Download
      </button>
    </div>
  </div>

  <!-- Dark Marine Ink Log Console -->
  <div
    bind:this={viewport}
    class="terminal-scroll h-[62vh] min-h-[360px] overflow-y-auto bg-[var(--bg-terminal)] p-3.5 font-mono text-[13px] leading-relaxed text-[#e2e8f0] space-y-1"
  >
    {#if visibleEvents.length === 0}
      <div class="h-full flex items-center justify-center text-[#94a3b8]">
        No log lines to display{filter === 'error' ? ' matching Errors filter' : ''}.
      </div>
    {:else}
      {#each visibleEvents as ev, idx (idx)}
        {@const hasStack = Boolean(ev.stacktrace && ev.stacktrace.trim().length > 0)}
        {@const isExpanded = Boolean(expanded[idx])}
        <div
          class="rounded px-2 py-1 {ev.is_error
            ? 'bg-[#c62828]/15 border-l-2 border-[#f87171]'
            : 'hover:bg-white/5'}"
        >
          <div class="flex items-start gap-2">
            {#if ev.timestamp}
              <span class="shrink-0 text-[#94a3b8] select-none tabular-nums">{ev.timestamp}</span>
            {/if}

            {#if ev.level}
              <span class="shrink-0 rounded px-1.5 py-0.5 text-[13px] leading-none {levelColor(ev.level)}">
                {ev.env ? `${ev.env}.${ev.level}` : ev.level}
              </span>
            {:else if ev.stream}
              <span
                class="shrink-0 rounded px-1.5 py-0.5 text-[13px] leading-none {ev.stream === 'stderr'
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
                class="ml-auto shrink-0 rounded bg-[#1e293b] px-2 py-0.5 text-[13px] text-[#93c5fd] hover:bg-[#334155] transition-colors duration-150"
              >
                {isExpanded ? 'Hide stack' : 'Stack trace'}
              </button>
            {/if}
          </div>

          {#if hasStack && isExpanded}
            <pre class="mt-2 ml-4 overflow-x-auto rounded border border-[#1e293b] bg-[#080e18] p-2.5 text-[13px] text-[#fca5a5] whitespace-pre-wrap break-all">{ev.stacktrace}</pre>
          {/if}
        </div>
      {/each}
    {/if}
  </div>

  <!-- Footer summary -->
  <div class="flex items-center justify-between px-4 py-2 border-t border-[var(--border)] bg-[var(--bg-surface)] text-[13px] text-[var(--ink-secondary)] tabular-nums">
    <span>Showing {visibleEvents.length} of {events.length} lines</span>
    <span>Max buffer: 4,000 lines</span>
  </div>
</div>

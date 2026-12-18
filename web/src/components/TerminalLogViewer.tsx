import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowDownToLine,
  ChevronDown,
  ChevronRight,
  Download,
  Pause,
  Play,
  RotateCw,
  Search,
  Trash2,
} from 'lucide-react';
import type { SSEStatus } from '../hooks/useSSE';
import type { LogEvent } from '../lib/types';

interface TerminalLogViewerProps {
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

export function TerminalLogViewer({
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
}: TerminalLogViewerProps) {
  const [autoScroll, setAutoScroll] = useState(true);
  const [expanded, setExpanded] = useState<Record<number, boolean>>({});
  const viewportRef = useRef<HTMLDivElement | null>(null);

  const visibleEvents = useMemo(() => {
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
  }, [events, filter, query]);

  useEffect(() => {
    if (autoScroll && viewportRef.current) {
      viewportRef.current.scrollTop = viewportRef.current.scrollHeight;
    }
  }, [visibleEvents, autoScroll]);

  const handleDownload = () => {
    const lines = visibleEvents.map((ev) => {
      const head = [ev.timestamp, ev.env && ev.level ? `${ev.env}.${ev.level}` : ev.level || ev.stream]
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
  };

  const toggleExpand = (idx: number) => {
    setExpanded((prev) => ({ ...prev, [idx]: !prev[idx] }));
  };

  const statusBadge = () => {
    switch (sseStatus) {
      case 'open':
        return <span className="inline-flex items-center gap-1.5 text-xs text-emerald-400"><span className="h-2 w-2 rounded-full bg-emerald-400 animate-pulse" />Live</span>;
      case 'connecting':
        return <span className="inline-flex items-center gap-1.5 text-xs text-amber-300"><span className="h-2 w-2 rounded-full bg-amber-400 animate-pulse" />Connecting</span>;
      case 'error':
        return <span className="inline-flex items-center gap-1.5 text-xs text-rose-400"><span className="h-2 w-2 rounded-full bg-rose-400" />Disconnected</span>;
      case 'closed':
        return <span className="inline-flex items-center gap-1.5 text-xs text-slate-400"><span className="h-2 w-2 rounded-full bg-slate-500" />{paused ? 'Paused' : 'Completed'}</span>;
      default:
        return <span className="inline-flex items-center gap-1.5 text-xs text-slate-500"><span className="h-2 w-2 rounded-full bg-slate-600" />Idle</span>;
    }
  };

  return (
    <div className="rounded-xl border border-slate-800 bg-[#070b13] overflow-hidden flex flex-col">
      {/* Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 px-3 py-2.5 bg-[#0d1320] border-b border-slate-800">
        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex rounded-lg border border-slate-700/80 bg-slate-900 p-0.5">
            <button
              type="button"
              onClick={() => onFilterChange('all')}
              className={`px-2.5 py-1 rounded-md text-xs font-medium transition-colors ${
                filter === 'all' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              All
            </button>
            <button
              type="button"
              onClick={() => onFilterChange('error')}
              className={`px-2.5 py-1 rounded-md text-xs font-medium transition-colors ${
                filter === 'error' ? 'bg-rose-500/20 text-rose-300' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              Error Only
            </button>
          </div>

          <div className="relative">
            <Search className="h-3.5 w-3.5 text-slate-500 absolute left-2.5 top-1/2 -translate-y-1/2" />
            <input
              type="text"
              value={query}
              onChange={(e) => onQueryChange(e.target.value)}
              placeholder="Search logs..."
              className="pl-8 pr-3 py-1.5 rounded-lg border border-slate-700/80 bg-slate-900/90 text-xs text-slate-200 placeholder-slate-500 focus:border-sky-500 focus:outline-none w-44 sm:w-56"
            />
          </div>

          <div className="px-2">{statusBadge()}</div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => setAutoScroll((v) => !v)}
            className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors ${
              autoScroll
                ? 'border-sky-500/40 bg-sky-500/15 text-sky-300'
                : 'border-slate-700 bg-slate-900 text-slate-400 hover:text-slate-200'
            }`}
          >
            <ArrowDownToLine className="h-3.5 w-3.5" />
            Auto-scroll
          </button>

          <button
            type="button"
            onClick={onTogglePause}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-300 hover:bg-slate-800 transition-colors"
          >
            {paused ? <Play className="h-3.5 w-3.5 text-emerald-400" /> : <Pause className="h-3.5 w-3.5 text-amber-400" />}
            {paused ? 'Resume' : 'Pause'}
          </button>

          <button
            type="button"
            onClick={onReconnect}
            title="Reconnect stream"
            className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-300 hover:bg-slate-800 transition-colors"
          >
            <RotateCw className="h-3.5 w-3.5" />
          </button>

          <button
            type="button"
            onClick={onClear}
            title="Clear viewport"
            className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-300 hover:bg-slate-800 transition-colors"
          >
            <Trash2 className="h-3.5 w-3.5" />
            Clear
          </button>

          <button
            type="button"
            onClick={handleDownload}
            disabled={visibleEvents.length === 0}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-slate-300 hover:bg-slate-800 disabled:opacity-40 transition-colors"
          >
            <Download className="h-3.5 w-3.5" />
            Download
          </button>
        </div>
      </div>

      {/* Log viewport */}
      <div
        ref={viewportRef}
        className="h-[62vh] min-h-[360px] overflow-y-auto p-3 font-mono text-xs leading-relaxed space-y-1"
      >
        {visibleEvents.length === 0 ? (
          <div className="h-full flex items-center justify-center text-slate-500">
            No log lines to display{filter === 'error' ? ' matching Error Only filter' : ''}.
          </div>
        ) : (
          visibleEvents.map((ev, idx) => {
            const hasStack = Boolean(ev.stacktrace && ev.stacktrace.trim().length > 0);
            const isExpanded = Boolean(expanded[idx]);

            return (
              <div
                key={idx}
                className={`rounded-md px-2 py-1 ${
                  ev.is_error
                    ? 'bg-rose-500/8 border-l-2 border-rose-500/70'
                    : 'hover:bg-slate-900/60'
                }`}
              >
                <div className="flex items-start gap-2">
                  {hasStack ? (
                    <button
                      type="button"
                      onClick={() => toggleExpand(idx)}
                      className="mt-0.5 shrink-0 text-slate-400 hover:text-slate-100"
                      aria-label={isExpanded ? 'Collapse stack trace' : 'Expand stack trace'}
                    >
                      {isExpanded ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                    </button>
                  ) : null}

                  {ev.timestamp && (
                    <span className="shrink-0 text-slate-500 select-none">{ev.timestamp}</span>
                  )}

                  {ev.level ? (
                    <LevelBadge level={ev.level} env={ev.env} />
                  ) : ev.stream ? (
                    <span
                      className={`shrink-0 rounded px-1.5 py-0.2 text-[10px] uppercase ${
                        ev.stream === 'stderr'
                          ? 'bg-rose-500/15 text-rose-300'
                          : 'bg-slate-800 text-slate-400'
                      }`}
                    >
                      {ev.stream}
                    </span>
                  ) : null}

                  <span className={`break-all whitespace-pre-wrap ${ev.is_error ? 'text-rose-200' : 'text-slate-200'}`}>
                    {ev.message}
                  </span>

                  {hasStack && (
                    <button
                      type="button"
                      onClick={() => toggleExpand(idx)}
                      className="ml-auto shrink-0 rounded bg-slate-800/90 px-1.5 py-0.5 text-[10px] text-sky-300 hover:bg-slate-700"
                    >
                      {isExpanded ? 'Hide stack' : 'Stack trace'}
                    </button>
                  )}
                </div>

                {hasStack && isExpanded && (
                  <pre className="mt-1.5 ml-6 rounded-md bg-black/50 border border-slate-800/90 p-2.5 text-[11px] text-rose-200/90 overflow-x-auto whitespace-pre-wrap">
                    {ev.stacktrace}
                  </pre>
                )}
              </div>
            );
          })
        )}
      </div>
    </div>
  );
}

function LevelBadge({ level, env }: { level: string; env?: string }) {
  const upper = level.toUpperCase();
  let cls = 'bg-slate-800 text-slate-300';
  if (upper === 'ERROR' || upper === 'CRITICAL' || upper === 'FATAL' || upper === 'ALERT' || upper === 'EMERGENCY') {
    cls = 'bg-rose-500/20 text-rose-300 border border-rose-500/30';
  } else if (upper === 'WARNING' || upper === 'WARN') {
    cls = 'bg-amber-500/20 text-amber-300 border border-amber-500/30';
  } else if (upper === 'INFO' || upper === 'NOTICE') {
    cls = 'bg-sky-500/15 text-sky-300 border border-sky-500/30';
  }
  return (
    <span className={`shrink-0 rounded px-1.5 py-0.2 text-[10px] font-semibold ${cls}`}>
      {env ? `${env}.${upper}` : upper}
    </span>
  );
}

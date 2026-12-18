import type { DeployMode } from '../lib/types';

export function StatusBadge({ status }: { status: string }) {
  const s = (status || 'idle').toLowerCase();

  let style = 'bg-slate-800/80 text-slate-300 border-slate-700';
  let dot = 'bg-slate-400';

  if (s === 'running' || s === 'success' || s === 'online') {
    style = 'bg-emerald-500/10 text-emerald-300 border-emerald-500/30';
    dot = 'bg-emerald-400';
  } else if (s === 'deploying' || s === 'pending' || s === 'restarting') {
    style = 'bg-amber-500/10 text-amber-300 border-amber-500/30';
    dot = 'bg-amber-400 animate-pulse';
  } else if (s === 'error' || s === 'failed' || s === 'dead') {
    style = 'bg-rose-500/10 text-rose-300 border-rose-500/30';
    dot = 'bg-rose-400';
  }

  return (
    <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium ${style}`}>
      <span className={`h-1.5 w-1.5 rounded-full ${dot}`} />
      {status || 'idle'}
    </span>
  );
}

export function ModeBadge({ mode }: { mode: DeployMode | string }) {
  let style = 'bg-slate-800 text-slate-300 border-slate-700';
  if (mode === 'build') {
    style = 'bg-sky-500/10 text-sky-300 border-sky-500/30';
  } else if (mode === 'pull') {
    style = 'bg-violet-500/10 text-violet-300 border-violet-500/30';
  } else if (mode === 'upload') {
    style = 'bg-teal-500/10 text-teal-300 border-teal-500/30';
  }

  return (
    <span className={`inline-flex items-center rounded-md border px-2 py-0.5 font-mono text-xs font-medium uppercase ${style}`}>
      {mode}
    </span>
  );
}

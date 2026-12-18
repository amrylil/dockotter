import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { Box, FileText, Hammer } from 'lucide-react';
import { TerminalLogViewer } from '../components/TerminalLogViewer';
import { useSSE } from '../hooks/useSSE';
import { api } from '../lib/api';
import type { Deployment, LogEvent, Project } from '../lib/types';

type LogTab = 'build' | 'container' | 'applog';

export function Logs() {
  const { id } = useParams<{ id: string }>();
  const [searchParams, setSearchParams] = useSearchParams();

  const initialTab = (searchParams.get('tab') as LogTab) || 'build';
  const [tab, setTab] = useState<LogTab>(
    initialTab === 'container' || initialTab === 'applog' ? initialTab : 'build',
  );

  const [project, setProject] = useState<Project | null>(null);
  const [deployments, setDeployments] = useState<Deployment[]>([]);
  const [selectedDepId, setSelectedDepId] = useState<string>(searchParams.get('deployment') || '');
  const [selectedContainerId, setSelectedContainerId] = useState<string>(searchParams.get('container') || '');

  const [filter, setFilter] = useState<'all' | 'error'>('all');
  const [query, setQuery] = useState('');
  const [paused, setPaused] = useState(false);
  const [events, setEvents] = useState<LogEvent[]>([]);
  const [loadError, setLoadError] = useState('');

  useEffect(() => {
    const paramTab = searchParams.get('tab');
    if (paramTab === 'build' || paramTab === 'container' || paramTab === 'applog') {
      setTab(paramTab);
    }
    const paramDep = searchParams.get('deployment');
    if (paramDep) setSelectedDepId(paramDep);
    const paramCont = searchParams.get('container');
    if (paramCont) setSelectedContainerId(paramCont);
  }, [searchParams]);

  useEffect(() => {
    if (!id) return;
    setLoadError('');
    Promise.all([api.getProject(id), api.listDeployments(id, 30, 0)])
      .then(([projRes, depRes]) => {
        const proj = projRes.project;
        const deps = depRes.deployments ?? [];
        setProject(proj);
        setDeployments(deps);

        setSelectedDepId((cur) => {
          if (cur && deps.some((d) => String(d.id) === cur)) return cur;
          return deps.length > 0 ? String(deps[0].id) : '';
        });

        setSelectedContainerId((cur) => {
          const list = proj.containers ?? [];
          if (cur && list.some((c) => c.short_id === cur || c.id === cur)) return cur;
          return list.length > 0 ? list[0].short_id : '';
        });
      })
      .catch((err) => setLoadError(err instanceof Error ? err.message : 'Failed to load log targets'));
  }, [id]);

  const sseUrl = useMemo(() => {
    if (!id || !project) return null;

    const params = new URLSearchParams();
    params.set('filter', filter);

    if (tab === 'build') {
      if (!selectedDepId) return null;
      return `/api/deployments/${selectedDepId}/logs/stream?${params.toString()}`;
    }
    if (tab === 'container') {
      if (!selectedContainerId) return null;
      params.set('tail', '200');
      return `/api/projects/${id}/containers/${encodeURIComponent(selectedContainerId)}/logs/stream?${params.toString()}`;
    }
    if (!project.custom_log_path) return null;
    params.set('tail', '150');
    return `/api/projects/${id}/applog/stream?${params.toString()}`;
  }, [id, project, tab, selectedDepId, selectedContainerId, filter]);

  useEffect(() => {
    setEvents([]);
  }, [sseUrl]);

  const handleEvent = useCallback((ev: LogEvent) => {
    setEvents((prev) => {
      if (prev.length >= 4000) {
        return [...prev.slice(prev.length - 3999), ev];
      }
      return [...prev, ev];
    });
  }, []);

  const { status: sseStatus, reconnect } = useSSE(sseUrl, {
    paused,
    onEvent: handleEvent,
  });

  const switchTab = (next: LogTab) => {
    setTab(next);
    setPaused(false);
    const nextParams = new URLSearchParams(searchParams);
    nextParams.set('tab', next);
    setSearchParams(nextParams, { replace: true });
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-100">
            Unified Log Viewer {project ? `— ${project.name}` : ''}
          </h1>
          <p className="text-xs text-slate-400">Live SSE streaming for builds, Docker containers, and file logs</p>
        </div>

        {/* Tab switcher */}
        <div className="inline-flex rounded-xl border border-slate-800 bg-[#0d1320] p-1">
          <button
            type="button"
            onClick={() => switchTab('build')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
              tab === 'build' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Hammer className="h-3.5 w-3.5" />
            Build Logs
          </button>
          <button
            type="button"
            onClick={() => switchTab('container')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
              tab === 'container' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Box className="h-3.5 w-3.5" />
            Container Logs
          </button>
          <button
            type="button"
            onClick={() => switchTab('applog')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
              tab === 'applog' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <FileText className="h-3.5 w-3.5" />
            App Logs
          </button>
        </div>
      </div>

      {loadError && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-300">
          {loadError}
        </div>
      )}

      {/* Target selector bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-[#0d1320] px-4 py-2.5 text-xs">
        {tab === 'build' && (
          <div className="flex items-center gap-2.5">
            <span className="text-slate-400">Deployment:</span>
            {deployments.length === 0 ? (
              <span className="text-slate-500">No deployments yet</span>
            ) : (
              <select
                value={selectedDepId}
                onChange={(e) => {
                  setSelectedDepId(e.target.value);
                  const next = new URLSearchParams(searchParams);
                  next.set('deployment', e.target.value);
                  setSearchParams(next, { replace: true });
                }}
                className="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 font-mono text-xs text-slate-200 focus:border-sky-500 focus:outline-none"
              >
                {deployments.map((d) => (
                  <option key={d.id} value={String(d.id)}>
                    #{d.id} • {d.trigger_type} • {d.status} {d.commit_hash ? `(${d.commit_hash.slice(0, 7)})` : ''}
                  </option>
                ))}
              </select>
            )}
          </div>
        )}

        {tab === 'container' && (
          <div className="flex items-center gap-2.5">
            <span className="text-slate-400">Container:</span>
            {!project?.containers || project.containers.length === 0 ? (
              <span className="text-slate-500">No containers found for this project</span>
            ) : (
              <select
                value={selectedContainerId}
                onChange={(e) => {
                  setSelectedContainerId(e.target.value);
                  const next = new URLSearchParams(searchParams);
                  next.set('container', e.target.value);
                  setSearchParams(next, { replace: true });
                }}
                className="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 font-mono text-xs text-slate-200 focus:border-sky-500 focus:outline-none"
              >
                {project.containers.map((c) => (
                  <option key={c.id} value={c.short_id}>
                    {c.name || c.short_id} ({c.service || 'service'} • {c.state})
                  </option>
                ))}
              </select>
            )}
          </div>
        )}

        {tab === 'applog' && (
          <div className="flex flex-wrap items-center gap-2.5">
            <span className="text-slate-400">File:</span>
            {project?.custom_log_path ? (
              <>
                <code className="text-slate-200">{project.custom_log_path}</code>
                <span className="rounded bg-slate-800 px-2 py-0.5 font-mono text-[11px] text-sky-300">
                  parser: {project.log_parser_type}
                </span>
              </>
            ) : (
              <span className="text-amber-300">
                custom_log_path not configured.{' '}
                <Link to={`/projects/${id}/settings`} className="underline hover:text-amber-200">
                  Configure in Settings
                </Link>
              </span>
            )}
          </div>
        )}
      </div>

      <TerminalLogViewer
        events={events}
        sseStatus={sseStatus}
        filter={filter}
        onFilterChange={setFilter}
        query={query}
        onQueryChange={setQuery}
        paused={paused}
        onTogglePause={() => setPaused((p) => !p)}
        onClear={() => setEvents([])}
        onReconnect={() => {
          setEvents([]);
          setPaused(false);
          reconnect();
        }}
        filenamePrefix={`${project?.slug || 'project'}-${tab}`}
      />
    </div>
  );
}

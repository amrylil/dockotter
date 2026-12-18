import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  Cpu,
  HardDrive,
  MemoryStick,
  Plus,
  Rocket,
  Search,
  Server,
  Terminal,
  Upload,
} from 'lucide-react';
import { ModeBadge, StatusBadge } from '../components/StatusBadge';
import { UploadModal } from '../components/UploadModal';
import { api } from '../lib/api';
import { formatBytes, formatDateTime, formatUptime } from '../lib/format';
import type { HostMetrics, NodeInfo, Project } from '../lib/types';

export function Overview() {
  const [metrics, setMetrics] = useState<HostMetrics | null>(null);
  const [projects, setProjects] = useState<Project[]>([]);
  const [nodes, setNodes] = useState<NodeInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState('');
  const [busyId, setBusyId] = useState<number | null>(null);
  const [uploadTarget, setUploadTarget] = useState<Project | null>(null);
  const [error, setError] = useState('');
  const navigate = useNavigate();

  const loadProjects = async () => {
    try {
      const [projRes, nodesRes] = await Promise.all([
        api.listProjects(),
        api.listNodes().catch(() => ({ nodes: [] as NodeInfo[] })),
      ]);
      setProjects(projRes.projects ?? []);
      setNodes(nodesRes.nodes ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load projects');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    let active = true;

    const loadMetrics = () => {
      api
        .getHostMetrics()
        .then((snap) => {
          if (active) setMetrics(snap);
        })
        .catch(() => {});
    };

    loadMetrics();
    void loadProjects();

    const timer = window.setInterval(loadMetrics, 4000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, []);

  const nodeNames = useMemo(() => {
    const map: Record<number, NodeInfo> = {};
    for (const n of nodes) {
      map[n.id] = n;
    }
    return map;
  }, [nodes]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return projects;
    return projects.filter(
      (p) =>
        p.name.toLowerCase().includes(q) ||
        p.slug.toLowerCase().includes(q) ||
        p.deploy_mode.toLowerCase().includes(q),
    );
  }, [projects, search]);

  const handleQuickDeploy = async (proj: Project) => {
    if (proj.deploy_mode === 'upload') {
      setUploadTarget(proj);
      return;
    }
    setBusyId(proj.id);
    setError('');
    try {
      const res = await api.triggerDeploy(proj.id);
      navigate(`/projects/${proj.id}/logs?tab=build&deployment=${res.deployment.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to trigger deployment');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-100">Overview</h1>
          <p className="text-xs text-slate-400">Host telemetry and managed Docker Compose stacks</p>
        </div>
        <Link
          to="/projects/new"
          className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 transition-colors"
        >
          <Plus className="h-4 w-4" />
          New Project
        </Link>
      </div>

      {/* Host metrics */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <MetricCard
          icon={<Cpu className="h-4 w-4 text-sky-400" />}
          label="CPU Usage"
          value={metrics ? `${metrics.cpu_percent.toFixed(1)}%` : '—'}
          sub={metrics ? `${metrics.cpu_cores} cores` : 'Loading...'}
          percent={metrics?.cpu_percent ?? 0}
          barColor="bg-sky-500"
        />
        <MetricCard
          icon={<MemoryStick className="h-4 w-4 text-violet-400" />}
          label="Memory"
          value={metrics ? `${metrics.memory.used_percent.toFixed(1)}%` : '—'}
          sub={
            metrics
              ? `${formatBytes(metrics.memory.used_bytes)} / ${formatBytes(metrics.memory.total_bytes)}`
              : 'Loading...'
          }
          percent={metrics?.memory.used_percent ?? 0}
          barColor="bg-violet-500"
        />
        <MetricCard
          icon={<HardDrive className="h-4 w-4 text-teal-400" />}
          label="Disk (Data)"
          value={metrics ? `${metrics.disk_data.used_percent.toFixed(1)}%` : '—'}
          sub={
            metrics
              ? `${formatBytes(metrics.disk_data.used_bytes)} / ${formatBytes(metrics.disk_data.total_bytes)}`
              : 'Loading...'
          }
          percent={metrics?.disk_data.used_percent ?? 0}
          barColor="bg-teal-500"
        />
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-4 flex flex-col justify-between">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>Host Node</span>
            <Server className="h-4 w-4 text-emerald-400" />
          </div>
          <div className="mt-2">
            <div className="text-lg font-semibold text-slate-100 truncate">
              {metrics ? metrics.hostname : '—'}
            </div>
            <div className="text-xs text-slate-400 mt-0.5">
              {metrics ? `Uptime ${formatUptime(metrics.uptime_seconds)} • ${metrics.platform || metrics.os}/${metrics.arch}` : 'Loading...'}
            </div>
          </div>
        </div>
      </div>

      {error && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-300">
          {error}
        </div>
      )}

      {/* Projects list */}
      <div className="rounded-xl border border-slate-800 bg-[#0d1320] overflow-hidden">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-slate-800">
          <h2 className="text-sm font-semibold text-slate-200">
            Projects <span className="font-mono text-xs text-slate-400">({projects.length})</span>
          </h2>
          <div className="relative">
            <Search className="h-3.5 w-3.5 text-slate-500 absolute left-2.5 top-1/2 -translate-y-1/2" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Filter projects..."
              className="pl-8 pr-3 py-1.5 rounded-lg border border-slate-700/80 bg-slate-900 text-xs text-slate-200 placeholder-slate-500 focus:border-sky-500 focus:outline-none w-52"
            />
          </div>
        </div>

        {loading ? (
          <div className="p-8 text-center text-xs text-slate-400">Loading projects...</div>
        ) : filtered.length === 0 ? (
          <div className="p-8 text-center space-y-2">
            <p className="text-sm text-slate-300">
              {projects.length === 0 ? 'No projects configured yet.' : 'No projects match your filter.'}
            </p>
            {projects.length === 0 && (
              <Link
                to="/projects/new"
                className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500/15 border border-sky-500/30 px-3 py-1.5 text-xs font-medium text-sky-300 hover:bg-sky-500/25"
              >
                <Plus className="h-3.5 w-3.5" />
                Create your first project
              </Link>
            )}
          </div>
        ) : (
          <div className="divide-y divide-slate-800/80">
            {filtered.map((proj) => (
              <div
                key={proj.id}
                className="flex flex-col md:flex-row md:items-center justify-between gap-4 px-4 py-3.5 hover:bg-slate-900/40 transition-colors"
              >
                <div className="space-y-1 min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <Link
                      to={`/projects/${proj.id}`}
                      className="text-sm font-semibold text-slate-100 hover:text-sky-300 transition-colors"
                    >
                      {proj.name}
                    </Link>
                    <ModeBadge mode={proj.deploy_mode} />
                    <StatusBadge status={proj.status} />
                    {nodeNames[proj.node_id] && (
                      <span className="inline-flex items-center gap-1 rounded-md border border-slate-700/80 bg-slate-900 px-1.5 py-0.5 font-mono text-[10px] text-slate-300">
                        <Server className="h-2.5 w-2.5 text-sky-400" />
                        {nodeNames[proj.node_id].name}
                      </span>
                    )}
                  </div>
                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-400">
                    <span className="font-mono text-slate-300">{proj.slug}</span>
                    <span>
                      Containers:{' '}
                      <span className="font-mono text-slate-200">
                        {proj.container_summary?.running ?? 0}/{proj.container_summary?.total ?? 0}
                      </span>{' '}
                      running
                    </span>
                    <span>Updated {formatDateTime(proj.updated_at)}</span>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2 shrink-0">
                  <button
                    type="button"
                    disabled={busyId === proj.id}
                    onClick={() => handleQuickDeploy(proj)}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500/15 border border-sky-500/30 px-3 py-1.5 text-xs font-medium text-sky-300 hover:bg-sky-500/25 disabled:opacity-40"
                  >
                    {proj.deploy_mode === 'upload' ? (
                      <>
                        <Upload className="h-3.5 w-3.5" />
                        Upload
                      </>
                    ) : (
                      <>
                        <Rocket className="h-3.5 w-3.5" />
                        {busyId === proj.id ? 'Queueing...' : 'Deploy'}
                      </>
                    )}
                  </button>

                  <Link
                    to={`/projects/${proj.id}/logs`}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-300 hover:bg-slate-800"
                  >
                    <Terminal className="h-3.5 w-3.5" />
                    Logs
                  </Link>

                  <Link
                    to={`/projects/${proj.id}`}
                    className="inline-flex items-center rounded-lg border border-slate-700 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
                  >
                    Detail
                  </Link>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {uploadTarget && (
        <UploadModal
          projectId={uploadTarget.id}
          projectName={uploadTarget.name}
          onClose={() => setUploadTarget(null)}
          onSuccess={(dep) => {
            const pid = uploadTarget.id;
            setUploadTarget(null);
            navigate(`/projects/${pid}/logs?tab=build&deployment=${dep.id}`);
          }}
        />
      )}
    </div>
  );
}

function MetricCard({
  icon,
  label,
  value,
  sub,
  percent,
  barColor,
}: {
  icon: React.ReactNode;
  label: string;
  value: string;
  sub: string;
  percent: number;
  barColor: string;
}) {
  const clamped = Math.max(0, Math.min(100, percent));
  return (
    <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-4 space-y-2.5">
      <div className="flex items-center justify-between text-xs text-slate-400">
        <span>{label}</span>
        {icon}
      </div>
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-xl font-semibold text-slate-100 font-mono">{value}</span>
        <span className="text-[11px] text-slate-400 truncate">{sub}</span>
      </div>
      <div className="h-1.5 w-full rounded-full bg-slate-800 overflow-hidden">
        <div className={`h-full ${barColor} transition-all duration-300`} style={{ width: `${clamped}%` }} />
      </div>
    </div>
  );
}

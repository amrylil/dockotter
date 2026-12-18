import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  KeyRound,
  Play,
  RefreshCw,
  Rocket,
  RotateCcw,
  Settings,
  Square,
  Terminal,
  Upload,
} from 'lucide-react';
import { ModeBadge, StatusBadge } from '../components/StatusBadge';
import { UploadModal } from '../components/UploadModal';
import { api } from '../lib/api';
import { formatDateTime, formatDuration } from '../lib/format';
import type { Deployment, Project } from '../lib/types';

export function ProjectDetail() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();

  const [project, setProject] = useState<Project | null>(null);
  const [deployments, setDeployments] = useState<Deployment[]>([]);
  const [totalDeps, setTotalDeps] = useState(0);
  const [loading, setLoading] = useState(true);
  const [busyAction, setBusyAction] = useState('');
  const [imageTagInput, setImageTagInput] = useState('');
  const [showUpload, setShowUpload] = useState(false);
  const [rollbackTarget, setRollbackTarget] = useState<Deployment | null>(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const loadData = useCallback(async () => {
    if (!id) return;
    try {
      const [projRes, depRes] = await Promise.all([api.getProject(id), api.listDeployments(id, 25, 0)]);
      setProject(projRes.project);
      setDeployments(depRes.deployments ?? []);
      setTotalDeps(depRes.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load project');
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    setLoading(true);
    void loadData();
    const timer = window.setInterval(() => {
      void loadData();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [loadData]);

  const handleAction = async (action: 'start' | 'stop' | 'restart') => {
    if (!id) return;
    setBusyAction(action);
    setError('');
    setNotice('');
    try {
      const res = await api.projectAction(id, action);
      setNotice(`Action "${action}" finished (status: ${res.status}).`);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : `Failed to ${action} project`);
    } finally {
      setBusyAction('');
    }
  };

  const handleDeploy = async () => {
    if (!id || !project) return;
    if (project.deploy_mode === 'upload') {
      setShowUpload(true);
      return;
    }
    setBusyAction('deploy');
    setError('');
    try {
      const res = await api.triggerDeploy(id, imageTagInput.trim() || undefined);
      navigate(`/projects/${id}/logs?tab=build&deployment=${res.deployment.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to trigger deploy');
      setBusyAction('');
    }
  };

  const confirmRollback = async () => {
    if (!id || !rollbackTarget) return;
    setBusyAction('rollback');
    setError('');
    try {
      const res = await api.rollbackProject(id, { deployment_id: rollbackTarget.id });
      setRollbackTarget(null);
      navigate(`/projects/${id}/logs?tab=build&deployment=${res.deployment.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Rollback failed');
      setBusyAction('');
      setRollbackTarget(null);
    }
  };

  if (loading) {
    return <div className="p-6 text-xs text-slate-400">Loading project detail...</div>;
  }

  if (!project) {
    return <div className="p-6 text-xs text-rose-300">{error || 'Project not found'}</div>;
  }

  return (
    <div className="space-y-6">
      {/* Header & actions */}
      <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-xl font-semibold text-slate-100">{project.name}</h1>
            <ModeBadge mode={project.deploy_mode} />
            <StatusBadge status={project.status} />
          </div>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-400 font-mono">
            <span>{project.slug}</span>
            <span>{project.work_dir}</span>
            <span>{project.compose_file}</span>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {project.deploy_mode === 'pull' && (
            <input
              type="text"
              value={imageTagInput}
              onChange={(e) => setImageTagInput(e.target.value)}
              placeholder="Optional IMAGE_TAG"
              className="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 font-mono text-xs text-slate-200 placeholder-slate-500 w-40 focus:border-sky-500 focus:outline-none"
            />
          )}

          <button
            type="button"
            disabled={busyAction !== ''}
            onClick={handleDeploy}
            className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500 px-3.5 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
          >
            {project.deploy_mode === 'upload' ? (
              <>
                <Upload className="h-3.5 w-3.5" />
                Upload Image
              </>
            ) : (
              <>
                <Rocket className="h-3.5 w-3.5" />
                {busyAction === 'deploy' ? 'Starting...' : 'Deploy Now'}
              </>
            )}
          </button>

          <button
            type="button"
            disabled={busyAction !== ''}
            onClick={() => handleAction('start')}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-emerald-300 hover:bg-slate-800 disabled:opacity-40"
          >
            <Play className="h-3.5 w-3.5" />
            Start
          </button>
          <button
            type="button"
            disabled={busyAction !== ''}
            onClick={() => handleAction('stop')}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-rose-300 hover:bg-slate-800 disabled:opacity-40"
          >
            <Square className="h-3.5 w-3.5" />
            Stop
          </button>
          <button
            type="button"
            disabled={busyAction !== ''}
            onClick={() => handleAction('restart')}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-2 text-xs text-amber-300 hover:bg-slate-800 disabled:opacity-40"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            Restart
          </button>

          <Link
            to={`/projects/${project.id}/logs`}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-200 hover:bg-slate-800"
          >
            <Terminal className="h-3.5 w-3.5" />
            Logs
          </Link>
          <Link
            to={`/projects/${project.id}/env`}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-200 hover:bg-slate-800"
          >
            <KeyRound className="h-3.5 w-3.5" />
            Env
          </Link>
          <Link
            to={`/projects/${project.id}/settings`}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-200 hover:bg-slate-800"
          >
            <Settings className="h-3.5 w-3.5" />
          </Link>
        </div>
      </div>

      {notice && (
        <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-4 py-2.5 text-xs text-emerald-300">
          {notice}
        </div>
      )}
      {error && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-300">
          {error}
        </div>
      )}

      {/* Containers */}
      <div className="rounded-xl border border-slate-800 bg-[#0d1320] overflow-hidden">
        <div className="px-4 py-3 border-b border-slate-800 flex items-center justify-between">
          <h2 className="text-sm font-semibold text-slate-200">
            Containers <span className="font-mono text-xs text-slate-400">({project.containers?.length ?? 0})</span>
          </h2>
          <span className="text-xs text-slate-400">
            {project.container_summary?.running ?? 0} running / {project.container_summary?.total ?? 0} total
          </span>
        </div>

        {!project.containers || project.containers.length === 0 ? (
          <div className="p-6 text-center text-xs text-slate-500">
            No containers found for Compose project <span className="font-mono">{project.slug}</span>.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-slate-900/70 text-slate-400 border-b border-slate-800">
                <tr>
                  <th className="px-4 py-2.5 font-medium">Name</th>
                  <th className="px-4 py-2.5 font-medium">Service</th>
                  <th className="px-4 py-2.5 font-medium">Image</th>
                  <th className="px-4 py-2.5 font-medium">State</th>
                  <th className="px-4 py-2.5 font-medium">Ports</th>
                  <th className="px-4 py-2.5 font-medium text-right">Logs</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/80">
                {project.containers.map((c) => (
                  <tr key={c.id} className="hover:bg-slate-900/40">
                    <td className="px-4 py-2.5 font-mono text-slate-200">{c.name || c.short_id}</td>
                    <td className="px-4 py-2.5 font-mono text-slate-300">{c.service || '—'}</td>
                    <td className="px-4 py-2.5 font-mono text-slate-400 max-w-xs truncate">{c.image}</td>
                    <td className="px-4 py-2.5">
                      <StatusBadge status={c.state} />
                    </td>
                    <td className="px-4 py-2.5 font-mono text-slate-400">
                      {c.ports && c.ports.length > 0
                        ? c.ports
                            .map((p) => (p.public_port ? `${p.public_port}->${p.private_port}/${p.type}` : `${p.private_port}/${p.type}`))
                            .join(', ')
                        : '—'}
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      <Link
                        to={`/projects/${project.id}/logs?tab=container&container=${encodeURIComponent(c.short_id)}`}
                        className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] text-sky-300 hover:bg-slate-800"
                      >
                        <Terminal className="h-3 w-3" />
                        Logs
                      </Link>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Deployments history */}
      <div className="rounded-xl border border-slate-800 bg-[#0d1320] overflow-hidden">
        <div className="px-4 py-3 border-b border-slate-800 flex items-center justify-between">
          <h2 className="text-sm font-semibold text-slate-200">
            Deployment History <span className="font-mono text-xs text-slate-400">({totalDeps})</span>
          </h2>
        </div>

        {deployments.length === 0 ? (
          <div className="p-6 text-center text-xs text-slate-500">No deployments recorded yet.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-slate-900/70 text-slate-400 border-b border-slate-800">
                <tr>
                  <th className="px-4 py-2.5 font-medium">ID</th>
                  <th className="px-4 py-2.5 font-medium">Trigger</th>
                  <th className="px-4 py-2.5 font-medium">Commit / Image Tag</th>
                  <th className="px-4 py-2.5 font-medium">Status</th>
                  <th className="px-4 py-2.5 font-medium">Started</th>
                  <th className="px-4 py-2.5 font-medium">Duration</th>
                  <th className="px-4 py-2.5 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/80">
                {deployments.map((d) => (
                  <tr key={d.id} className="hover:bg-slate-900/40">
                    <td className="px-4 py-2.5 font-mono text-slate-300">#{d.id}</td>
                    <td className="px-4 py-2.5 font-mono uppercase text-slate-300">{d.trigger_type}</td>
                    <td className="px-4 py-2.5 max-w-xs">
                      <div className="font-mono text-slate-200 truncate">
                        {d.commit_hash ? d.commit_hash.slice(0, 8) : d.image_tag || '—'}
                      </div>
                      {d.commit_message && (
                        <div className="text-[11px] text-slate-400 truncate">{d.commit_message}</div>
                      )}
                      {d.commit_hash && d.image_tag && (
                        <div className="font-mono text-[10px] text-slate-500 truncate">{d.image_tag}</div>
                      )}
                    </td>
                    <td className="px-4 py-2.5">
                      <StatusBadge status={d.status} />
                    </td>
                    <td className="px-4 py-2.5 text-slate-400 whitespace-nowrap">{formatDateTime(d.started_at)}</td>
                    <td className="px-4 py-2.5 font-mono text-slate-400 whitespace-nowrap">
                      {formatDuration(d.started_at, d.finished_at)}
                    </td>
                    <td className="px-4 py-2.5 text-right whitespace-nowrap space-x-2">
                      <Link
                        to={`/projects/${project.id}/logs?tab=build&deployment=${d.id}`}
                        className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1 text-[11px] text-slate-200 hover:bg-slate-800"
                      >
                        View Log
                      </Link>
                      {d.status === 'success' && (
                        <button
                          type="button"
                          onClick={() => setRollbackTarget(d)}
                          className="inline-flex items-center gap-1 rounded-md border border-amber-500/30 bg-amber-500/10 px-2.5 py-1 text-[11px] text-amber-300 hover:bg-amber-500/20"
                        >
                          <RotateCcw className="h-3 w-3" />
                          Rollback
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {showUpload && (
        <UploadModal
          projectId={project.id}
          projectName={project.name}
          onClose={() => setShowUpload(false)}
          onSuccess={(dep) => {
            setShowUpload(false);
            navigate(`/projects/${project.id}/logs?tab=build&deployment=${dep.id}`);
          }}
        />
      )}

      {rollbackTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
          <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-[#0d1320] p-5 space-y-4">
            <h3 className="text-base font-semibold text-slate-100">Confirm Rollback</h3>
            <p className="text-xs text-slate-300">
              Rollback <span className="font-semibold">{project.name}</span> to deployment{' '}
              <span className="font-mono text-amber-300">#{rollbackTarget.id}</span>
              {rollbackTarget.image_tag ? ` (${rollbackTarget.image_tag})` : ''}?
            </p>
            <div className="flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setRollbackTarget(null)}
                className="rounded-lg border border-slate-700 px-3.5 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={busyAction === 'rollback'}
                onClick={confirmRollback}
                className="rounded-lg bg-amber-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
              >
                {busyAction === 'rollback' ? 'Rolling back...' : 'Confirm Rollback'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

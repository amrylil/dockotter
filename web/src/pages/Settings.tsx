import { FormEvent, useEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Check, Copy, RefreshCw, Save, Trash2 } from 'lucide-react';
import { api } from '../lib/api';
import type { DeployMode, LogParserType, NodeInfo, Project } from '../lib/types';

export function Settings() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();

  const [project, setProject] = useState<Project | null>(null);
  const [nodes, setNodes] = useState<NodeInfo[]>([]);
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [deployMode, setDeployMode] = useState<DeployMode>('build');
  const [nodeId, setNodeId] = useState<number>(1);
  const [workDir, setWorkDir] = useState('');
  const [composeFile, setComposeFile] = useState('docker-compose.yml');
  const [gitRepoUrl, setGitRepoUrl] = useState('');
  const [gitBranch, setGitBranch] = useState('main');
  const [gitToken, setGitToken] = useState('');
  const [clearGitToken, setClearGitToken] = useState(false);

  const [registryUrl, setRegistryUrl] = useState('');
  const [registryUser, setRegistryUser] = useState('');
  const [registryPass, setRegistryPass] = useState('');
  const [clearRegistryPass, setClearRegistryPass] = useState(false);
  const [imageRef, setImageRef] = useState('');

  const [customLogPath, setCustomLogPath] = useState('');
  const [logParserType, setLogParserType] = useState<LogParserType>('plain');

  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [copiedKey, setCopiedKey] = useState('');
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  const syncFromProject = (p: Project) => {
    setProject(p);
    setName(p.name);
    setSlug(p.slug);
    setDeployMode(p.deploy_mode);
    setNodeId(p.node_id || 1);
    setWorkDir(p.work_dir);
    setComposeFile(p.compose_file || 'docker-compose.yml');
    setGitRepoUrl(p.git_repo_url || '');
    setGitBranch(p.git_branch || 'main');
    setGitToken('');
    setClearGitToken(false);
    setRegistryUrl(p.registry_url || '');
    setRegistryUser(p.registry_user || '');
    setRegistryPass('');
    setClearRegistryPass(false);
    setImageRef(p.image_ref || '');
    setCustomLogPath(p.custom_log_path || '');
    setLogParserType(p.log_parser_type || 'plain');
  };

  useEffect(() => {
    api
      .listNodes()
      .then((res) => setNodes(res.nodes ?? []))
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (!id) return;
    setLoading(true);
    api
      .getProject(id)
      .then((res) => syncFromProject(res.project))
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load project'))
      .finally(() => setLoading(false));
  }, [id]);

  const handleSave = async (e: FormEvent, rotateSecret = false) => {
    e.preventDefault();
    if (!id) return;
    setSaving(true);
    setError('');
    setMessage('');

    try {
      const res = await api.updateProject(id, {
        name: name.trim(),
        slug: slug.trim(),
        deploy_mode: deployMode,
        work_dir: workDir.trim(),
        compose_file: composeFile.trim() || 'docker-compose.yml',
        git_repo_url: gitRepoUrl.trim(),
        git_branch: gitBranch.trim() || 'main',
        git_token: gitToken || undefined,
        clear_git_token: clearGitToken || undefined,
        registry_url: registryUrl.trim(),
        registry_user: registryUser.trim(),
        registry_pass: registryPass || undefined,
        clear_registry_pass: clearRegistryPass || undefined,
        image_ref: imageRef.trim(),
        custom_log_path: customLogPath.trim(),
        log_parser_type: logParserType,
        node_id: nodeId,
        rotate_webhook_secret: rotateSecret || undefined,
      });
      syncFromProject(res.project);
      setMessage(rotateSecret ? 'Settings saved and webhook secret rotated.' : 'Project settings saved.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update project');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async () => {
    if (!id) return;
    setDeleting(true);
    setError('');
    try {
      await api.deleteProject(id);
      navigate('/', { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete project');
      setDeleting(false);
    }
  };

  const copyText = async (key: string, val: string) => {
    await navigator.clipboard.writeText(val);
    setCopiedKey(key);
    window.setTimeout(() => setCopiedKey(''), 1800);
  };

  if (loading) {
    return <div className="text-xs text-slate-400 p-6">Loading settings...</div>;
  }

  if (!project) {
    return <div className="text-xs text-rose-300 p-6">{error || 'Project not found'}</div>;
  }

  const origin = window.location.origin;
  const ghWebhook = `${origin}/api/webhooks/github/${project.slug}`;
  const glWebhook = `${origin}/api/webhooks/gitlab/${project.slug}`;

  return (
    <div className="max-w-3xl space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-slate-100">Project Settings — {project.name}</h1>
        <p className="text-xs text-slate-400">Update deployment configuration, webhooks, credentials, and logs</p>
      </div>

      <form onSubmit={(e) => handleSave(e, false)} className="space-y-6">
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-5 space-y-4">
          <h2 className="text-sm font-semibold text-slate-200">General</h2>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-slate-300">Project Name *</span>
              <input type="text" required value={name} onChange={(e) => setName(e.target.value)} className={inputCls} />
            </label>
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-slate-300">Slug *</span>
              <input type="text" required value={slug} onChange={(e) => setSlug(e.target.value)} className={`${inputCls} font-mono`} />
            </label>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-slate-300">Deploy Mode</span>
              <select value={deployMode} onChange={(e) => setDeployMode(e.target.value as DeployMode)} className={inputCls}>
                <option value="build">build</option>
                <option value="pull">pull</option>
                <option value="upload">upload</option>
              </select>
            </label>
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-slate-300">Target Node</span>
              <select value={nodeId} onChange={(e) => setNodeId(Number(e.target.value))} className={inputCls}>
                {nodes.length === 0 ? (
                  <option value={1}>local (controller)</option>
                ) : (
                  nodes.map((n) => (
                    <option key={n.id} value={n.id}>
                      {n.name} ({n.status})
                    </option>
                  ))
                )}
              </select>
            </label>
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-slate-300">Work Directory *</span>
              <input type="text" required value={workDir} onChange={(e) => setWorkDir(e.target.value)} className={`${inputCls} font-mono`} />
            </label>
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-slate-300">Compose File</span>
              <input type="text" value={composeFile} onChange={(e) => setComposeFile(e.target.value)} className={`${inputCls} font-mono`} />
            </label>
          </div>
        </div>

        {/* Mode-specific settings */}
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-5 space-y-4">
          <h2 className="text-sm font-semibold text-slate-200 uppercase font-mono">Mode: {deployMode}</h2>

          {deployMode === 'build' && (
            <div className="space-y-4">
              <label className="block space-y-1.5">
                <span className="text-xs font-medium text-slate-300">Git Repo URL</span>
                <input type="text" value={gitRepoUrl} onChange={(e) => setGitRepoUrl(e.target.value)} className={`${inputCls} font-mono`} />
              </label>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <label className="block space-y-1.5">
                  <span className="text-xs font-medium text-slate-300">Git Branch</span>
                  <input type="text" value={gitBranch} onChange={(e) => setGitBranch(e.target.value)} className={`${inputCls} font-mono`} />
                </label>
                <div className="space-y-1.5">
                  <span className="block text-xs font-medium text-slate-300">
                    Git Token {project.has_git_token ? '(saved — leave empty to keep)' : '(none)'}
                  </span>
                  <input
                    type="password"
                    value={gitToken}
                    onChange={(e) => setGitToken(e.target.value)}
                    placeholder={project.has_git_token ? '•••••••• (unchanged)' : 'Enter new token'}
                    className={inputCls}
                  />
                  {project.has_git_token && (
                    <label className="inline-flex items-center gap-1.5 text-[11px] text-slate-400">
                      <input type="checkbox" checked={clearGitToken} onChange={(e) => setClearGitToken(e.target.checked)} />
                      Clear stored git token
                    </label>
                  )}
                </div>
              </div>
            </div>
          )}

          {deployMode === 'pull' && (
            <div className="space-y-4">
              <label className="block space-y-1.5">
                <span className="text-xs font-medium text-slate-300">Image Reference</span>
                <input type="text" value={imageRef} onChange={(e) => setImageRef(e.target.value)} className={`${inputCls} font-mono`} />
              </label>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <label className="block space-y-1.5">
                  <span className="text-xs font-medium text-slate-300">Registry URL</span>
                  <input type="text" value={registryUrl} onChange={(e) => setRegistryUrl(e.target.value)} className={`${inputCls} font-mono`} />
                </label>
                <label className="block space-y-1.5">
                  <span className="text-xs font-medium text-slate-300">Registry User</span>
                  <input type="text" value={registryUser} onChange={(e) => setRegistryUser(e.target.value)} className={inputCls} />
                </label>
                <div className="space-y-1.5">
                  <span className="block text-xs font-medium text-slate-300">
                    Registry Password {project.has_registry_pass ? '(saved)' : ''}
                  </span>
                  <input
                    type="password"
                    value={registryPass}
                    onChange={(e) => setRegistryPass(e.target.value)}
                    placeholder={project.has_registry_pass ? '•••••••• (unchanged)' : 'Enter password'}
                    className={inputCls}
                  />
                  {project.has_registry_pass && (
                    <label className="inline-flex items-center gap-1.5 text-[11px] text-slate-400">
                      <input type="checkbox" checked={clearRegistryPass} onChange={(e) => setClearRegistryPass(e.target.checked)} />
                      Clear stored password
                    </label>
                  )}
                </div>
              </div>
            </div>
          )}

          {deployMode === 'upload' && (
            <div className="space-y-3">
              <label className="block space-y-1.5">
                <span className="text-xs font-medium text-slate-300">Target Image Reference</span>
                <input type="text" value={imageRef} onChange={(e) => setImageRef(e.target.value)} className={`${inputCls} font-mono`} />
              </label>
              <div className="rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs text-slate-400">
                Export command: <code className="text-slate-200">docker save {imageRef || 'app:latest'} | gzip &gt; app.tar.gz</code>
              </div>
            </div>
          )}
        </div>

        {/* Webhooks */}
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-200">Webhooks (GitHub &amp; GitLab)</h2>
            <button
              type="button"
              disabled={saving}
              onClick={(e) => handleSave(e as unknown as FormEvent, true)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-2.5 py-1 text-xs text-slate-300 hover:bg-slate-800"
            >
              <RefreshCw className="h-3 w-3" />
              Rotate Secret
            </button>
          </div>

          <CopyRow label="GitHub Webhook URL" value={ghWebhook} copied={copiedKey === 'gh'} onCopy={() => copyText('gh', ghWebhook)} />
          <CopyRow label="GitLab Webhook URL" value={glWebhook} copied={copiedKey === 'gl'} onCopy={() => copyText('gl', glWebhook)} />
          <CopyRow label="Webhook Secret" value={project.webhook_secret} copied={copiedKey === 'sec'} onCopy={() => copyText('sec', project.webhook_secret)} />
        </div>

        {/* Logs */}
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-5 space-y-4">
          <h2 className="text-sm font-semibold text-slate-200">App Log Observability</h2>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <label className="block space-y-1.5 sm:col-span-2">
              <span className="text-xs font-medium text-slate-300">Custom Log Path</span>
              <input type="text" value={customLogPath} onChange={(e) => setCustomLogPath(e.target.value)} className={`${inputCls} font-mono`} />
            </label>
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-slate-300">Log Parser Type</span>
              <select value={logParserType} onChange={(e) => setLogParserType(e.target.value as LogParserType)} className={inputCls}>
                <option value="plain">plain</option>
                <option value="laravel">laravel</option>
                <option value="json">json</option>
              </select>
            </label>
          </div>
        </div>

        {message && (
          <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-4 py-2.5 text-xs text-emerald-300">
            {message}
          </div>
        )}
        {error && (
          <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-300">
            {error}
          </div>
        )}

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
          >
            <Save className="h-3.5 w-3.5" />
            {saving ? 'Saving...' : 'Save Changes'}
          </button>
        </div>
      </form>

      {/* Danger zone */}
      <div className="rounded-xl border border-rose-500/30 bg-rose-950/15 p-5 space-y-3">
        <h2 className="text-sm font-semibold text-rose-300">Danger Zone</h2>
        <p className="text-xs text-slate-400">
          Deleting this project removes its database record, encrypted env vars, and deployment history (files on disk are preserved).
        </p>
        {!confirmDelete ? (
          <button
            type="button"
            onClick={() => setConfirmDelete(true)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-rose-500/40 bg-rose-500/15 px-3.5 py-2 text-xs font-medium text-rose-300 hover:bg-rose-500/25"
          >
            <Trash2 className="h-3.5 w-3.5" />
            Delete Project
          </button>
        ) : (
          <div className="flex flex-wrap items-center gap-2.5">
            <span className="text-xs text-rose-200 font-medium">Confirm deleting {project.name}?</span>
            <button
              type="button"
              disabled={deleting}
              onClick={handleDelete}
              className="rounded-lg bg-rose-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-rose-500 disabled:opacity-50"
            >
              {deleting ? 'Deleting...' : 'Yes, Delete'}
            </button>
            <button
              type="button"
              onClick={() => setConfirmDelete(false)}
              className="rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
            >
              Cancel
            </button>
          </div>
        )}
      </div>
    </div>
  );
}

const inputCls =
  'w-full rounded-lg border border-slate-700/80 bg-slate-900 px-3 py-2 text-xs text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none';

function CopyRow({
  label,
  value,
  copied,
  onCopy,
}: {
  label: string;
  value: string;
  copied: boolean;
  onCopy: () => void;
}) {
  return (
    <div className="space-y-1">
      <div className="text-[11px] font-medium text-slate-400">{label}</div>
      <div className="flex items-center gap-2">
        <input
          type="text"
          readOnly
          value={value}
          className="flex-1 rounded-lg border border-slate-800 bg-slate-950 px-3 py-1.5 font-mono text-xs text-slate-300"
        />
        <button
          type="button"
          onClick={onCopy}
          className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
        >
          {copied ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
    </div>
  );
}

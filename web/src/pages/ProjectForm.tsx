import { FormEvent, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Save } from 'lucide-react';
import { api } from '../lib/api';
import { slugify } from '../lib/format';
import type { DeployMode, LogParserType, NodeInfo, ProjectPayload } from '../lib/types';

export function ProjectForm() {
  const navigate = useNavigate();
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [deployMode, setDeployMode] = useState<DeployMode>('build');
  const [nodeId, setNodeId] = useState<number>(1);
  const [nodes, setNodes] = useState<NodeInfo[]>([]);
  const [workDir, setWorkDir] = useState('/var/www/');
  const [composeFile, setComposeFile] = useState('docker-compose.yml');

  const [gitRepoUrl, setGitRepoUrl] = useState('');
  const [gitBranch, setGitBranch] = useState('main');
  const [gitToken, setGitToken] = useState('');

  const [registryUrl, setRegistryUrl] = useState('');
  const [registryUser, setRegistryUser] = useState('');
  const [registryPass, setRegistryPass] = useState('');
  const [imageRef, setImageRef] = useState('');

  const [customLogPath, setCustomLogPath] = useState('');
  const [logParserType, setLogParserType] = useState<LogParserType>('plain');

  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    api
      .listNodes()
      .then((res) => setNodes(res.nodes ?? []))
      .catch(() => {});
  }, []);

  const handleNameChange = (val: string) => {
    setName(val);
    if (!slugTouched) {
      const nextSlug = slugify(val);
      setSlug(nextSlug);
      setWorkDir(nextSlug ? `/var/www/${nextSlug}` : '/var/www/');
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setSubmitting(true);

    const payload: ProjectPayload = {
      name: name.trim(),
      slug: slug.trim() || undefined,
      deploy_mode: deployMode,
      work_dir: workDir.trim(),
      compose_file: composeFile.trim() || 'docker-compose.yml',
      git_repo_url: gitRepoUrl.trim() || undefined,
      git_branch: gitBranch.trim() || 'main',
      git_token: gitToken || undefined,
      registry_url: registryUrl.trim() || undefined,
      registry_user: registryUser.trim() || undefined,
      registry_pass: registryPass || undefined,
      image_ref: imageRef.trim() || undefined,
      custom_log_path: customLogPath.trim() || undefined,
      log_parser_type: logParserType,
      node_id: nodeId,
    };

    try {
      const res = await api.createProject(payload);
      navigate(`/projects/${res.project.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create project');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="max-w-3xl space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-slate-100">Create New Project</h1>
        <p className="text-xs text-slate-400">Configure deployment mode, workspace directory, and observability</p>
      </div>

      <form onSubmit={handleSubmit} className="space-y-6">
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-5 space-y-4">
          <h2 className="text-sm font-semibold text-slate-200">General Configuration</h2>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label="Project Name *">
              <input
                type="text"
                required
                value={name}
                onChange={(e) => handleNameChange(e.target.value)}
                placeholder="My Laravel App"
                className={inputCls}
              />
            </Field>
            <Field label="Slug (Compose Project Name)">
              <input
                type="text"
                value={slug}
                onChange={(e) => {
                  setSlugTouched(true);
                  setSlug(e.target.value);
                }}
                placeholder="my-laravel-app"
                className={`${inputCls} font-mono`}
              />
            </Field>
          </div>

          <Field label="Deployment Mode *">
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
              {(['build', 'pull', 'upload'] as DeployMode[]).map((mode) => (
                <button
                  key={mode}
                  type="button"
                  onClick={() => setDeployMode(mode)}
                  className={`rounded-xl border p-3 text-left transition-colors ${
                    deployMode === mode
                      ? 'border-sky-500 bg-sky-500/12 text-slate-100'
                      : 'border-slate-800 bg-slate-900/60 text-slate-400 hover:border-slate-700'
                  }`}
                >
                  <div className="font-mono text-xs font-semibold uppercase text-sky-300">{mode}</div>
                  <div className="text-[11px] text-slate-400 mt-1">
                    {mode === 'build' && 'git pull + docker compose build'}
                    {mode === 'pull' && 'docker compose pull from registry'}
                    {mode === 'upload' && 'Air-gapped tarball upload + load'}
                  </div>
                </button>
              ))}
            </div>
          </Field>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <Field label="Target Node">
              <select
                value={nodeId}
                onChange={(e) => setNodeId(Number(e.target.value))}
                className={inputCls}
              >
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
            </Field>
            <Field label="Work Directory *">
              <input
                type="text"
                required
                value={workDir}
                onChange={(e) => setWorkDir(e.target.value)}
                placeholder="/var/www/my-app"
                className={`${inputCls} font-mono`}
              />
            </Field>
            <Field label="Compose File">
              <input
                type="text"
                value={composeFile}
                onChange={(e) => setComposeFile(e.target.value)}
                placeholder="docker-compose.yml"
                className={`${inputCls} font-mono`}
              />
            </Field>
          </div>
        </div>

        {/* Mode specific */}
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-5 space-y-4">
          <h2 className="text-sm font-semibold text-slate-200 uppercase font-mono">
            Mode Settings: {deployMode}
          </h2>

          {deployMode === 'build' && (
            <div className="space-y-4">
              <Field label="Git Repository URL">
                <input
                  type="text"
                  value={gitRepoUrl}
                  onChange={(e) => setGitRepoUrl(e.target.value)}
                  placeholder="https://github.com/org/repo.git"
                  className={`${inputCls} font-mono`}
                />
              </Field>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <Field label="Git Branch">
                  <input
                    type="text"
                    value={gitBranch}
                    onChange={(e) => setGitBranch(e.target.value)}
                    placeholder="main"
                    className={`${inputCls} font-mono`}
                  />
                </Field>
                <Field label="Git Token (optional for private repos)">
                  <input
                    type="password"
                    value={gitToken}
                    onChange={(e) => setGitToken(e.target.value)}
                    placeholder="ghp_... / glpat-..."
                    className={inputCls}
                  />
                </Field>
              </div>
            </div>
          )}

          {deployMode === 'pull' && (
            <div className="space-y-4">
              <Field label="Image Reference">
                <input
                  type="text"
                  value={imageRef}
                  onChange={(e) => setImageRef(e.target.value)}
                  placeholder="ghcr.io/org/app:latest"
                  className={`${inputCls} font-mono`}
                />
              </Field>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <Field label="Registry URL">
                  <input
                    type="text"
                    value={registryUrl}
                    onChange={(e) => setRegistryUrl(e.target.value)}
                    placeholder="ghcr.io"
                    className={`${inputCls} font-mono`}
                  />
                </Field>
                <Field label="Registry Username">
                  <input
                    type="text"
                    value={registryUser}
                    onChange={(e) => setRegistryUser(e.target.value)}
                    placeholder="username"
                    className={inputCls}
                  />
                </Field>
                <Field label="Registry Password / PAT">
                  <input
                    type="password"
                    value={registryPass}
                    onChange={(e) => setRegistryPass(e.target.value)}
                    placeholder="••••••••"
                    className={inputCls}
                  />
                </Field>
              </div>
            </div>
          )}

          {deployMode === 'upload' && (
            <div className="space-y-4">
              <Field label="Target Image Reference (re-tag after load)">
                <input
                  type="text"
                  value={imageRef}
                  onChange={(e) => setImageRef(e.target.value)}
                  placeholder="my-app:latest"
                  className={`${inputCls} font-mono`}
                />
              </Field>
              <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-3 text-xs text-slate-300 space-y-1">
                <div className="font-medium text-teal-300">Air-Gapped Tarball Guide</div>
                <p className="text-slate-400">
                  Build locally, export with <code className="text-slate-200">docker save image:tag | gzip &gt; app.tar.gz</code>, then upload from Project Detail (chunked automatically for Cloudflare Tunnel).
                </p>
              </div>
            </div>
          )}
        </div>

        {/* Observability */}
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-5 space-y-4">
          <h2 className="text-sm font-semibold text-slate-200">File-Based App Log Observability</h2>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="sm:col-span-2">
              <Field label="Custom Log File Path (optional)">
                <input
                  type="text"
                  value={customLogPath}
                  onChange={(e) => setCustomLogPath(e.target.value)}
                  placeholder="/var/www/my-app/storage/logs/laravel.log"
                  className={`${inputCls} font-mono`}
                />
              </Field>
            </div>
            <Field label="Log Parser Type">
              <select
                value={logParserType}
                onChange={(e) => setLogParserType(e.target.value as LogParserType)}
                className={inputCls}
              >
                <option value="plain">plain</option>
                <option value="laravel">laravel (multi-line)</option>
                <option value="json">json</option>
              </select>
            </Field>
          </div>
        </div>

        {error && (
          <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-300">
            {error}
          </div>
        )}

        <div className="flex items-center justify-end gap-3">
          <button
            type="button"
            onClick={() => navigate('/')}
            className="rounded-lg border border-slate-700 px-4 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
          >
            <Save className="h-3.5 w-3.5" />
            {submitting ? 'Creating...' : 'Create Project'}
          </button>
        </div>
      </form>
    </div>
  );
}

const inputCls =
  'w-full rounded-lg border border-slate-700/80 bg-slate-900 px-3 py-2 text-xs text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none';

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block space-y-1.5">
      <span className="block text-xs font-medium text-slate-300">{label}</span>
      {children}
    </label>
  );
}

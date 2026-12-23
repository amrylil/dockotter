<script lang="ts">
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import RegistrySelect from '../components/RegistrySelect.svelte';
  import DirectoryPickerModal from '../components/DirectoryPickerModal.svelte';
  import type { DeployMode, LogParserType, NodeInfo, Project } from '../lib/types';

  interface Props {
    projectId: string;
  }

  let { projectId }: Props = $props();

  let project = $state<Project | null>(null);
  let nodes = $state<NodeInfo[]>([]);

  let name = $state('');
  let slug = $state('');
  let deployMode = $state<DeployMode>('build');
  let nodeId = $state(1);
  let workDir = $state('');
  let showDirPicker = $state(false);
  let composeFile = $state('docker-compose.yml');

  let gitRepoUrl = $state('');
  let gitBranch = $state('main');
  let gitToken = $state('');
  let clearGitToken = $state(false);

  let registryId = $state(0);
  let registryHost = $state('');
  let registryUrl = $state('');
  let registryUser = $state('');
  let registryPass = $state('');
  let clearRegistryPass = $state(false);
  let imageRef = $state('');

  let migrateService = $state('');
  let migrateCommand = $state('');

  let customLogPath = $state('');
  let logParserType = $state<LogParserType>('plain');

  let loading = $state(true);
  let saving = $state(false);
  let deleting = $state(false);
  let confirmDelete = $state(false);
  let copiedKey = $state('');
  let message = $state('');
  let error = $state('');

  function syncFromProject(p: Project) {
    project = p;
    name = p.name;
    slug = p.slug;
    deployMode = p.deploy_mode;
    nodeId = p.node_id || 1;
    workDir = p.work_dir;
    composeFile = p.compose_file || 'docker-compose.yml';
    gitRepoUrl = p.git_repo_url || '';
    gitBranch = p.git_branch || 'main';
    gitToken = '';
    clearGitToken = false;
    registryId = p.registry_id || 0;
    registryUrl = p.registry_url || '';
    registryUser = p.registry_user || '';
    registryPass = '';
    clearRegistryPass = false;
    imageRef = p.image_ref || '';
    migrateService = p.migrate_service || '';
    migrateCommand = p.migrate_command || '';
    customLogPath = p.custom_log_path || '';
    logParserType = p.log_parser_type || 'plain';
  }

  $effect(() => {
    api
      .listNodes()
      .then((res) => {
        nodes = res.nodes ?? [];
      })
      .catch(() => {});
  });

  $effect(() => {
    if (!projectId) return;
    loading = true;
    error = '';
    message = '';
    api
      .getProject(projectId)
      .then((res) => syncFromProject(res.project))
      .catch((err) => {
        error = err instanceof Error ? err.message : 'Failed to load project';
      })
      .finally(() => {
        loading = false;
      });
  });

  async function saveProject(rotateSecret = false) {
    if (!projectId) return;
    saving = true;
    error = '';
    message = '';

    try {
      const res = await api.updateProject(projectId, {
        name: name.trim(),
        slug: slug.trim(),
        deploy_mode: deployMode,
        work_dir: workDir.trim(),
        compose_file: composeFile.trim() || 'docker-compose.yml',
        git_repo_url: gitRepoUrl.trim(),
        git_branch: gitBranch.trim() || 'main',
        git_token: gitToken || undefined,
        clear_git_token: clearGitToken || undefined,
        registry_id: registryId,
        registry_url: registryUrl.trim(),
        registry_user: registryUser.trim(),
        registry_pass: registryPass || undefined,
        clear_registry_pass: clearRegistryPass || undefined,
        image_ref: imageRef.trim(),
        migrate_service: migrateService.trim(),
        migrate_command: migrateCommand.trim(),
        custom_log_path: customLogPath.trim(),
        log_parser_type: logParserType,
        node_id: nodeId,
        rotate_webhook_secret: rotateSecret || undefined,
      });
      syncFromProject(res.project);
      message = rotateSecret ? 'Settings saved and webhook secret rotated.' : 'Project settings saved.';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to update project';
    } finally {
      saving = false;
    }
  }

  function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    void saveProject(false);
  }

  async function handleDelete() {
    if (!projectId) return;
    deleting = true;
    error = '';
    try {
      await api.deleteProject(projectId);
      router.navigate('/', true);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete project';
      deleting = false;
    }
  }

  async function copyText(key: string, val: string) {
    await navigator.clipboard.writeText(val);
    copiedKey = key;
    window.setTimeout(() => (copiedKey = ''), 1800);
  }

  const inputCls =
    'w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none';
</script>

{#if loading}
  <div class="p-8 text-[14px] text-[var(--ink-secondary)]">Loading settings...</div>
{:else if !project}
  <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-3 text-[14px] text-[var(--status-err-fg)]">
    {error || 'Project not found'}
  </div>
{:else}
  {@const origin = typeof window !== 'undefined' ? window.location.origin : ''}
  {@const ghWebhook = `${origin}/api/webhooks/github/${project.slug}`}
  {@const glWebhook = `${origin}/api/webhooks/gitlab/${project.slug}`}

  <div class="max-w-3xl space-y-6">
    <div class="space-y-1">
      <h1>Settings: {project.name}</h1>
      <p class="text-[14px] text-[var(--ink-secondary)]">
        Update target node, deployment source, webhook secrets, and log parsers.
      </p>
    </div>

    <form onsubmit={handleSubmit} class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] divide-y divide-[var(--border)] overflow-hidden">
      <!-- General -->
      <section class="p-6 space-y-4">
        <h2>General</h2>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Project name *</span>
            <input type="text" required bind:value={name} class={inputCls} />
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Slug *</span>
            <input type="text" required bind:value={slug} class="{inputCls} font-mono" />
          </label>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Deploy mode</span>
            <select bind:value={deployMode} class={inputCls}>
              <option value="build">build</option>
              <option value="pull">pull</option>
              <option value="upload">upload</option>
            </select>
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Target node</span>
            <select bind:value={nodeId} class={inputCls}>
              {#if nodes.length === 0}
                <option value={1}>local (controller)</option>
              {:else}
                {#each nodes as n (n.id)}
                  <option value={n.id}>{n.name} ({n.status})</option>
                {/each}
              {/if}
            </select>
          </label>
          <div class="space-y-1.5">
            <label for="settings-work-dir" class="block text-[13px] font-medium text-[var(--ink-primary)]">Work directory *</label>
            <div class="flex items-center gap-2">
              <input
                id="settings-work-dir"
                type="text"
                required
                bind:value={workDir}
                class="{inputCls} min-w-0 flex-1 font-mono"
              />
              <button
                type="button"
                disabled={nodeId > 1}
                onclick={() => (showDirPicker = true)}
                title={nodeId > 1 ? 'Directory browser is only available for the local controller node' : 'Browse server folders'}
                class="shrink-0 rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-2 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45 disabled:cursor-not-allowed transition-colors duration-150"
              >
                Browse
              </button>
            </div>
            {#if nodeId > 1}
              <p class="text-[13px] text-[var(--ink-secondary)]">Remote node selected: enter path manually.</p>
            {/if}
          </div>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Compose file</span>
            <input type="text" bind:value={composeFile} class="{inputCls} font-mono" />
          </label>
        </div>
      </section>

      <!-- Source -->
      <section class="p-6 space-y-4">
        <h2>Source ({deployMode})</h2>
        {#if deployMode === 'build'}
          <div class="space-y-4">
            <label class="block space-y-1.5">
              <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Git repository URL</span>
              <input type="text" bind:value={gitRepoUrl} class="{inputCls} font-mono" />
            </label>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <label class="block space-y-1.5">
                <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Git branch</span>
                <input type="text" bind:value={gitBranch} class="{inputCls} font-mono" />
              </label>
              <div class="space-y-1.5">
                <span class="block text-[13px] font-medium text-[var(--ink-primary)]">
                  Git token {project.has_git_token ? '(saved, leave empty to keep)' : '(none)'}
                </span>
                <input
                  type="password"
                  bind:value={gitToken}
                  placeholder={project.has_git_token ? 'Leave empty to keep' : 'Enter new token'}
                  class={inputCls}
                />
                {#if project.has_git_token}
                  <label class="inline-flex items-center gap-1.5 text-[13px] text-[var(--ink-secondary)]">
                    <input type="checkbox" bind:checked={clearGitToken} />
                    Clear stored git token
                  </label>
                {/if}
              </div>
            </div>
            <RegistrySelect
              bind:value={registryId}
              bind:host={registryHost}
              class={inputCls}
              noneLabel="None, build on the server that runs it"
            />
            {#if registryId !== 0}
              <label class="block space-y-1.5">
                <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Image reference *</span>
                <input type="text" required bind:value={imageRef} placeholder={`${registryHost || 'ghcr.io'}/org/app`} class="{inputCls} font-mono" />
                <span class="block text-[13px] text-[var(--ink-secondary)]">
                  The panel builds the image once, pushes it here, and every target pulls it. The Compose file on each target needs this image on its service.
                </span>
              </label>
            {:else}
              <p class="text-[13px] text-[var(--ink-secondary)]">A registry is needed to deploy to more than one target at once.</p>
            {/if}
          </div>
        {:else if deployMode === 'pull'}
          <div class="space-y-4">
            <RegistrySelect bind:value={registryId} bind:host={registryHost} class={inputCls} />
            <label class="block space-y-1.5">
              <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Image reference</span>
              <input type="text" bind:value={imageRef} placeholder={`${registryHost || 'ghcr.io'}/org/app`} class="{inputCls} font-mono" />
            </label>
            {#if registryId === 0}
              <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <label class="block space-y-1.5">
                  <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Registry URL</span>
                  <input type="text" bind:value={registryUrl} class="{inputCls} font-mono" />
                </label>
                <label class="block space-y-1.5">
                  <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Registry user</span>
                  <input type="text" bind:value={registryUser} class={inputCls} />
                </label>
                <div class="space-y-1.5">
                  <span class="block text-[13px] font-medium text-[var(--ink-primary)]">
                    Registry password {project.has_registry_pass ? '(saved)' : ''}
                  </span>
                  <input
                    type="password"
                    bind:value={registryPass}
                    placeholder={project.has_registry_pass ? 'Leave empty to keep' : 'Enter password'}
                    class={inputCls}
                  />
                  {#if project.has_registry_pass}
                    <label class="inline-flex items-center gap-1.5 text-[13px] text-[var(--ink-secondary)]">
                      <input type="checkbox" bind:checked={clearRegistryPass} />
                      Clear stored password
                    </label>
                  {/if}
                </div>
              </div>
            {/if}
          </div>
        {:else}
          <div class="space-y-3">
            <label class="block space-y-1.5">
              <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Target image reference</span>
              <input type="text" bind:value={imageRef} class="{inputCls} font-mono" />
            </label>
            <p class="text-[13px] text-[var(--ink-secondary)]">
              Export command: <code class="font-mono text-[var(--ink-primary)]">docker save {imageRef || 'app:latest'} | gzip &gt; app.tar.gz</code>
            </p>
          </div>
        {/if}
      </section>

      <!-- Database migration -->
      <section class="p-6 space-y-4">
        <h2>Database migration</h2>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Compose service</span>
            <input type="text" bind:value={migrateService} required={migrateCommand.trim() !== ''} placeholder="app" class="{inputCls} font-mono" />
          </label>
          <label class="block space-y-1.5 sm:col-span-2">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Command</span>
            <input
              type="text"
              bind:value={migrateCommand}
              required={migrateService.trim() !== ''}
              placeholder="php artisan migrate --force"
              class="{inputCls} font-mono"
            />
          </label>
        </div>
        <p class="text-[13px] text-[var(--ink-secondary)]">
          Runs once in a new container of this service, using its image and environment. Choose when it runs for each server in
          <a
            href="/projects/{projectId}/targets"
            onclick={(e) => {
              e.preventDefault();
              router.navigate(`/projects/${projectId}/targets`);
            }}
            class="font-medium text-[var(--accent)] hover:underline">Targets</a
          >. Leave both empty if the app has no migrations.
        </p>
      </section>

      <!-- Webhooks -->
      <section class="p-6 space-y-3.5">
        <div class="flex items-center justify-between gap-2">
          <h2>Webhooks (GitHub &amp; GitLab)</h2>
          <button
            type="button"
            disabled={saving}
            onclick={() => void saveProject(true)}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
          >
            Rotate secret
          </button>
        </div>

        {#each [
          { id: 'gh', label: 'GitHub webhook URL', value: ghWebhook },
          { id: 'gl', label: 'GitLab webhook URL', value: glWebhook },
          { id: 'sec', label: 'Webhook secret', value: project.webhook_secret },
        ] as row (row.id)}
          <div class="space-y-1">
            <div class="text-[13px] font-medium text-[var(--ink-secondary)]">{row.label}</div>
            <div class="flex items-center gap-2">
              <input
                type="text"
                readonly
                value={row.value}
                class="w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 font-mono text-[13px] text-[var(--ink-primary)]"
              />
              <button
                type="button"
                onclick={() => void copyText(row.id, row.value)}
                class="shrink-0 rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
              >
                {copiedKey === row.id ? 'Copied' : 'Copy'}
              </button>
            </div>
          </div>
        {/each}
      </section>

      <!-- Logs -->
      <section class="p-6 space-y-4">
        <h2>App log observability</h2>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <label class="block space-y-1.5 sm:col-span-2">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Custom log path</span>
            <input type="text" bind:value={customLogPath} class="{inputCls} font-mono" />
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Log parser type</span>
            <select bind:value={logParserType} class={inputCls}>
              <option value="plain">plain</option>
              <option value="laravel">laravel</option>
              <option value="json">json</option>
            </select>
          </label>
        </div>
      </section>

      <div class="px-6 py-4 bg-[var(--bg-page)] flex flex-wrap items-center justify-between gap-3">
        <div>
          {#if message}
            <span class="text-[13px] font-medium text-[var(--status-ok-fg)]">{message}</span>
          {/if}
          {#if error}
            <span class="text-[13px] font-medium text-[var(--status-err-fg)]">{error}</span>
          {/if}
        </div>
        <button
          type="submit"
          disabled={saving}
          class="rounded-lg bg-[var(--accent-solid)] px-5 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
        >
          {saving ? 'Saving...' : 'Save changes'}
        </button>
      </div>
    </form>

    <!-- Danger zone -->
    <section class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] p-6 space-y-3">
      <h2 class="text-[var(--status-err-fg)]">Danger zone</h2>
      <p class="text-[14px] text-[var(--ink-secondary)]">
        Deleting this project removes its database record, encrypted environment variables, and deployment history. Files on disk are preserved.
      </p>
      {#if !confirmDelete}
        <button
          type="button"
          onclick={() => (confirmDelete = true)}
          class="rounded-lg border border-[var(--status-err-border)] bg-[var(--bg-surface)] px-4 py-2 text-[14px] font-medium text-[var(--status-err-fg)] hover:bg-[var(--status-err-bg)] transition-colors duration-150"
        >
          Delete project
        </button>
      {:else}
        <div class="flex flex-wrap items-center gap-3">
          <span class="text-[14px] font-medium text-[var(--status-err-fg)]">Delete {project.name}?</span>
          <button
            type="button"
            disabled={deleting}
            onclick={handleDelete}
            class="rounded-lg bg-[var(--status-err-solid)] px-4 py-1.5 text-[14px] font-semibold text-white hover:bg-[var(--status-err-solid-hover)] disabled:opacity-50 transition-colors duration-150"
          >
            {deleting ? 'Deleting...' : 'Yes, delete'}
          </button>
          <button
            type="button"
            onclick={() => (confirmDelete = false)}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-1.5 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
          >
            Cancel
          </button>
        </div>
      {/if}
    </section>
  </div>

  {#if showDirPicker}
    <DirectoryPickerModal
      initialPath={workDir}
      onClose={() => (showDirPicker = false)}
      onSelect={(selectedPath, detectedCompose) => {
        workDir = selectedPath;
        if (detectedCompose) {
          composeFile = detectedCompose;
        }
        showDirPicker = false;
      }}
    />
  {/if}
{/if}

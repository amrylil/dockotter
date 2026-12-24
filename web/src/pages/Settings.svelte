<script lang="ts">
  import { api } from '../lib/api';
  import { tr } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import RegistrySelect from '../components/RegistrySelect.svelte';
  import ComposeFromGitField from '../components/ComposeFromGitField.svelte';
  import DeployModePicker from '../components/DeployModePicker.svelte';
  import WorkDirField from '../components/WorkDirField.svelte';
  import type { DeployMode, LogParserType, NodeInfo, Project } from '../lib/types';
  import { alert, btn, card, checkbox, inputField, selectField } from '../lib/ui';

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

  let composeFromGit = $state(false);
  let migrateService = $state('');
  let migrateCommand = $state('');

  let customLogPath = $state('');
  let logParserType = $state<LogParserType>('plain');

  let loading = $state(true);
  let saving = $state(false);
  let deleting = $state(false);
  let confirmDelete = $state(false);
  let copiedKey = $state('');
  let publicUrl = $state('');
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
    composeFromGit = p.compose_from_git;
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
    api
      .getSettings()
      .then((res) => {
        publicUrl = res.settings.public_url;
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
        error = err instanceof Error ? err.message : tr('Failed to load project');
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
        compose_from_git: composeFromGit && deployMode === 'build' && registryId !== 0,
        migrate_service: migrateService.trim(),
        migrate_command: migrateCommand.trim(),
        custom_log_path: customLogPath.trim(),
        log_parser_type: logParserType,
        node_id: nodeId,
        rotate_webhook_secret: rotateSecret || undefined,
      });
      syncFromProject(res.project);
      message = rotateSecret ? tr('Settings saved and webhook secret rotated.') : tr('Project settings saved.');
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to update project');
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
      error = err instanceof Error ? err.message : tr('Failed to delete project');
      deleting = false;
    }
  }

  async function copyText(key: string, val: string) {
    await navigator.clipboard.writeText(val);
    copiedKey = key;
    window.setTimeout(() => (copiedKey = ''), 1800);
  }

  const inputCls = `${inputField} w-full`;
</script>

{#if loading}
  <div class="p-8 text-sm text-body">{tr('Loading settings...')}</div>
{:else if !project}
  <div class="{alert('danger')} px-4 py-3">
    {error || tr('Project not found')}
  </div>
{:else}
  {@const origin = publicUrl || window.location.origin}
  {@const ghWebhook = `${origin}/api/webhooks/github/${project.slug}`}
  {@const glWebhook = `${origin}/api/webhooks/gitlab/${project.slug}`}

  <div class="space-y-6">
    <div class="space-y-1">
      <h1>{tr('Settings: {name}', { name: project.name })}</h1>
      <p class="text-sm text-body">
        {tr('Update target node, deployment source, webhook secrets, and log parsers.')}
      </p>
    </div>

    <div class="grid items-start gap-6 xl:grid-cols-3">
      <form onsubmit={handleSubmit} class="min-w-0 space-y-6 xl:col-span-2">
        <!-- General -->
        <section class="{card} p-5 sm:p-6 space-y-5">
          <h2>{tr('General')}</h2>
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <label class="block space-y-1.5">
              <span class="block text-sm font-medium text-heading">{tr('Project name *')}</span>
              <input type="text" required bind:value={name} class={inputCls} />
            </label>
            <label class="block space-y-1.5">
              <span class="block text-sm font-medium text-heading">Slug *</span>
              <input type="text" required bind:value={slug} class="{inputCls} font-mono" />
            </label>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <label class="block space-y-1.5">
              <span class="block text-sm font-medium text-heading">{tr('Target node')}</span>
              <select bind:value={nodeId} class="{selectField} w-full">
                {#if nodes.length === 0}
                  <option value={1}>{tr('local (controller)')}</option>
                {:else}
                  {#each nodes as n (n.id)}
                    <option value={n.id}>{n.name} ({n.status})</option>
                  {/each}
                {/if}
              </select>
            </label>
            <label class="block space-y-1.5">
              <span class="block text-sm font-medium text-heading">{tr('Compose file')}</span>
              <input type="text" bind:value={composeFile} class="{inputCls} font-mono" />
            </label>
          </div>
          <WorkDirField
            value={workDir}
            {nodeId}
            onChange={(path, found) => {
              workDir = path;
              if (found) composeFile = found;
            }}
          />
          <DeployModePicker bind:value={deployMode} />
        </section>

        <!-- Source -->
        <section class="{card} p-5 sm:p-6 space-y-5">
          <h2>{deployMode === 'build' ? tr('Repository') : tr('Image')}</h2>
          {#if deployMode === 'build'}
            <div class="space-y-4">
              <label class="block space-y-1.5">
                <span class="block text-sm font-medium text-heading">{tr('Git repository URL')}</span>
                <input type="text" bind:value={gitRepoUrl} class="{inputCls} font-mono" />
              </label>
              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <label class="block space-y-1.5">
                  <span class="block text-sm font-medium text-heading">{tr('Git branch')}</span>
                  <input type="text" bind:value={gitBranch} class="{inputCls} font-mono" />
                </label>
                <div class="space-y-1.5">
                  <span class="block text-sm font-medium text-heading">
                    {tr('Git token')} {project.has_git_token ? tr('(saved, leave empty to keep)') : tr('(none)')}
                  </span>
                  <input
                    type="password"
                    bind:value={gitToken}
                    placeholder={project.has_git_token ? tr('Leave empty to keep') : tr('Enter new token')}
                    class={inputCls}
                  />
                  {#if project.has_git_token}
                    <label class="inline-flex items-center gap-1.5 text-sm text-body">
                      <input type="checkbox" class={checkbox} bind:checked={clearGitToken} />
                      {tr('Clear stored git token')}
                    </label>
                  {/if}
                </div>
              </div>
              <RegistrySelect
                bind:value={registryId}
                bind:host={registryHost}
                noneLabel={tr('None, build on the server that runs it')}
              />
              {#if registryId !== 0}
                <label class="block space-y-1.5">
                  <span class="block text-sm font-medium text-heading">{tr('Image reference *')}</span>
                  <input type="text" required bind:value={imageRef} placeholder={`${registryHost || 'ghcr.io'}/org/app`} class="{inputCls} font-mono" />
                  <span class="block text-sm text-body">
                    {tr('The panel builds the image once, pushes it here, and every target pulls it. The Compose file on each target needs this image on its service.')}
                  </span>
                </label>
                <ComposeFromGitField bind:checked={composeFromGit} />
              {:else}
                <p class="text-sm text-body">{tr('A registry is needed to deploy to more than one target at once.')}</p>
              {/if}
            </div>
          {:else if deployMode === 'pull'}
            <div class="space-y-4">
              <RegistrySelect bind:value={registryId} bind:host={registryHost} />
              <label class="block space-y-1.5">
                <span class="block text-sm font-medium text-heading">{tr('Image reference')}</span>
                <input type="text" bind:value={imageRef} placeholder={`${registryHost || 'ghcr.io'}/org/app`} class="{inputCls} font-mono" />
              </label>
              {#if registryId === 0}
                <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <label class="block space-y-1.5">
                    <span class="block text-sm font-medium text-heading">{tr('Registry URL')}</span>
                    <input type="text" bind:value={registryUrl} class="{inputCls} font-mono" />
                  </label>
                  <label class="block space-y-1.5">
                    <span class="block text-sm font-medium text-heading">{tr('Registry user')}</span>
                    <input type="text" bind:value={registryUser} class={inputCls} />
                  </label>
                  <div class="space-y-1.5">
                    <span class="block text-sm font-medium text-heading">
                      {tr('Registry password')} {project.has_registry_pass ? tr('(saved)') : ''}
                    </span>
                    <input
                      type="password"
                      bind:value={registryPass}
                      placeholder={project.has_registry_pass ? tr('Leave empty to keep') : tr('Enter password')}
                      class={inputCls}
                    />
                    {#if project.has_registry_pass}
                      <label class="inline-flex items-center gap-1.5 text-sm text-body">
                        <input type="checkbox" class={checkbox} bind:checked={clearRegistryPass} />
                        {tr('Clear stored password')}
                      </label>
                    {/if}
                  </div>
                </div>
              {/if}
              <label class="block space-y-1.5">
                <span class="block text-sm font-medium text-heading">{tr('Git branch')}</span>
                <input type="text" bind:value={gitBranch} placeholder="main" class="{inputCls} font-mono" />
                <span class="block text-sm text-body">{tr("A push to this branch deploys the project's own server. Other servers follow the branch set in Targets.")}</span>
              </label>
            </div>
          {:else}
            <div class="space-y-3">
              <label class="block space-y-1.5">
                <span class="block text-sm font-medium text-heading">{tr('Target image reference')}</span>
                <input type="text" bind:value={imageRef} class="{inputCls} font-mono" />
              </label>
              <p class="text-sm text-body">
                {tr('Export command:')} <code class="font-mono text-heading">docker save {imageRef || 'app:latest'} | gzip &gt; app.tar.gz</code>
              </p>
            </div>
          {/if}
        </section>

        <!-- Database migration -->
        <section class="{card} p-5 sm:p-6 space-y-5">
          <h2>{tr('Database migration')}</h2>
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <label class="block space-y-1.5">
              <span class="block text-sm font-medium text-heading">{tr('Compose service')}</span>
              <input type="text" bind:value={migrateService} required={migrateCommand.trim() !== ''} placeholder="app" class="{inputCls} font-mono" />
            </label>
            <label class="block space-y-1.5 sm:col-span-2">
              <span class="block text-sm font-medium text-heading">{tr('Command')}</span>
              <input
                type="text"
                bind:value={migrateCommand}
                required={migrateService.trim() !== ''}
                placeholder="php artisan migrate --force"
                class="{inputCls} font-mono"
              />
            </label>
          </div>
          <p class="text-sm text-body">
            {tr('Runs once in a new container of this service, using its image and environment. Choose when it runs for each server in')}
            <a
              href="/projects/{projectId}/targets"
              onclick={(e) => {
                e.preventDefault();
                router.navigate(`/projects/${projectId}/targets`);
              }}
              class="font-medium text-fg-brand hover:underline">{tr('Targets')}</a
            >{tr('. Leave both empty if the app has no migrations.')}
          </p>
        </section>

        <!-- Logs -->
        <section class="{card} p-5 sm:p-6 space-y-5">
          <h2>{tr('App log observability')}</h2>
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <label class="block space-y-1.5 sm:col-span-2">
              <span class="block text-sm font-medium text-heading">{tr('Custom log path')}</span>
              <input type="text" bind:value={customLogPath} class="{inputCls} font-mono" />
            </label>
            <label class="block space-y-1.5">
              <span class="block text-sm font-medium text-heading">{tr('Log parser type')}</span>
              <select bind:value={logParserType} class="{selectField} w-full">
                <option value="plain">plain</option>
                <option value="laravel">laravel</option>
                <option value="json">json</option>
              </select>
            </label>
          </div>
        </section>

        {#if message}
          <div role="status" class="{alert('success')} p-4">{message}</div>
        {/if}
        {#if error}
          <div role="alert" class="{alert('danger')} break-words p-4">{error}</div>
        {/if}
        <button type="submit" disabled={saving} class={btn('primary')}>
          {saving ? tr('Saving...') : tr('Save changes')}
        </button>
      </form>

      <div class="min-w-0 space-y-6">
        <!-- Webhooks -->
        <section class="{card} p-5 sm:p-6 space-y-3.5">
          <div class="flex items-center justify-between gap-2">
            <h2>{tr('Webhooks')}</h2>
            <button
              type="button"
              disabled={saving}
              onclick={() => void saveProject(true)}
              class="{btn('secondary', 'sm')} shrink-0"
            >
              {tr('Rotate secret')}
            </button>
          </div>

          {#each [
            { id: 'gh', label: tr('GitHub webhook URL'), value: ghWebhook },
            { id: 'gl', label: tr('GitLab webhook URL'), value: glWebhook },
            { id: 'sec', label: tr('Webhook secret'), value: project.webhook_secret },
          ] as row (row.id)}
            <div class="space-y-1">
              <div class="text-sm font-medium text-body">{row.label}</div>
              <div class="flex items-center gap-2">
                <input
                  type="text"
                  readonly
                  aria-label={row.label}
                  value={row.value}
                  class="{inputField} w-full font-mono"
                />
                <button
                  type="button"
                  onclick={() => void copyText(row.id, row.value)}
                  class="{btn('secondary', 'sm')} shrink-0"
                >
                  {copiedKey === row.id ? tr('Copied') : tr('Copy')}
                </button>
              </div>
            </div>
          {/each}
        </section>

        <!-- Danger zone -->
        <section class="rounded-base border border-danger-subtle bg-neutral-primary-soft p-5 shadow-xs sm:p-6 space-y-3">
          <h2 class="text-fg-danger-strong">{tr('Danger zone')}</h2>
          <p class="text-sm text-body">
            {tr('Deleting this project removes its database record, encrypted environment variables, and deployment history. Files on disk are preserved.')}
          </p>
          {#if !confirmDelete}
            <button
              type="button"
              onclick={() => (confirmDelete = true)}
              class={btn('danger-soft')}
            >
              {tr('Delete project')}
            </button>
          {:else}
            <div class="flex flex-wrap items-center gap-3">
              <span class="text-sm font-medium text-fg-danger-strong">{tr('Delete {name}?', { name: project.name })}</span>
              <button
                type="button"
                disabled={deleting}
                onclick={handleDelete}
                class={btn('danger', 'sm')}
              >
                {deleting ? tr('Deleting...') : tr('Yes, delete')}
              </button>
              <button
                type="button"
                onclick={() => (confirmDelete = false)}
                class={btn('secondary', 'sm')}
              >
                {tr('Cancel')}
              </button>
            </div>
          {/if}
        </section>
      </div>
    </div>
  </div>
{/if}

<script lang="ts">
  import { api } from '../lib/api';
  import { slugify } from '../lib/format';
  import { tr, type MessageKey } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import ComposeFromGitField from '../components/ComposeFromGitField.svelte';
  import DeployModePicker from '../components/DeployModePicker.svelte';
  import Icon from '../components/Icon.svelte';
  import RegistrySelect from '../components/RegistrySelect.svelte';
  import Toggle from '../components/Toggle.svelte';
  import WorkDirField from '../components/WorkDirField.svelte';
  import type { DeployMode, LogParserType, NodeInfo, ProjectPayload } from '../lib/types';
  import { alert, btn, card, fieldHint, fieldLabel, inputField, selectField } from '../lib/ui';

  let name = $state('');
  // The slug and the work directory follow the name until the user types their own.
  let ownSlug = $state<string | null>(null);
  let ownWorkDir = $state<string | null>(null);
  // The panel only accepts folders inside this one, on every node.
  let baseDir = $state('/var/www');

  let deployMode = $state<DeployMode>('build');
  let nodeId = $state(1);
  let nodes = $state<NodeInfo[]>([]);
  let composeFile = $state('docker-compose.yml');

  let gitRepoUrl = $state('');
  let gitBranch = $state('main');
  let gitToken = $state('');

  let registryId = $state(0);
  let registryHost = $state('');
  let registryUrl = $state('');
  let registryUser = $state('');
  let registryPass = $state('');
  let imageRef = $state('');
  let composeFromGit = $state(false);

  let readAppLog = $state(false);
  let customLogPath = $state('');
  let logParserType = $state<LogParserType>('plain');

  let submitting = $state(false);
  let error = $state('');

  let slug = $derived(ownSlug ?? slugify(name));
  let workDir = $derived(ownWorkDir ?? `${baseDir}/${slug || slugify(name)}`);
  let nodeName = $derived(nodes.find((n) => n.id === nodeId)?.name ?? 'local');

  const modeLabels: Record<DeployMode, MessageKey> = {
    build: 'Build from git',
    pull: 'Pull from registry',
    upload: 'Upload tarball',
  };

  let summary = $derived([
    { label: tr('Project'), value: name.trim() || '-' },
    { label: tr('Mode'), value: tr(modeLabels[deployMode]) },
    { label: tr('Server'), value: nodeName },
    ...(deployMode === 'upload' ? [] : [{ label: tr('Branch'), value: gitBranch.trim() || 'main' }]),
    { label: tr('Folder'), value: workDir },
  ]);

  let nextSteps = $derived.by(() => {
    const file = composeFile.trim() || 'docker-compose.yml';
    const envStep = tr('Fill in the environment variables, if the app needs any.');
    if (deployMode === 'build' && registryId === 0) {
      return [envStep, tr('Deploy. Dockotter clones the repository into the folder, so it must be new or empty.')];
    }
    const composeStep =
      deployMode === 'build' && composeFromGit
        ? tr('Commit {file} to the repository.', { file })
        : tr('Put {file} in the folder on the server.', { file });
    if (deployMode === 'upload') {
      return [composeStep, envStep, tr('Upload the image archive to deploy it.')];
    }
    return [composeStep, envStep, tr('Deploy, or add more servers in Targets first.')];
  });

  $effect(() => {
    api
      .listNodes()
      .then((res) => (nodes = res.nodes ?? []))
      .catch(() => {});
    api
      .listDirs()
      .then((res) => (baseDir = res.base_dir.replace(/\/+$/, '')))
      .catch(() => {});
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    submitting = true;

    const payload: ProjectPayload = {
      name: name.trim(),
      slug: slug.trim() || undefined,
      deploy_mode: deployMode,
      work_dir: workDir.trim(),
      compose_file: composeFile.trim() || 'docker-compose.yml',
      git_repo_url: gitRepoUrl.trim() || undefined,
      git_branch: gitBranch.trim() || 'main',
      git_token: gitToken || undefined,
      registry_id: registryId,
      registry_url: registryUrl.trim() || undefined,
      registry_user: registryUser.trim() || undefined,
      registry_pass: registryPass || undefined,
      image_ref: imageRef.trim() || undefined,
      compose_from_git: composeFromGit && deployMode === 'build' && registryId !== 0,
      custom_log_path: (readAppLog && customLogPath.trim()) || undefined,
      log_parser_type: readAppLog ? logParserType : 'plain',
      node_id: nodeId,
    };

    try {
      const res = await api.createProject(payload);
      router.navigate(`/projects/${res.project.id}`);
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to create project');
    } finally {
      submitting = false;
    }
  }

  const inputCls = `${inputField} w-full`;
  const monoCls = `${inputCls} font-mono`;
</script>

{#snippet branchField(hint: string)}
  <div>
    <label for="project-branch" class={fieldLabel}>{tr('Git branch')}</label>
    <input id="project-branch" type="text" bind:value={gitBranch} placeholder="main" class={monoCls} />
    <span class={fieldHint}>{hint}</span>
  </div>
{/snippet}

<div class="space-y-6">
  <div class="space-y-1">
    <h1>{tr('Add project')}</h1>
    <p class="text-sm text-body">{tr('Choose where the app comes from and which server runs it.')}</p>
  </div>

  <form onsubmit={handleSubmit} class="grid items-start gap-6 xl:grid-cols-3">
    <div class="min-w-0 space-y-6 xl:col-span-2">
      <section class="{card} space-y-6 p-5 sm:p-6">
        <h2>{tr('Project')}</h2>
        <div class="grid gap-6 md:grid-cols-2">
          <div>
            <label for="project-name" class={fieldLabel}>{tr('Project name *')}</label>
            <input id="project-name" type="text" required bind:value={name} placeholder={tr('My Laravel App')} class={inputCls} />
          </div>
          <div>
            <label for="project-slug" class={fieldLabel}>Slug</label>
            <input
              id="project-slug"
              type="text"
              value={slug}
              oninput={(e) => (ownSlug = e.currentTarget.value)}
              placeholder="my-laravel-app"
              class={monoCls}
            />
            <span class={fieldHint}>{tr('Used in the webhook URL and as the Compose project name.')}</span>
          </div>
        </div>
        <DeployModePicker bind:value={deployMode} />
      </section>

      <section class="{card} space-y-6 p-5 sm:p-6">
        <h2>{deployMode === 'build' ? tr('Repository') : tr('Image')}</h2>

        {#if deployMode === 'build'}
          <div>
            <label for="project-repo" class={fieldLabel}>{tr('Git repository URL')}</label>
            <input id="project-repo" type="text" bind:value={gitRepoUrl} placeholder="https://github.com/org/repo.git" class={monoCls} />
          </div>
          <div class="grid gap-6 md:grid-cols-2">
            {@render branchField(tr('A push to this branch starts a deployment once the webhook is set up.'))}
            <div>
              <label for="project-git-token" class={fieldLabel}>{tr('Git token')}</label>
              <input id="project-git-token" type="password" autocomplete="off" bind:value={gitToken} placeholder="ghp_..." class={inputCls} />
              <span class={fieldHint}>{tr('Only for a private repository. Stored encrypted.')}</span>
            </div>
          </div>
          <div class="grid gap-6 md:grid-cols-2">
            <RegistrySelect bind:value={registryId} bind:host={registryHost} noneLabel={tr('None, build on the server that runs it')} />
            {#if registryId !== 0}
              <div>
                <label for="project-image" class={fieldLabel}>{tr('Image reference *')}</label>
                <input
                  id="project-image"
                  type="text"
                  required
                  bind:value={imageRef}
                  placeholder={`${registryHost || 'ghcr.io'}/org/app`}
                  class={monoCls}
                />
                <span class={fieldHint}>{tr('Built once, pushed here, then pulled by every target. Use this image in the Compose file.')}</span>
              </div>
            {:else}
              <div class="{alert('brand')} flex items-start gap-2 self-start p-4">
                <Icon name="info-circle" class="w-5 h-5" />
                <span>{tr('Choose a registry if you want to deploy to more than one server.')}</span>
              </div>
            {/if}
          </div>
          {#if registryId !== 0}
            <ComposeFromGitField bind:checked={composeFromGit} />
          {/if}
        {:else if deployMode === 'pull'}
          <div class="grid gap-6 md:grid-cols-2">
            <RegistrySelect bind:value={registryId} bind:host={registryHost} />
            <div>
              <label for="project-image" class={fieldLabel}>{tr('Image reference')}</label>
              <input
                id="project-image"
                type="text"
                bind:value={imageRef}
                placeholder={`${registryHost || 'ghcr.io'}/org/app`}
                class={monoCls}
              />
            </div>
          </div>
          {#if registryId === 0}
            <div class="grid gap-6 md:grid-cols-3">
              <div>
                <label for="project-registry-url" class={fieldLabel}>{tr('Registry URL')}</label>
                <input id="project-registry-url" type="text" bind:value={registryUrl} placeholder="ghcr.io" class={monoCls} />
              </div>
              <div>
                <label for="project-registry-user" class={fieldLabel}>{tr('Registry user')}</label>
                <input id="project-registry-user" type="text" autocomplete="off" bind:value={registryUser} placeholder={tr('username')} class={inputCls} />
              </div>
              <div>
                <label for="project-registry-pass" class={fieldLabel}>{tr('Registry password')}</label>
                <input
                  id="project-registry-pass"
                  type="password"
                  autocomplete="new-password"
                  bind:value={registryPass}
                  placeholder={tr('token or password')}
                  class={inputCls}
                />
              </div>
            </div>
          {/if}
          {@render branchField(tr("A push to this branch deploys the project's own server. Other servers follow the branch set in Targets."))}
        {:else}
          <div>
            <label for="project-image" class={fieldLabel}>{tr('Image reference')}</label>
            <input id="project-image" type="text" bind:value={imageRef} placeholder="my-app:latest" class={monoCls} />
            <span class={fieldHint}>
              {tr('After creating the project, upload the')} <code class="font-mono text-heading">.tar</code> {tr('or')}
              <code class="font-mono text-heading">.tar.gz</code> {tr('archive of this image.')}
            </span>
          </div>
        {/if}
      </section>

      <section class="{card} space-y-6 p-5 sm:p-6">
        <h2>{tr('Server')}</h2>
        <div class="grid gap-6 md:grid-cols-2">
          <div>
            <label for="project-node" class={fieldLabel}>{tr('Target node')}</label>
            <select id="project-node" bind:value={nodeId} class="{selectField} w-full">
              {#if nodes.length === 0}
                <option value={1}>{tr('local (controller)')}</option>
              {:else}
                {#each nodes as n (n.id)}
                  <option value={n.id}>{n.name} ({n.status})</option>
                {/each}
              {/if}
            </select>
          </div>
          <div>
            <label for="project-compose" class={fieldLabel}>{tr('Compose file')}</label>
            <input id="project-compose" type="text" bind:value={composeFile} placeholder="docker-compose.yml" class={monoCls} />
          </div>
        </div>
        <WorkDirField
          value={workDir}
          {nodeId}
          onChange={(path, found) => {
            ownWorkDir = path;
            if (found) composeFile = found;
          }}
        />
      </section>

      <section class="{card} space-y-6 p-5 sm:p-6">
        <div class="space-y-3">
          <h2>{tr('Application log')}</h2>
          <Toggle bind:checked={readAppLog} label={tr('Read a log file of the app')} />
          <p class="text-sm text-body">{tr('Container output is always available. Turn this on if the app also writes its own log file.')}</p>
        </div>
        {#if readAppLog}
          <div class="grid gap-6 md:grid-cols-3">
            <div class="md:col-span-2">
              <label for="project-log-path" class={fieldLabel}>{tr('Custom log path')}</label>
              <input
                id="project-log-path"
                type="text"
                bind:value={customLogPath}
                placeholder="{workDir}/storage/logs/laravel.log"
                class={monoCls}
              />
            </div>
            <div>
              <label for="project-log-parser" class={fieldLabel}>{tr('Log parser')}</label>
              <select id="project-log-parser" bind:value={logParserType} class="{selectField} w-full">
                <option value="plain">plain</option>
                <option value="laravel">laravel</option>
                <option value="json">json</option>
              </select>
            </div>
          </div>
        {/if}
      </section>
    </div>

    <aside aria-label={tr('Summary')} class="{card} min-w-0 divide-y divide-default xl:sticky xl:top-22">
      <div class="space-y-4 p-5 sm:p-6">
        <h2>{tr('Summary')}</h2>
        <dl class="space-y-3 text-sm">
          {#each summary as row (row.label)}
            <div class="flex items-start justify-between gap-4">
              <dt class="shrink-0 text-body">{row.label}</dt>
              <dd class="min-w-0 break-all text-end font-medium text-heading">{row.value}</dd>
            </div>
          {/each}
        </dl>
      </div>
      <div class="space-y-3 p-5 sm:p-6">
        <h2>{tr('After creating')}</h2>
        <ol class="list-decimal space-y-2 ps-5 text-sm text-body">
          {#each nextSteps as step (step)}
            <li>{step}</li>
          {/each}
        </ol>
      </div>
      <div class="space-y-3 p-5 sm:p-6">
        {#if error}
          <div role="alert" class="{alert('danger')} break-words p-4">{error}</div>
        {/if}
        <button type="submit" disabled={submitting} class="{btn('primary')} w-full">
          {submitting ? tr('Creating...') : tr('Create project')}
        </button>
        <button type="button" onclick={() => router.navigate('/')} class="{btn('secondary')} w-full">{tr('Cancel')}</button>
      </div>
    </aside>
  </form>
</div>

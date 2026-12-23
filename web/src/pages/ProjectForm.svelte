<script lang="ts">
  import { api } from '../lib/api';
  import { slugify } from '../lib/format';
  import { router } from '../lib/router.svelte';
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

  let readAppLog = $state(false);
  let customLogPath = $state('');
  let logParserType = $state<LogParserType>('plain');

  let submitting = $state(false);
  let error = $state('');

  let slug = $derived(ownSlug ?? slugify(name));
  let workDir = $derived(ownWorkDir ?? `${baseDir}/${slug || slugify(name)}`);
  let nodeName = $derived(nodes.find((n) => n.id === nodeId)?.name ?? 'local');

  const modeLabels: Record<DeployMode, string> = {
    build: 'Build from git',
    pull: 'Pull from registry',
    upload: 'Upload tarball',
  };

  let summary = $derived([
    { label: 'Project', value: name.trim() || '-' },
    { label: 'Mode', value: modeLabels[deployMode] },
    { label: 'Server', value: nodeName },
    ...(deployMode === 'upload' ? [] : [{ label: 'Branch', value: gitBranch.trim() || 'main' }]),
    { label: 'Folder', value: workDir },
  ]);

  let nextSteps = $derived.by(() => {
    const file = composeFile.trim() || 'docker-compose.yml';
    const envStep = 'Fill in the environment variables, if the app needs any.';
    if (deployMode === 'build' && registryId === 0) {
      return [envStep, 'Deploy. Dockotter clones the repository into the folder, so it must be new or empty.'];
    }
    const composeStep = `Put ${file} in the folder on the server.`;
    if (deployMode === 'upload') {
      return [composeStep, envStep, 'Upload the image archive to deploy it.'];
    }
    return [composeStep, envStep, 'Deploy, or add more servers in Targets first.'];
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
      custom_log_path: (readAppLog && customLogPath.trim()) || undefined,
      log_parser_type: readAppLog ? logParserType : 'plain',
      node_id: nodeId,
    };

    try {
      const res = await api.createProject(payload);
      router.navigate(`/projects/${res.project.id}`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create project';
    } finally {
      submitting = false;
    }
  }

  const inputCls = `${inputField} w-full`;
  const monoCls = `${inputCls} font-mono`;
</script>

{#snippet branchField(hint: string)}
  <div>
    <label for="project-branch" class={fieldLabel}>Git branch</label>
    <input id="project-branch" type="text" bind:value={gitBranch} placeholder="main" class={monoCls} />
    <span class={fieldHint}>{hint}</span>
  </div>
{/snippet}

<div class="space-y-6">
  <div class="space-y-1">
    <h1>Add project</h1>
    <p class="text-sm text-body">Choose where the app comes from and which server runs it.</p>
  </div>

  <form onsubmit={handleSubmit} class="grid items-start gap-6 xl:grid-cols-3">
    <div class="min-w-0 space-y-6 xl:col-span-2">
      <section class="{card} space-y-6 p-5 sm:p-6">
        <h2>Project</h2>
        <div class="grid gap-6 md:grid-cols-2">
          <div>
            <label for="project-name" class={fieldLabel}>Project name *</label>
            <input id="project-name" type="text" required bind:value={name} placeholder="My Laravel App" class={inputCls} />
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
            <span class={fieldHint}>Used in the webhook URL and as the Compose project name.</span>
          </div>
        </div>
        <DeployModePicker bind:value={deployMode} />
      </section>

      <section class="{card} space-y-6 p-5 sm:p-6">
        <h2>{deployMode === 'build' ? 'Repository' : 'Image'}</h2>

        {#if deployMode === 'build'}
          <div>
            <label for="project-repo" class={fieldLabel}>Git repository URL</label>
            <input id="project-repo" type="text" bind:value={gitRepoUrl} placeholder="https://github.com/org/repo.git" class={monoCls} />
          </div>
          <div class="grid gap-6 md:grid-cols-2">
            {@render branchField('A push to this branch starts a deployment once the webhook is set up.')}
            <div>
              <label for="project-git-token" class={fieldLabel}>Git token</label>
              <input id="project-git-token" type="password" autocomplete="off" bind:value={gitToken} placeholder="ghp_..." class={inputCls} />
              <span class={fieldHint}>Only for a private repository. Stored encrypted.</span>
            </div>
          </div>
          <div class="grid gap-6 md:grid-cols-2">
            <RegistrySelect bind:value={registryId} bind:host={registryHost} noneLabel="None, build on the server that runs it" />
            {#if registryId !== 0}
              <div>
                <label for="project-image" class={fieldLabel}>Image reference *</label>
                <input
                  id="project-image"
                  type="text"
                  required
                  bind:value={imageRef}
                  placeholder={`${registryHost || 'ghcr.io'}/org/app`}
                  class={monoCls}
                />
                <span class={fieldHint}>Built once, pushed here, then pulled by every target. Use this image in the Compose file.</span>
              </div>
            {:else}
              <div class="{alert('brand')} flex items-start gap-2 self-start p-4">
                <Icon name="info-circle" class="w-5 h-5" />
                <span>Choose a registry if you want to deploy to more than one server.</span>
              </div>
            {/if}
          </div>
        {:else if deployMode === 'pull'}
          <div class="grid gap-6 md:grid-cols-2">
            <RegistrySelect bind:value={registryId} bind:host={registryHost} />
            <div>
              <label for="project-image" class={fieldLabel}>Image reference</label>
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
                <label for="project-registry-url" class={fieldLabel}>Registry URL</label>
                <input id="project-registry-url" type="text" bind:value={registryUrl} placeholder="ghcr.io" class={monoCls} />
              </div>
              <div>
                <label for="project-registry-user" class={fieldLabel}>Registry user</label>
                <input id="project-registry-user" type="text" autocomplete="off" bind:value={registryUser} placeholder="username" class={inputCls} />
              </div>
              <div>
                <label for="project-registry-pass" class={fieldLabel}>Registry password</label>
                <input
                  id="project-registry-pass"
                  type="password"
                  autocomplete="new-password"
                  bind:value={registryPass}
                  placeholder="token or password"
                  class={inputCls}
                />
              </div>
            </div>
          {/if}
          {@render branchField("A push to this branch deploys the project's own server. Other servers follow the branch set in Targets.")}
        {:else}
          <div>
            <label for="project-image" class={fieldLabel}>Image reference</label>
            <input id="project-image" type="text" bind:value={imageRef} placeholder="my-app:latest" class={monoCls} />
            <span class={fieldHint}>
              After creating the project, upload the <code class="font-mono text-heading">.tar</code> or
              <code class="font-mono text-heading">.tar.gz</code> archive of this image.
            </span>
          </div>
        {/if}
      </section>

      <section class="{card} space-y-6 p-5 sm:p-6">
        <h2>Server</h2>
        <div class="grid gap-6 md:grid-cols-2">
          <div>
            <label for="project-node" class={fieldLabel}>Target node</label>
            <select id="project-node" bind:value={nodeId} class="{selectField} w-full">
              {#if nodes.length === 0}
                <option value={1}>local (controller)</option>
              {:else}
                {#each nodes as n (n.id)}
                  <option value={n.id}>{n.name} ({n.status})</option>
                {/each}
              {/if}
            </select>
          </div>
          <div>
            <label for="project-compose" class={fieldLabel}>Compose file</label>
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
          <h2>Application log</h2>
          <Toggle bind:checked={readAppLog} label="Read a log file of the app" />
          <p class="text-sm text-body">Container output is always available. Turn this on if the app also writes its own log file.</p>
        </div>
        {#if readAppLog}
          <div class="grid gap-6 md:grid-cols-3">
            <div class="md:col-span-2">
              <label for="project-log-path" class={fieldLabel}>Custom log path</label>
              <input
                id="project-log-path"
                type="text"
                bind:value={customLogPath}
                placeholder="{workDir}/storage/logs/laravel.log"
                class={monoCls}
              />
            </div>
            <div>
              <label for="project-log-parser" class={fieldLabel}>Log parser</label>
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

    <aside aria-label="Summary" class="{card} min-w-0 divide-y divide-default xl:sticky xl:top-22">
      <div class="space-y-4 p-5 sm:p-6">
        <h2>Summary</h2>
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
        <h2>After creating</h2>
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
          {submitting ? 'Creating...' : 'Create project'}
        </button>
        <button type="button" onclick={() => router.navigate('/')} class="{btn('secondary')} w-full">Cancel</button>
      </div>
    </aside>
  </form>
</div>

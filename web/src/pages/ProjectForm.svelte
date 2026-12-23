<script lang="ts">
  import { api } from '../lib/api';
  import { slugify } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import RegistrySelect from '../components/RegistrySelect.svelte';
  import DirectoryPickerModal from '../components/DirectoryPickerModal.svelte';
  import type { DeployMode, LogParserType, NodeInfo, ProjectPayload } from '../lib/types';

  let name = $state('');
  let slug = $state('');
  let slugTouched = $state(false);
  let deployMode = $state<DeployMode>('build');
  let nodeId = $state(1);
  let nodes = $state<NodeInfo[]>([]);
  let workDir = $state('/var/www/');
  let workDirTouched = $state(false);
  let showDirPicker = $state(false);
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

  let customLogPath = $state('');
  let logParserType = $state<LogParserType>('plain');

  let submitting = $state(false);
  let error = $state('');

  $effect(() => {
    api
      .listNodes()
      .then((res) => {
        nodes = res.nodes ?? [];
      })
      .catch(() => {});
  });

  function handleNameInput(val: string) {
    name = val;
    if (!slugTouched) {
      const nextSlug = slugify(val);
      slug = nextSlug;
      if (!workDirTouched) {
        workDir = nextSlug ? `/var/www/${nextSlug}` : '/var/www/';
      }
    }
  }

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
      custom_log_path: customLogPath.trim() || undefined,
      log_parser_type: logParserType,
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

  const inputCls =
    'w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none';
</script>

<div class="max-w-3xl space-y-6">
  <div class="space-y-1">
    <h1>Create new project</h1>
    <p class="text-[14px] text-[var(--ink-secondary)]">
      Configure deployment mode, target host node, and application log observability.
    </p>
  </div>

  <form onsubmit={handleSubmit} class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] divide-y divide-[var(--border)] overflow-hidden">
    <!-- General section -->
    <section class="p-6 space-y-4">
      <h2>General configuration</h2>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Project name *</span>
          <input
            type="text"
            required
            value={name}
            oninput={(e) => handleNameInput(e.currentTarget.value)}
            placeholder="My Laravel App"
            class={inputCls}
          />
        </label>

        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Slug (Compose project)</span>
          <input
            type="text"
            value={slug}
            oninput={(e) => {
              slugTouched = true;
              slug = e.currentTarget.value;
            }}
            placeholder="my-laravel-app"
            class="{inputCls} font-mono"
          />
        </label>
      </div>

      <fieldset class="space-y-1.5">
        <legend class="block text-[13px] font-medium text-[var(--ink-primary)]">Deployment mode *</legend>
        <div class="grid grid-cols-1 sm:grid-cols-3 rounded-lg border border-[var(--border)] bg-[var(--bg-page)] overflow-hidden divide-y sm:divide-y-0 sm:divide-x divide-[var(--border)]">
          {#each [
            { id: 'build', title: 'Build from git', desc: 'git pull + compose build' },
            { id: 'pull', title: 'Pull from registry', desc: 'compose pull + up' },
            { id: 'upload', title: 'Upload tarball', desc: 'chunked docker save load' },
          ] as opt (opt.id)}
            <label
              class="cursor-pointer p-3.5 transition-colors duration-150 {deployMode === opt.id
                ? 'bg-[var(--accent-tint)] text-[var(--accent)]'
                : 'bg-[var(--bg-surface)] text-[var(--ink-secondary)] hover:bg-[var(--bg-page)]'}"
            >
              <input
                type="radio"
                name="deploy_mode"
                value={opt.id}
                checked={deployMode === opt.id}
                onchange={() => (deployMode = opt.id as DeployMode)}
                class="sr-only"
              />
              <div class="text-[14px] font-semibold {deployMode === opt.id ? 'text-[var(--accent)]' : 'text-[var(--ink-primary)]'}">
                {opt.title}
              </div>
              <div class="text-[13px] text-[var(--ink-secondary)] mt-0.5">{opt.desc}</div>
            </label>
          {/each}
        </div>
      </fieldset>

      <div class="grid grid-cols-1 sm:grid-cols-[1fr_1.6fr_1fr] gap-4">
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
          <label for="project-work-dir" class="block text-[13px] font-medium text-[var(--ink-primary)]">Work directory *</label>
          <div class="flex items-center gap-2">
            <input
              id="project-work-dir"
              type="text"
              required
              bind:value={workDir}
              oninput={() => (workDirTouched = true)}
              placeholder="/var/www/my-app"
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
          <input
            type="text"
            bind:value={composeFile}
            placeholder="docker-compose.yml"
            class="{inputCls} font-mono"
          />
        </label>
      </div>
    </section>

    <!-- Mode specific section -->
    <section class="p-6 space-y-4">
      <h2>Deployment source ({deployMode})</h2>

      {#if deployMode === 'build'}
        <div class="space-y-4">
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Git repository URL</span>
            <input
              type="text"
              bind:value={gitRepoUrl}
              placeholder="https://github.com/org/repo.git"
              class="{inputCls} font-mono"
            />
          </label>
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <label class="block space-y-1.5">
              <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Git branch</span>
              <input type="text" bind:value={gitBranch} placeholder="main" class="{inputCls} font-mono" />
            </label>
            <label class="block space-y-1.5">
              <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Git token (optional)</span>
              <input
                type="password"
                bind:value={gitToken}
                placeholder="ghp_... (encrypted with AES-256-GCM)"
                class={inputCls}
              />
            </label>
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
            <input
              type="text"
              bind:value={imageRef}
              placeholder={`${registryHost || 'ghcr.io'}/org/app`}
              class="{inputCls} font-mono"
            />
          </label>
          {#if registryId === 0}
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <label class="block space-y-1.5">
                <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Registry URL</span>
                <input type="text" bind:value={registryUrl} placeholder="ghcr.io" class="{inputCls} font-mono" />
              </label>
              <label class="block space-y-1.5">
                <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Registry user</span>
                <input type="text" bind:value={registryUser} placeholder="username" class={inputCls} />
              </label>
              <label class="block space-y-1.5">
                <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Registry password</span>
                <input type="password" bind:value={registryPass} placeholder="token or password" class={inputCls} />
              </label>
            </div>
          {/if}
        </div>
      {:else}
        <div class="space-y-3">
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Target image reference</span>
            <input type="text" bind:value={imageRef} placeholder="my-app:latest" class="{inputCls} font-mono" />
          </label>
          <p class="text-[13px] text-[var(--ink-secondary)]">
            After creation, upload your exported <code class="font-mono text-[var(--ink-primary)]">.tar</code> or
            <code class="font-mono text-[var(--ink-primary)]">.tar.gz</code> image archive from Overview or Project overview.
          </p>
        </div>
      {/if}
    </section>

    <!-- Observability section -->
    <section class="p-6 space-y-4">
      <h2>Application log observability</h2>
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <label class="block space-y-1.5 sm:col-span-2">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Custom log path (optional)</span>
          <input
            type="text"
            bind:value={customLogPath}
            placeholder="/var/www/my-app/storage/logs/laravel.log"
            class="{inputCls} font-mono"
          />
        </label>
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Log parser</span>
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
        {#if error}
          <span class="text-[13px] font-medium text-[var(--status-err-fg)]">{error}</span>
        {/if}
      </div>
      <div class="flex items-center gap-2.5">
        <button
          type="button"
          onclick={() => router.navigate('/')}
          class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-4 py-2 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
        >
          Cancel
        </button>
        <button
          type="submit"
          disabled={submitting}
          class="rounded-lg bg-[var(--accent-solid)] px-5 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
        >
          {submitting ? 'Creating...' : 'Create project'}
        </button>
      </div>
    </div>
  </form>
</div>

{#if showDirPicker}
  <DirectoryPickerModal
    initialPath={workDir}
    onClose={() => (showDirPicker = false)}
    onSelect={(selectedPath, detectedCompose) => {
      workDir = selectedPath;
      workDirTouched = true;
      if (detectedCompose) {
        composeFile = detectedCompose;
      }
      showDirPicker = false;
    }}
  />
{/if}

<script lang="ts">
  import { api } from '../lib/api';
  import { slugify } from '../lib/format';
  import { tr, type MessageKey } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import type { MigrateMode, NodeInfo, Project, Target } from '../lib/types';
  import { alert, btn, card, inputField, selectField } from '../lib/ui';

  interface Props {
    projectId: string;
  }

  let { projectId }: Props = $props();

  let project = $state<Project | null>(null);
  let targets = $state<Target[]>([]);
  let nodes = $state<NodeInfo[]>([]);
  let loading = $state(true);
  let error = $state('');

  // null: form closed, 'new': adding, otherwise the target being edited.
  let editing = $state<Target | 'new' | null>(null);
  let name = $state('');
  let nodeId = $state(1);
  let branch = $state('');
  let workDir = $state('');
  let workDirTouched = $state(false);
  let composeFile = $state('');
  let composeName = $state('');
  let composeNameTouched = $state(false);
  let migrateMode = $state<MigrateMode>('off');
  let tunnelId = $state('');
  let zoneId = $state('');
  let saving = $state(false);
  let formError = $state('');

  let confirmDeleteId = $state<number | null>(null);
  let deleting = $state(false);
  let confirmMigrateId = $state<number | null>(null);
  let migrating = $state(false);
  let testingId = $state<number | null>(null);
  let tunnelResults = $state<Record<number, { ok: boolean; message: string }>>({});

  const migrateLabels: Record<MigrateMode, MessageKey> = {
    off: 'Off',
    manual: 'Manual, with the Run migration button',
    auto: 'Automatic, before each new version starts',
  };

  let needsRegistry = $derived(
    project?.deploy_mode === 'build' &&
      !project.registry_id &&
      new Set(targets.map((t) => t.branch)).size < targets.length,
  );
  let editingPrimary = $derived(editing !== null && editing !== 'new' && editing.is_primary);

  $effect(() => {
    if (!projectId) return;
    const id = projectId;
    let active = true;
    loading = true;
    error = '';
    editing = null;
    Promise.all([api.getProject(id), api.listTargets(id), api.listNodes()])
      .then(([projectRes, targetRes, nodeRes]) => {
        if (!active) return;
        project = projectRes.project;
        targets = targetRes.targets;
        nodes = nodeRes.nodes ?? [];
      })
      .catch((err) => {
        if (active) error = err instanceof Error ? err.message : tr('Failed to load targets');
      })
      .finally(() => {
        if (active) loading = false;
      });
    return () => {
      active = false;
    };
  });

  function nodeOf(id: number): NodeInfo | undefined {
    return nodes.find((n) => n.id === id);
  }

  let baseDir = $derived(nodeOf(nodeId)?.base_dir ?? '/var/www');

  // Every server can keep its apps in a different folder.
  function suggestWorkDir() {
    if (editing !== 'new' || workDirTouched || !project) return;
    const same = project.work_dir.startsWith(`${baseDir}/`);
    workDir = same ? project.work_dir : `${baseDir}/${project.work_dir.split('/').pop() || project.slug}`;
  }

  // The project slug works on any server that does not run this project yet.
  function suggestComposeName() {
    if (editing !== 'new' || composeNameTouched || !project) return;
    const taken = targets.some((t) => t.node_id === nodeId && t.compose_name === project!.slug);
    composeName = taken ? slugify(`${project.slug}-${name || 'target'}`) : project.slug;
  }

  function openNew() {
    if (!project) return;
    editing = 'new';
    formError = '';
    name = '';
    const used = new Set(targets.map((t) => t.node_id));
    nodeId = nodes.find((n) => !used.has(n.id))?.id ?? 1;
    branch = project.git_branch || 'main';
    workDirTouched = false;
    suggestWorkDir();
    composeFile = project.compose_file || 'docker-compose.yml';
    composeNameTouched = false;
    migrateMode = 'off';
    tunnelId = '';
    zoneId = '';
    suggestComposeName();
  }

  function openEdit(t: Target) {
    editing = t;
    formError = '';
    name = t.name;
    nodeId = t.node_id;
    branch = t.branch;
    workDir = t.work_dir;
    composeFile = t.compose_file;
    composeName = t.compose_name;
    migrateMode = t.migrate_mode;
    tunnelId = t.tunnel_id;
    zoneId = t.zone_id;
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (editing === null) return;
    saving = true;
    formError = '';
    const shared = {
      name: name.trim(),
      migrate_mode: migrateMode,
      tunnel_id: tunnelId.trim(),
      zone_id: zoneId.trim(),
    };
    const payload = editingPrimary
      ? shared
      : {
          ...shared,
          node_id: nodeId,
          branch: branch.trim(),
          work_dir: workDir.trim(),
          compose_file: composeFile.trim(),
          compose_name: composeName.trim(),
        };
    try {
      if (editing === 'new') {
        await api.createTarget(projectId, payload);
      } else {
        await api.updateTarget(editing.id, payload);
      }
      targets = (await api.listTargets(projectId)).targets;
      tunnelResults = {};
      editing = null;
    } catch (err) {
      formError = err instanceof Error ? err.message : tr('Failed to save target');
    } finally {
      saving = false;
    }
  }

  async function handleDelete(t: Target) {
    deleting = true;
    error = '';
    try {
      await api.deleteTarget(t.id);
      targets = targets.filter((x) => x.id !== t.id);
      if (editing !== null && editing !== 'new' && editing.id === t.id) editing = null;
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to delete target');
    } finally {
      deleting = false;
      confirmDeleteId = null;
    }
  }

  async function handleTestTunnel(t: Target) {
    testingId = t.id;
    let result: { ok: boolean; message: string };
    try {
      result = await api.testTargetTunnel(t.id);
    } catch (err) {
      result = { ok: false, message: err instanceof Error ? err.message : tr('Tunnel test failed') };
    }
    tunnelResults = { ...tunnelResults, [t.id]: result };
    testingId = null;
  }

  async function handleMigrate(t: Target) {
    migrating = true;
    error = '';
    try {
      const { deployment } = await api.runMigration(t.id);
      router.navigate(`/projects/${projectId}/logs?tab=build&deployment=${deployment.id}`);
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to start migration');
    } finally {
      migrating = false;
      confirmMigrateId = null;
    }
  }

  function goLink(e: MouseEvent, path: string) {
    e.preventDefault();
    router.navigate(path);
  }

  const inputCls = `${inputField} w-full`;
  const buttonCls = btn('secondary', 'sm');
</script>

{#snippet field(label: string, value: string)}
  <div class="min-w-0">
    <dt class="text-sm text-body-subtle">{label}</dt>
    <dd class="font-mono text-sm text-heading break-all">{value}</dd>
  </div>
{/snippet}

{#snippet form()}
  <form onsubmit={handleSubmit} class="p-5 space-y-4 bg-neutral-secondary">
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
      <label class="block space-y-1.5">
        <span class="block text-sm font-medium text-heading">{tr('Name *')}</span>
        <input type="text" required bind:value={name} oninput={suggestComposeName} placeholder={tr('Server A')} class={inputCls} />
      </label>
      {#if !editingPrimary}
        <label class="block space-y-1.5">
          <span class="block text-sm font-medium text-heading">{tr('Node')}</span>
          <select
            bind:value={nodeId}
            onchange={() => {
              suggestComposeName();
              suggestWorkDir();
            }}
            class="{selectField} w-full">
            {#each nodes as n (n.id)}
              <option value={n.id}>{n.name} ({n.status})</option>
            {/each}
          </select>
        </label>
        <label class="block space-y-1.5">
          <span class="block text-sm font-medium text-heading">{tr('Branch')}</span>
          <input type="text" required bind:value={branch} class="{inputCls} font-mono" />
        </label>
        <label class="block space-y-1.5">
          <span class="block text-sm font-medium text-heading">{tr('Work directory')}</span>
          <input
            type="text"
            required
            bind:value={workDir}
            oninput={() => (workDirTouched = true)}
            class="{inputCls} font-mono"
          />
          <span class="block text-sm text-body">
            {tr('Must be inside {dir}, the app folder of this server.', { dir: baseDir })}
          </span>
        </label>
        <label class="block space-y-1.5">
          <span class="block text-sm font-medium text-heading">{tr('Compose file')}</span>
          <input type="text" required bind:value={composeFile} class="{inputCls} font-mono" />
        </label>
        <label class="block space-y-1.5">
          <span class="block text-sm font-medium text-heading">{tr('Compose name')}</span>
          <input
            type="text"
            required
            bind:value={composeName}
            oninput={() => (composeNameTouched = true)}
            class="{inputCls} font-mono"
          />
        </label>
      {/if}
      <label class="block space-y-1.5">
        <span class="block text-sm font-medium text-heading">{tr('Database migration')}</span>
        <select bind:value={migrateMode} class="{selectField} w-full">
          {#each Object.entries(migrateLabels) as [mode, label] (mode)}
            <option value={mode}>{tr(label)}</option>
          {/each}
        </select>
      </label>
      <label class="block space-y-1.5 sm:col-start-1">
        <span class="block text-sm font-medium text-heading">{tr('Cloudflare tunnel ID')}</span>
        <input type="text" bind:value={tunnelId} placeholder={tr("Optional, UUID of this server's tunnel")} class="{inputCls} font-mono" />
      </label>
      <label class="block space-y-1.5">
        <span class="block text-sm font-medium text-heading">{tr('Cloudflare zone ID')}</span>
        <input type="text" bind:value={zoneId} placeholder={tr("Optional, the panel's zone if empty")} class="{inputCls} font-mono" />
      </label>
    </div>
    <p class="text-sm text-body">
      {tr('Run cloudflared on the server yourself. Each server needs its own tunnel. After changing either ID, re-sync its domains in')}
      <a href="/domains" onclick={(e) => goLink(e, '/domains')} class="font-medium text-fg-brand hover:underline">{tr('Domains')}</a>.
    </p>
    {#if migrateMode !== 'off' && !project?.migrate_command}
      <p class="text-sm text-fg-warning">
        {tr('Nothing runs until a migration command is set in')}
        <a href="/projects/{projectId}/settings" onclick={(e) => goLink(e, `/projects/${projectId}/settings`)} class="font-medium underline">{tr('Settings')}</a>.
      </p>
    {/if}
    {#if editingPrimary}
      <p class="text-sm text-body">
        {tr("The primary target's node, branch, and folder are changed in")}
        <a href="/projects/{projectId}/settings" onclick={(e) => goLink(e, `/projects/${projectId}/settings`)} class="font-medium text-fg-brand hover:underline">{tr('Settings')}</a>.
      </p>
    {:else}
      <p class="text-sm text-body">
        {project?.compose_from_git
          ? tr('The Compose file comes from the repository, and the folder is created if needed. Two targets on one node need different Compose names and folders.')
          : tr('Place the Compose file in the work directory on that server yourself. Two targets on one node need different Compose names and folders.')}
      </p>
    {/if}
    {#if formError}
      <p role="alert" class="text-sm font-medium text-fg-danger-strong">{formError}</p>
    {/if}
    <div class="flex items-center gap-2.5">
      <button
        type="submit"
        disabled={saving}
        class={btn('primary', 'sm')}
      >
        {saving ? tr('Saving...') : editing === 'new' ? tr('Add target') : tr('Save target')}
      </button>
      <button type="button" onclick={() => (editing = null)} class={buttonCls}>{tr('Cancel')}</button>
    </div>
  </form>
{/snippet}

{#if loading}
  <div class="p-8 text-sm text-body">{tr('Loading targets...')}</div>
{:else if !project}
  <div class="{alert('danger')} px-4 py-3">
    {error || tr('Project not found')}
  </div>
{:else}
  <div class="space-y-5">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div class="space-y-1">
        <h1>{tr('Targets: {name}', { name: project.name })}</h1>
        <p class="text-sm text-body">{tr('The servers this project belongs on, and the branch each one follows.')}</p>
      </div>
      <button
        type="button"
        onclick={openNew}
        class={btn('primary')}
      >
        {tr('Add target')}
      </button>
    </div>

    {#if needsRegistry}
      <div class="{alert('warning')} px-4 py-2.5">
        {tr('Several targets follow the same branch, but this project has no registry to send the image through, so a push to that branch is refused. Choose one in')}
        <a href="/projects/{projectId}/settings" onclick={(e) => goLink(e, `/projects/${projectId}/settings`)} class="font-medium underline">{tr('Settings')}</a>.
      </div>
    {:else if project.deploy_mode === 'upload' && targets.length > 1}
      <div class="{alert('warning')} px-4 py-2.5">
        {tr('Uploaded images are only deployed to the primary target.')}
      </div>
    {/if}
    {#if error}
      <div role="alert" class="{alert('danger')} px-4 py-2.5">
        {error}
      </div>
    {/if}

    {#if editing === 'new'}
      <section aria-label={tr('Add target')} class="rounded-base border border-default overflow-hidden">
        {@render form()}
      </section>
    {/if}

    <ul class="grid items-start gap-4 xl:grid-cols-2">
      {#each targets as t (t.id)}
        {@const node = nodeOf(t.node_id)}
        <li class="{card} overflow-hidden">
          <div class="p-5 space-y-4">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="min-w-0">
                <h2 class="break-words">
                  {t.name}
                  {#if t.is_primary && t.name.toLowerCase() !== 'primary'}
                    <span class="text-sm font-medium text-body-subtle">{tr('primary')}</span>
                  {/if}
                </h2>
                <p class="text-sm text-body">
                  {node ? `${node.name} (${node.status})` : `Node #${t.node_id}`}
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <a
                  href="/projects/{projectId}/env?target={t.id}"
                  onclick={(e) => goLink(e, `/projects/${projectId}/env?target=${t.id}`)}
                  class={buttonCls}
                >
                  {tr('Own env values ({count})', { count: t.env_count })}
                </a>
                {#if t.migrate_mode !== 'off' && project.migrate_command}
                  <button type="button" onclick={() => (confirmMigrateId = t.id)} aria-label={tr('Run migration on {name}', { name: t.name })} class={buttonCls}>
                    {tr('Run migration')}
                  </button>
                {/if}
                {#if t.tunnel_id}
                  <button
                    type="button"
                    disabled={testingId !== null}
                    onclick={() => void handleTestTunnel(t)}
                    aria-label={tr('Test tunnel of {name}', { name: t.name })}
                    class="{buttonCls} disabled:opacity-50"
                  >
                    {testingId === t.id ? tr('Testing...') : tr('Test tunnel')}
                  </button>
                {/if}
                <button type="button" onclick={() => openEdit(t)} aria-label={tr('Edit {name}', { name: t.name })} class={buttonCls}>{tr('Edit')}</button>
                {#if !t.is_primary}
                  <button
                    type="button"
                    onclick={() => (confirmDeleteId = t.id)}
                    aria-label={tr('Delete {name}', { name: t.name })}
                    class={btn('danger-soft', 'sm')}
                  >
                    {tr('Delete')}
                  </button>
                {/if}
              </div>
            </div>

            <dl class="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-3">
              {@render field(tr('Branch'), t.branch)}
              {@render field(tr('Work directory'), t.work_dir)}
              {@render field(tr('Compose file'), t.compose_file)}
              {@render field(tr('Compose name'), t.compose_name)}
              {#if t.tunnel_id}{@render field(tr('Cloudflare tunnel'), t.tunnel_id)}{/if}
              {#if t.zone_id}{@render field(tr('Cloudflare zone'), t.zone_id)}{/if}
              {#if t.migrate_mode !== 'off'}
                <div class="min-w-0">
                  <dt class="text-sm text-body-subtle">{tr('Database migration')}</dt>
                  <dd class="text-sm text-heading">
                    {project.migrate_command ? tr(migrateLabels[t.migrate_mode]) : tr('No command set in Settings')}
                  </dd>
                </div>
              {/if}
            </dl>

            {#if tunnelResults[t.id]}
              {@const result = tunnelResults[t.id]}
              <p
                role="status"
                class="rounded-base border px-3.5 py-2 text-sm break-words {result.ok
                  ? 'border-success-subtle bg-success-soft text-fg-success-strong'
                  : 'border-danger-subtle bg-danger-soft text-fg-danger-strong'}"
              >
                {result.message}
              </p>
            {/if}
            {#if confirmMigrateId === t.id}
              <div class="{alert('warning')} flex flex-wrap items-center gap-3 px-4 py-3">
                <span class="min-w-0 text-sm text-fg-warning break-words">
                  {tr('Run')} <code class="font-mono">{project.migrate_command}</code> {tr('on the database of {name}? Dockotter makes no backup and cannot undo it.', { name: t.name })}
                </span>
                <button
                  type="button"
                  disabled={migrating}
                  onclick={() => void handleMigrate(t)}
                  class={btn('primary', 'sm')}
                >
                  {migrating ? tr('Starting...') : tr('Yes, run it')}
                </button>
                <button type="button" onclick={() => (confirmMigrateId = null)} class={buttonCls}>{tr('Cancel')}</button>
              </div>
            {/if}
            {#if confirmDeleteId === t.id}
              <div class="{alert('danger')} flex flex-wrap items-center gap-3 px-4 py-3">
                <span class="text-sm text-fg-danger-strong">
                  {tr('Delete {name} and its own env values? Containers and files on the server stay.', { name: t.name })}
                </span>
                <button
                  type="button"
                  disabled={deleting}
                  onclick={() => void handleDelete(t)}
                  class={btn('danger', 'sm')}
                >
                  {deleting ? tr('Deleting...') : tr('Yes, delete')}
                </button>
                <button type="button" onclick={() => (confirmDeleteId = null)} class={buttonCls}>{tr('Cancel')}</button>
              </div>
            {/if}
          </div>
          {#if editing !== null && editing !== 'new' && editing.id === t.id}
            <div class="border-t border-default">{@render form()}</div>
          {/if}
        </li>
      {/each}
    </ul>
  </div>
{/if}

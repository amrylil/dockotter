<script lang="ts">
  import { api } from '../lib/api';
  import { slugify } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import type { NodeInfo, Project, Target } from '../lib/types';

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
  let composeFile = $state('');
  let composeName = $state('');
  let composeNameTouched = $state(false);
  let saving = $state(false);
  let formError = $state('');

  let confirmDeleteId = $state<number | null>(null);
  let deleting = $state(false);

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
        if (active) error = err instanceof Error ? err.message : 'Failed to load targets';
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
    workDir = project.work_dir;
    composeFile = project.compose_file || 'docker-compose.yml';
    composeNameTouched = false;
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
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (editing === null) return;
    saving = true;
    formError = '';
    const payload = editingPrimary
      ? { name: name.trim() }
      : {
          name: name.trim(),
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
      editing = null;
    } catch (err) {
      formError = err instanceof Error ? err.message : 'Failed to save target';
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
      error = err instanceof Error ? err.message : 'Failed to delete target';
    } finally {
      deleting = false;
      confirmDeleteId = null;
    }
  }

  function goLink(e: MouseEvent, path: string) {
    e.preventDefault();
    router.navigate(path);
  }

  const inputCls =
    'w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none';
  const buttonCls =
    'rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150';
</script>

{#snippet field(label: string, value: string)}
  <div class="min-w-0">
    <dt class="text-[13px] text-[var(--ink-muted)]">{label}</dt>
    <dd class="font-mono text-[13px] text-[var(--ink-primary)] break-all">{value}</dd>
  </div>
{/snippet}

{#snippet form()}
  <form onsubmit={handleSubmit} class="p-5 space-y-4 bg-[var(--bg-page)]">
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
      <label class="block space-y-1.5">
        <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Name *</span>
        <input type="text" required bind:value={name} oninput={suggestComposeName} placeholder="Server A" class={inputCls} />
      </label>
      {#if !editingPrimary}
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Node</span>
          <select bind:value={nodeId} onchange={suggestComposeName} class={inputCls}>
            {#each nodes as n (n.id)}
              <option value={n.id}>{n.name} ({n.status})</option>
            {/each}
          </select>
        </label>
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Branch</span>
          <input type="text" required bind:value={branch} class="{inputCls} font-mono" />
        </label>
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Work directory</span>
          <input type="text" required bind:value={workDir} class="{inputCls} font-mono" />
        </label>
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Compose file</span>
          <input type="text" required bind:value={composeFile} class="{inputCls} font-mono" />
        </label>
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Compose name</span>
          <input
            type="text"
            required
            bind:value={composeName}
            oninput={() => (composeNameTouched = true)}
            class="{inputCls} font-mono"
          />
        </label>
      {/if}
    </div>
    {#if editingPrimary}
      <p class="text-[13px] text-[var(--ink-secondary)]">
        The primary target's node, branch, and folder are changed in
        <a href="/projects/{projectId}/settings" onclick={(e) => goLink(e, `/projects/${projectId}/settings`)} class="font-medium text-[var(--accent)] hover:underline">Settings</a>.
      </p>
    {:else}
      <p class="text-[13px] text-[var(--ink-secondary)]">
        Place the Compose file in the work directory on that server yourself. Two targets on one node need different Compose names and folders.
      </p>
    {/if}
    {#if formError}
      <p role="alert" class="text-[13px] font-medium text-[var(--status-err-fg)]">{formError}</p>
    {/if}
    <div class="flex items-center gap-2.5">
      <button
        type="submit"
        disabled={saving}
        class="rounded-lg bg-[var(--accent-solid)] px-4 py-1.5 text-[13px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
      >
        {saving ? 'Saving...' : editing === 'new' ? 'Add target' : 'Save target'}
      </button>
      <button type="button" onclick={() => (editing = null)} class={buttonCls}>Cancel</button>
    </div>
  </form>
{/snippet}

{#if loading}
  <div class="p-8 text-[14px] text-[var(--ink-secondary)]">Loading targets...</div>
{:else if !project}
  <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-3 text-[14px] text-[var(--status-err-fg)]">
    {error || 'Project not found'}
  </div>
{:else}
  <div class="max-w-4xl space-y-5">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div class="space-y-1">
        <h1>Targets: {project.name}</h1>
        <p class="text-[14px] text-[var(--ink-secondary)]">The servers this project belongs on, and the branch each one follows.</p>
      </div>
      <button
        type="button"
        onclick={openNew}
        class="rounded-md bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] transition-colors duration-150"
      >
        Add target
      </button>
    </div>

    {#if needsRegistry}
      <div class="rounded-lg border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-4 py-2.5 text-[13px] text-[var(--status-warn-fg)]">
        Several targets follow the same branch, but this project has no registry to send the image through, so a push to that branch is refused. Choose one in
        <a href="/projects/{projectId}/settings" onclick={(e) => goLink(e, `/projects/${projectId}/settings`)} class="font-medium underline">Settings</a>.
      </div>
    {:else if project.deploy_mode === 'upload' && targets.length > 1}
      <div class="rounded-lg border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-4 py-2.5 text-[13px] text-[var(--status-warn-fg)]">
        Uploaded images are only deployed to the primary target.
      </div>
    {/if}
    {#if error}
      <div role="alert" class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-2.5 text-[13px] text-[var(--status-err-fg)]">
        {error}
      </div>
    {/if}

    {#if editing === 'new'}
      <section aria-label="Add target" class="rounded-lg border border-[var(--border)] overflow-hidden">
        {@render form()}
      </section>
    {/if}

    <ul class="space-y-4">
      {#each targets as t (t.id)}
        {@const node = nodeOf(t.node_id)}
        <li class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
          <div class="p-5 space-y-4">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="min-w-0">
                <h2 class="break-words">
                  {t.name}
                  {#if t.is_primary && t.name.toLowerCase() !== 'primary'}
                    <span class="text-[13px] font-medium text-[var(--ink-muted)]">primary</span>
                  {/if}
                </h2>
                <p class="text-[13px] text-[var(--ink-secondary)]">
                  {node ? `${node.name} (${node.status})` : `Node #${t.node_id}`}
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <a
                  href="/projects/{projectId}/env?target={t.id}"
                  onclick={(e) => goLink(e, `/projects/${projectId}/env?target=${t.id}`)}
                  class={buttonCls}
                >
                  Own env values ({t.env_count})
                </a>
                <button type="button" onclick={() => openEdit(t)} aria-label="Edit {t.name}" class={buttonCls}>Edit</button>
                {#if !t.is_primary}
                  <button
                    type="button"
                    onclick={() => (confirmDeleteId = t.id)}
                    aria-label="Delete {t.name}"
                    class="rounded-lg border border-[var(--border)] px-3 py-1.5 text-[13px] font-medium text-[var(--status-err-fg)] hover:bg-[var(--status-err-bg)] transition-colors duration-150"
                  >
                    Delete
                  </button>
                {/if}
              </div>
            </div>

            <dl class="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-3">
              {@render field('Branch', t.branch)}
              {@render field('Work directory', t.work_dir)}
              {@render field('Compose file', t.compose_file)}
              {@render field('Compose name', t.compose_name)}
            </dl>

            {#if confirmDeleteId === t.id}
              <div class="flex flex-wrap items-center gap-3 rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-3">
                <span class="text-[13px] text-[var(--status-err-fg)]">
                  Delete {t.name} and its own env values? Containers and files on the server stay.
                </span>
                <button
                  type="button"
                  disabled={deleting}
                  onclick={() => void handleDelete(t)}
                  class="rounded-lg bg-[var(--status-err-solid)] px-3 py-1.5 text-[13px] font-semibold text-white hover:bg-[var(--status-err-solid-hover)] disabled:opacity-50 transition-colors duration-150"
                >
                  {deleting ? 'Deleting...' : 'Yes, delete'}
                </button>
                <button type="button" onclick={() => (confirmDeleteId = null)} class={buttonCls}>Cancel</button>
              </div>
            {/if}
          </div>
          {#if editing !== null && editing !== 'new' && editing.id === t.id}
            <div class="border-t border-[var(--border)]">{@render form()}</div>
          {/if}
        </li>
      {/each}
    </ul>
  </div>
{/if}

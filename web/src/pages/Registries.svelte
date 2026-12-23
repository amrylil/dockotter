<script lang="ts">
  import { api } from '../lib/api';
  import type { NodeInfo, Registry, RegistryTestResult } from '../lib/types';

  type Preset = 'ghcr' | 'dockerhub' | 'custom';

  const presets: { id: Preset; label: string; host: string; tokenHint: string }[] = [
    {
      id: 'ghcr',
      label: 'GitHub (GHCR)',
      host: 'ghcr.io',
      tokenHint: 'Use classic personal access tokens: write:packages to push, read:packages to pull.',
    },
    {
      id: 'dockerhub',
      label: 'Docker Hub',
      host: 'docker.io',
      tokenHint: 'Use access tokens: Read & Write to push, Read-only to pull.',
    },
    {
      id: 'custom',
      label: 'Custom',
      host: '',
      tokenHint: 'Any registry served over HTTPS, such as Harbor or GitLab.',
    },
  ];

  let registries = $state<Registry[]>([]);
  let nodes = $state<NodeInfo[]>([]);
  let loading = $state(true);
  let error = $state('');

  let editing = $state<Registry | 'new' | null>(null);
  let preset = $state<Preset>('ghcr');
  let name = $state('');
  let host = $state('');
  let pushUser = $state('');
  let pushToken = $state('');
  let pullUser = $state('');
  let pullToken = $state('');
  let saving = $state(false);
  let formError = $state('');

  let testNode = $state<Record<number, number>>({});
  let testingId = $state<number | null>(null);
  let testResults = $state<Record<number, { node: string; results: RegistryTestResult[]; error?: string }>>({});

  let confirmDeleteId = $state<number | null>(null);
  let deleting = $state(false);

  let existing = $derived(editing !== null && editing !== 'new' ? editing : null);
  let tokenHint = $derived(presets.find((p) => p.id === preset)!.tokenHint);

  $effect(() => {
    let active = true;
    Promise.all([api.listRegistries(), api.listNodes()])
      .then(([registryRes, nodeRes]) => {
        if (!active) return;
        registries = registryRes.registries;
        nodes = nodeRes.nodes ?? [];
      })
      .catch((err) => {
        if (active) error = err instanceof Error ? err.message : 'Failed to load registries';
      })
      .finally(() => {
        if (active) loading = false;
      });
    return () => {
      active = false;
    };
  });

  function choosePreset(id: Preset) {
    const previous = presets.find((p) => p.id === preset)!;
    const next = presets.find((p) => p.id === id)!;
    preset = id;
    host = next.host;
    if (name === '' || name === previous.label) name = id === 'custom' ? '' : next.label;
  }

  function openForm(r: Registry | null) {
    editing = r ?? 'new';
    formError = '';
    pushToken = '';
    pullToken = '';
    pushUser = r?.push_user ?? '';
    pullUser = r?.pull_user ?? '';
    if (r) {
      name = r.name;
      host = r.host;
      preset = presets.find((p) => p.host === r.host)?.id ?? 'custom';
    } else {
      name = '';
      choosePreset('ghcr');
    }
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    saving = true;
    formError = '';
    const payload = {
      name: name.trim(),
      host: host.trim(),
      push_user: pushUser.trim(),
      push_token: pushToken || undefined,
      pull_user: pullUser.trim(),
      pull_token: pullToken || undefined,
    };
    try {
      if (existing) {
        await api.updateRegistry(existing.id, payload);
        delete testResults[existing.id];
      } else {
        await api.createRegistry(payload);
      }
      registries = (await api.listRegistries()).registries;
      editing = null;
    } catch (err) {
      formError = err instanceof Error ? err.message : 'Failed to save registry';
    } finally {
      saving = false;
    }
  }

  async function handleTest(r: Registry) {
    const nodeId = testNode[r.id] ?? 1;
    const node = nodes.find((n) => n.id === nodeId)?.name ?? `node #${nodeId}`;
    testingId = r.id;
    delete testResults[r.id];
    try {
      const res = await api.testRegistry(r.id, nodeId);
      testResults[r.id] = { node, results: res.results };
    } catch (err) {
      testResults[r.id] = { node, results: [], error: err instanceof Error ? err.message : 'Test failed' };
    } finally {
      testingId = null;
    }
  }

  async function handleDelete(r: Registry) {
    deleting = true;
    error = '';
    try {
      await api.deleteRegistry(r.id);
      registries = registries.filter((x) => x.id !== r.id);
      if (existing?.id === r.id) editing = null;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete registry';
    } finally {
      deleting = false;
      confirmDeleteId = null;
    }
  }

  const inputCls =
    'w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none disabled:opacity-60';
  const buttonCls =
    'rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-50 transition-colors duration-150';
</script>

{#snippet form()}
  <form onsubmit={handleSubmit} autocomplete="off" class="p-5 space-y-5 bg-[var(--bg-page)]">
    {#if !existing}
      <fieldset class="space-y-1.5">
        <legend class="text-[13px] font-medium text-[var(--ink-primary)]">Type</legend>
        <div class="flex flex-wrap gap-x-5 gap-y-2">
          {#each presets as p (p.id)}
            <label class="inline-flex items-center gap-1.5 text-[14px] text-[var(--ink-primary)] cursor-pointer">
              <input type="radio" name="registry-preset" checked={preset === p.id} onchange={() => choosePreset(p.id)} />
              {p.label}
            </label>
          {/each}
        </div>
      </fieldset>
    {/if}

    <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
      <label class="block space-y-1.5">
        <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Name *</span>
        <input type="text" required bind:value={name} placeholder="Company registry" class={inputCls} />
      </label>
      <label class="block space-y-1.5">
        <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Host *</span>
        <input
          type="text"
          required
          bind:value={host}
          disabled={(existing?.project_count ?? 0) > 0}
          readonly={!existing && preset !== 'custom'}
          placeholder="registry.example.com"
          class="{inputCls} font-mono"
        />
      </label>
    </div>

    <p class="text-[13px] text-[var(--ink-secondary)]">{tokenHint}</p>

    <div class="grid grid-cols-1 sm:grid-cols-2 gap-x-4 gap-y-5">
      <fieldset class="space-y-3 min-w-0">
        <legend class="text-[14px] font-semibold text-[var(--ink-primary)]">Push login</legend>
        <p class="text-[13px] text-[var(--ink-secondary)]">For uploading images. Stays on this panel.</p>
        <input type="text" bind:value={pushUser} aria-label="Push username" placeholder="Username" class={inputCls} />
        <input
          type="password"
          autocomplete="new-password"
          bind:value={pushToken}
          aria-label="Push token"
          placeholder={existing?.has_push_token ? 'Leave empty to keep the token' : 'Token'}
          class={inputCls}
        />
      </fieldset>
      <fieldset class="space-y-3 min-w-0">
        <legend class="text-[14px] font-semibold text-[var(--ink-primary)]">Pull login</legend>
        <p class="text-[13px] text-[var(--ink-secondary)]">Sent to the servers you deploy to. Use a read-only token.</p>
        <input type="text" bind:value={pullUser} aria-label="Pull username" placeholder="Username" class={inputCls} />
        <input
          type="password"
          autocomplete="new-password"
          bind:value={pullToken}
          aria-label="Pull token"
          placeholder={existing?.has_pull_token ? 'Leave empty to keep the token' : 'Token'}
          class={inputCls}
        />
      </fieldset>
    </div>
    {#if existing}
      <p class="text-[13px] text-[var(--ink-secondary)]">Clear a username to remove that login.</p>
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
        {saving ? 'Saving...' : 'Save registry'}
      </button>
      <button type="button" onclick={() => (editing = null)} class={buttonCls}>Cancel</button>
    </div>
  </form>
{/snippet}

<div class="max-w-4xl space-y-5">
  <div class="flex flex-wrap items-end justify-between gap-4">
    <div class="space-y-1">
      <h1>Registries</h1>
      <p class="text-[14px] text-[var(--ink-secondary)]">Where your images are stored. Projects choose one of these in their settings.</p>
    </div>
    <button
      type="button"
      onclick={() => openForm(null)}
      class="rounded-md bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] transition-colors duration-150"
    >
      Add registry
    </button>
  </div>

  {#if error}
    <div role="alert" class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-2.5 text-[13px] text-[var(--status-err-fg)]">
      {error}
    </div>
  {/if}

  {#if editing === 'new'}
    <section aria-label="Add registry" class="rounded-lg border border-[var(--border)] overflow-hidden">
      {@render form()}
    </section>
  {/if}

  {#if loading}
    <div class="p-8 text-[14px] text-[var(--ink-secondary)]">Loading registries...</div>
  {:else if registries.length === 0 && editing === null && !error}
    <div class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-8 text-center text-[14px] text-[var(--ink-muted)]">
      No registries yet. Add GHCR, Docker Hub, or your own to use it in your projects.
    </div>
  {:else}
    <ul class="space-y-4">
      {#each registries as r (r.id)}
        {@const test = testResults[r.id]}
        <li class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
          <div class="p-5 space-y-4">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div class="min-w-0">
                <h2 class="break-words">{r.name}</h2>
                <p class="font-mono text-[13px] text-[var(--ink-secondary)] break-all">{r.host}</p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <button type="button" onclick={() => openForm(r)} aria-label="Edit {r.name}" class={buttonCls}>Edit</button>
                <button
                  type="button"
                  onclick={() => (confirmDeleteId = r.id)}
                  disabled={r.project_count > 0}
                  title={r.project_count > 0 ? 'Still used by projects' : undefined}
                  aria-label="Delete {r.name}"
                  class="rounded-lg border border-[var(--border)] px-3 py-1.5 text-[13px] font-medium text-[var(--status-err-fg)] hover:bg-[var(--status-err-bg)] disabled:opacity-45 disabled:cursor-not-allowed transition-colors duration-150"
                >
                  Delete
                </button>
              </div>
            </div>

            <dl class="grid grid-cols-1 sm:grid-cols-3 gap-x-6 gap-y-3 text-[13px]">
              <div class="min-w-0">
                <dt class="text-[var(--ink-muted)]">Push login</dt>
                <dd class="text-[var(--ink-primary)] break-all">{r.push_user || 'Not set'}</dd>
              </div>
              <div class="min-w-0">
                <dt class="text-[var(--ink-muted)]">Pull login</dt>
                <dd class="text-[var(--ink-primary)] break-all">{r.pull_user || 'Not set'}</dd>
              </div>
              <div>
                <dt class="text-[var(--ink-muted)]">Used by</dt>
                <dd class="text-[var(--ink-primary)]">{r.project_count} {r.project_count === 1 ? 'project' : 'projects'}</dd>
              </div>
            </dl>

            <div class="flex flex-wrap items-center gap-2">
              {#if nodes.length > 1 && r.has_pull_token}
                <label for="test-node-{r.id}" class="text-[13px] text-[var(--ink-secondary)]">Test from</label>
                <select
                  id="test-node-{r.id}"
                  value={String(testNode[r.id] ?? 1)}
                  onchange={(e) => (testNode[r.id] = Number(e.currentTarget.value))}
                  class="min-w-0 max-w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-2.5 py-1.5 text-[13px] text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
                >
                  {#each nodes as n (n.id)}
                    <option value={String(n.id)}>{n.name} ({n.status})</option>
                  {/each}
                </select>
              {/if}
              <button type="button" disabled={testingId !== null} onclick={() => void handleTest(r)} aria-label="Test login for {r.name}" class={buttonCls}>
                {testingId === r.id ? 'Testing...' : 'Test login'}
              </button>
            </div>

            {#if test}
              <ul role="status" class="space-y-1 text-[13px]">
                {#if test.error}
                  <li class="text-[var(--status-err-fg)] break-words">{test.error}</li>
                {/if}
                {#each test.results as result (result.login)}
                  <li class="break-words {result.ok ? 'text-[var(--status-ok-fg)]' : 'text-[var(--status-err-fg)]'}">
                    {result.login === 'push' ? 'Push' : 'Pull'} login from {test.node}: {result.ok ? 'accepted' : `failed. ${result.error}`}
                  </li>
                {/each}
              </ul>
            {/if}

            {#if confirmDeleteId === r.id}
              <div class="flex flex-wrap items-center gap-3 rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-3">
                <span class="text-[13px] text-[var(--status-err-fg)]">Delete {r.name} and its logins? Images in the registry stay.</span>
                <button
                  type="button"
                  disabled={deleting}
                  onclick={() => void handleDelete(r)}
                  class="rounded-lg bg-[var(--status-err-solid)] px-3 py-1.5 text-[13px] font-semibold text-white hover:bg-[var(--status-err-solid-hover)] disabled:opacity-50 transition-colors duration-150"
                >
                  {deleting ? 'Deleting...' : 'Yes, delete'}
                </button>
                <button type="button" onclick={() => (confirmDeleteId = null)} class={buttonCls}>Cancel</button>
              </div>
            {/if}
          </div>
          {#if existing?.id === r.id}
            <div class="border-t border-[var(--border)]">{@render form()}</div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<script lang="ts">
  import { api } from '../lib/api';
  import { tr, type MessageKey } from '../lib/i18n.svelte';
  import type { NodeInfo, Registry, RegistryTestResult } from '../lib/types';
  import { alert, btn, card, inputField, radio, selectField } from '../lib/ui';

  type Preset = 'ghcr' | 'dockerhub' | 'custom';

  const presets: { id: Preset; label: string; host: string; tokenHint: MessageKey }[] = [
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
  let tokenHint = $derived(tr(presets.find((p) => p.id === preset)!.tokenHint));

  $effect(() => {
    let active = true;
    Promise.all([api.listRegistries(), api.listNodes()])
      .then(([registryRes, nodeRes]) => {
        if (!active) return;
        registries = registryRes.registries;
        nodes = nodeRes.nodes ?? [];
      })
      .catch((err) => {
        if (active) error = err instanceof Error ? err.message : tr('Failed to load registries');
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
      formError = err instanceof Error ? err.message : tr('Failed to save registry');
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
      testResults[r.id] = { node, results: [], error: err instanceof Error ? err.message : tr('Test failed') };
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
      error = err instanceof Error ? err.message : tr('Failed to delete registry');
    } finally {
      deleting = false;
      confirmDeleteId = null;
    }
  }

  const inputCls = `${inputField} w-full`;
  const buttonCls = btn('secondary', 'sm');
</script>

{#snippet form()}
  <form onsubmit={handleSubmit} autocomplete="off" class="p-5 space-y-5 bg-neutral-secondary">
    {#if !existing}
      <fieldset class="space-y-1.5">
        <legend class="text-sm font-medium text-heading">{tr('Type')}</legend>
        <div class="flex flex-wrap gap-x-5 gap-y-2">
          {#each presets as p (p.id)}
            <label class="inline-flex items-center gap-1.5 text-sm text-heading cursor-pointer">
              <input type="radio" name="registry-preset" class={radio} checked={preset === p.id} onchange={() => choosePreset(p.id)} />
              {p.id === 'custom' ? tr('Custom') : p.label}
            </label>
          {/each}
        </div>
      </fieldset>
    {/if}

    <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
      <label class="block space-y-1.5">
        <span class="block text-sm font-medium text-heading">{tr('Name *')}</span>
        <input type="text" required bind:value={name} placeholder={tr('Company registry')} class={inputCls} />
      </label>
      <label class="block space-y-1.5">
        <span class="block text-sm font-medium text-heading">{tr('Host *')}</span>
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

    <p class="text-sm text-body">{tokenHint}</p>

    <div class="grid grid-cols-1 sm:grid-cols-2 gap-x-4 gap-y-5">
      <fieldset class="space-y-3 min-w-0">
        <legend class="text-sm font-semibold text-heading">{tr('Push login')}</legend>
        <p class="text-sm text-body">{tr('For uploading images. Stays on this panel.')}</p>
        <input type="text" bind:value={pushUser} aria-label={tr('Push username')} placeholder={tr('Username')} class={inputCls} />
        <input
          type="password"
          autocomplete="new-password"
          bind:value={pushToken}
          aria-label={tr('Push token')}
          placeholder={existing?.has_push_token ? tr('Leave empty to keep the token') : tr('Token')}
          class={inputCls}
        />
      </fieldset>
      <fieldset class="space-y-3 min-w-0">
        <legend class="text-sm font-semibold text-heading">{tr('Pull login')}</legend>
        <p class="text-sm text-body">{tr('Sent to the servers you deploy to. Use a read-only token.')}</p>
        <input type="text" bind:value={pullUser} aria-label={tr('Pull username')} placeholder={tr('Username')} class={inputCls} />
        <input
          type="password"
          autocomplete="new-password"
          bind:value={pullToken}
          aria-label={tr('Pull token')}
          placeholder={existing?.has_pull_token ? tr('Leave empty to keep the token') : tr('Token')}
          class={inputCls}
        />
      </fieldset>
    </div>
    {#if existing}
      <p class="text-sm text-body">{tr('Clear a username to remove that login.')}</p>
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
        {saving ? tr('Saving...') : tr('Save registry')}
      </button>
      <button type="button" onclick={() => (editing = null)} class={buttonCls}>{tr('Cancel')}</button>
    </div>
  </form>
{/snippet}

<div class="space-y-5">
  <div class="flex flex-wrap items-end justify-between gap-4">
    <div class="space-y-1">
      <h1>{tr('Registries')}</h1>
      <p class="text-sm text-body">{tr('Where your images are stored. Projects choose one of these in their settings.')}</p>
    </div>
    <button
      type="button"
      onclick={() => openForm(null)}
      class={btn('primary')}
    >
      {tr('Add registry')}
    </button>
  </div>

  {#if error}
    <div role="alert" class="{alert('danger')} px-4 py-2.5">
      {error}
    </div>
  {/if}

  {#if editing === 'new'}
    <section aria-label={tr('Add registry')} class="rounded-base border border-default overflow-hidden">
      {@render form()}
    </section>
  {/if}

  {#if loading}
    <div class="p-8 text-sm text-body">{tr('Loading registries...')}</div>
  {:else if registries.length === 0 && editing === null && !error}
    <div class="{card} p-8 text-center text-sm text-body-subtle">
      {tr('No registries yet. Add GHCR, Docker Hub, or your own to use it in your projects.')}
    </div>
  {:else}
    <ul class="grid items-start gap-4 xl:grid-cols-2">
      {#each registries as r (r.id)}
        {@const test = testResults[r.id]}
        <li class="{card} overflow-hidden">
          <div class="p-5 space-y-4">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div class="min-w-0">
                <h2 class="break-words">{r.name}</h2>
                <p class="font-mono text-sm text-body break-all">{r.host}</p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <button type="button" onclick={() => openForm(r)} aria-label={tr('Edit {name}', { name: r.name })} class={buttonCls}>{tr('Edit')}</button>
                <button
                  type="button"
                  onclick={() => (confirmDeleteId = r.id)}
                  disabled={r.project_count > 0}
                  title={r.project_count > 0 ? tr('Still used by projects') : undefined}
                  aria-label={tr('Delete {name}', { name: r.name })}
                  class={btn('danger-soft', 'sm')}
                >
                  {tr('Delete')}
                </button>
              </div>
            </div>

            <dl class="grid grid-cols-1 sm:grid-cols-3 gap-x-6 gap-y-3 text-sm">
              <div class="min-w-0">
                <dt class="text-body-subtle">{tr('Push login')}</dt>
                <dd class="text-heading break-all">{r.push_user || tr('Not set')}</dd>
              </div>
              <div class="min-w-0">
                <dt class="text-body-subtle">{tr('Pull login')}</dt>
                <dd class="text-heading break-all">{r.pull_user || tr('Not set')}</dd>
              </div>
              <div>
                <dt class="text-body-subtle">{tr('Used by')}</dt>
                <dd class="text-heading">{r.project_count === 1 ? tr('1 project') : tr('{count} projects', { count: r.project_count })}</dd>
              </div>
            </dl>

            <div class="flex flex-wrap items-center gap-2">
              {#if nodes.length > 1 && r.has_pull_token}
                <label for="test-node-{r.id}" class="text-sm text-body">{tr('Test from')}</label>
                <select
                  id="test-node-{r.id}"
                  value={String(testNode[r.id] ?? 1)}
                  onchange={(e) => (testNode[r.id] = Number(e.currentTarget.value))}
                  class="{selectField} min-w-0 max-w-full"
                >
                  {#each nodes as n (n.id)}
                    <option value={String(n.id)}>{n.name} ({n.status})</option>
                  {/each}
                </select>
              {/if}
              <button type="button" disabled={testingId !== null} onclick={() => void handleTest(r)} aria-label={tr('Test login for {name}', { name: r.name })} class={buttonCls}>
                {testingId === r.id ? tr('Testing...') : tr('Test login')}
              </button>
            </div>

            {#if test}
              <ul role="status" class="space-y-1 text-sm">
                {#if test.error}
                  <li class="text-fg-danger-strong break-words">{test.error}</li>
                {/if}
                {#each test.results as result (result.login)}
                  <li class="break-words {result.ok ? 'text-fg-success-strong' : 'text-fg-danger-strong'}">
                    {result.login === 'push' ? tr('Push login') : tr('Pull login')}, {test.node}: {result.ok ? tr('accepted') : `${tr('failed')}. ${result.error}`}
                  </li>
                {/each}
              </ul>
            {/if}

            {#if confirmDeleteId === r.id}
              <div class="{alert('danger')} flex flex-wrap items-center gap-3 px-4 py-3">
                <span class="text-sm text-fg-danger-strong">{tr('Delete {name} and its logins? Images in the registry stay.', { name: r.name })}</span>
                <button
                  type="button"
                  disabled={deleting}
                  onclick={() => void handleDelete(r)}
                  class={btn('danger', 'sm')}
                >
                  {deleting ? tr('Deleting...') : tr('Yes, delete')}
                </button>
                <button type="button" onclick={() => (confirmDeleteId = null)} class={buttonCls}>{tr('Cancel')}</button>
              </div>
            {/if}
          </div>
          {#if existing?.id === r.id}
            <div class="border-t border-default">{@render form()}</div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

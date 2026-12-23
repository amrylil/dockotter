<script lang="ts">
  import { api } from '../lib/api';
  import { parseDotEnvText, toDotEnvText } from '../lib/format';
  import { tr } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import type { EnvVarItem, Target } from '../lib/types';
  import { alert, btn, card, checkbox, inputField, selectField, tab } from '../lib/ui';

  interface Props {
    projectId: string;
  }

  let { projectId }: Props = $props();

  let vars = $state<EnvVarItem[]>([]);
  let mode = $state<'table' | 'raw'>('table');
  let rawText = $state('');
  let revealedRows = $state<Record<number, boolean>>({});
  let loading = $state(true);
  let saving = $state(false);
  let notice = $state('');
  let error = $state('');
  let loadFailed = $state(false);

  let targets = $state<Target[]>([]);
  let shared = $state<EnvVarItem[]>([]);

  // Empty means the values shared by every target.
  let targetId = $derived(router.queryParam('target'));
  let target = $derived(targets.find((t) => String(t.id) === targetId) ?? null);
  // A project with one target has nothing to choose, unless that target already has its own values.
  let showScope = $derived(targetId !== '' || targets.length > 1 || targets.some((t) => t.env_count > 0));
  let inherited = $derived(targetId ? shared.filter((s) => !vars.some((v) => v.key.trim() === s.key)) : []);

  $effect(() => {
    if (!projectId) return;
    const scope = targetId;
    let active = true;
    loading = true;
    loadFailed = false;
    error = '';
    notice = '';
    revealedRows = {};
    // Load revealed values so saving never overwrites secrets with masked placeholders.
    Promise.all([
      api.getProjectEnv(projectId, true),
      api.listTargets(projectId),
      scope ? api.getTargetEnv(scope, true) : null,
    ])
      .then(([sharedRes, targetRes, ownRes]) => {
        if (!active) return;
        targets = targetRes.targets;
        if (scope && !targets.some((t) => String(t.id) === scope)) {
          throw new Error(tr('This target does not belong to the project'));
        }
        shared = sharedRes.env_vars ?? [];
        const list = (ownRes ?? sharedRes).env_vars ?? [];
        vars = list;
        rawText = toDotEnvText(list);
      })
      .catch((err) => {
        if (!active) return;
        // Without the stored values, saving would replace them with an empty list.
        loadFailed = true;
        error = err instanceof Error ? err.message : tr('Failed to load environment variables');
      })
      .finally(() => {
        if (active) loading = false;
      });
    return () => {
      active = false;
    };
  });

  function overrideShared(item: EnvVarItem) {
    vars = [...vars, { key: item.key, value: item.value, is_secret: item.is_secret }];
  }

  function switchMode(next: 'table' | 'raw') {
    if (next === mode) return;
    if (next === 'raw') {
      rawText = toDotEnvText(vars);
    } else {
      const secretMap = new Map<string, boolean>();
      for (const item of vars) {
        if (item.key) secretMap.set(item.key, item.is_secret);
      }
      vars = parseDotEnvText(rawText, secretMap);
    }
    mode = next;
  }

  function addRow() {
    vars = [...vars, { key: '', value: '', is_secret: true }];
  }

  function removeRow(index: number) {
    vars = vars.filter((_, idx) => idx !== index);
  }

  function toggleReveal(index: number) {
    revealedRows = { ...revealedRows, [index]: !revealedRows[index] };
  }

  async function handleSave() {
    if (!projectId) return;
    saving = true;
    error = '';
    notice = '';

    let payloadVars = vars;
    if (mode === 'raw') {
      const secretMap = new Map<string, boolean>();
      for (const item of vars) {
        if (item.key) secretMap.set(item.key, item.is_secret);
      }
      payloadVars = parseDotEnvText(rawText, secretMap);
      vars = payloadVars;
    } else {
      payloadVars = vars.filter((v) => v.key.trim() !== '' || v.value !== '');
      vars = payloadVars;
      rawText = toDotEnvText(payloadVars);
    }

    try {
      const res = targetId ? await api.putTargetEnv(targetId, payloadVars) : await api.putProjectEnv(projectId, payloadVars);
      notice = tr('Saved {count} encrypted environment variable(s). Changes apply on next deploy.', { count: res.count });
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to save environment variables');
    } finally {
      saving = false;
    }
  }
</script>

{#if loading}
  <div class="p-8 text-sm text-body">{tr('Loading encrypted env vault...')}</div>
{:else}
  <div class="space-y-5">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div class="space-y-1">
        <h1>{tr('Environment vault')}</h1>
        <p class="text-sm text-body">
          {tr('Stored encrypted with AES-256-GCM and written atomically to')} <code class="font-mono text-sm text-heading">.env</code> {tr('before Compose runs.')}
        </p>
      </div>

      <button
        type="button"
        disabled={saving || loadFailed}
        onclick={handleSave}
        class={btn('primary')}
      >
        {saving ? tr('Saving...') : tr('Save variables')}
      </button>
    </div>

    {#if showScope}
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <label for="env-scope" class="text-sm font-medium text-heading">{tr('Values for')}</label>
        <select
          id="env-scope"
          value={targetId}
          onchange={(e) => router.setQuery({ target: e.currentTarget.value })}
          class="{selectField} min-w-0 max-w-full"
        >
          <option value="">{tr('All targets (shared)')}</option>
          {#each targets as t (t.id)}
            <option value={String(t.id)}>{tr('{name} only', { name: t.name })}</option>
          {/each}
        </select>
        {#if target}
          <span class="text-sm text-body">{tr('These values replace the shared ones on this target.')}</span>
        {/if}
      </div>
    {/if}

    <div class="border-b border-default flex items-center gap-6" role="tablist" aria-label={tr('Env editor mode')}>
      <button
        type="button"
        role="tab"
        aria-selected={mode === 'table'}
        onclick={() => switchMode('table')}
        class={tab(mode === 'table')}
      >
        {tr('Key-value table')}
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={mode === 'raw'}
        onclick={() => switchMode('raw')}
        class={tab(mode === 'raw')}
      >
        {tr('Bulk .env')}
      </button>
    </div>

    {#if notice}
      <div class="{alert('success')} px-4 py-2.5">
        {notice}
      </div>
    {/if}
    {#if error}
      <div class="{alert('danger')} px-4 py-2.5">
        {error}
      </div>
    {/if}

    {#if mode === 'table'}
      <section class="{card} overflow-hidden">
        <div class="divide-y divide-default">
          {#if vars.length === 0}
            <div class="p-8 text-center text-sm text-body-subtle">
              {targetId
                ? tr('This target uses the shared values as they are. Add a row to give it its own.')
                : tr('No environment variables configured. Add a row or switch to Bulk .env to paste directly.')}
            </div>
          {:else}
            {#each vars as item, idx (idx)}
              {@const isMasked = item.is_secret && !revealedRows[idx]}
              <div class="grid grid-cols-1 sm:grid-cols-12 gap-3 p-3.5 items-center">
                <div class="sm:col-span-4">
                  <input
                    type="text"
                    bind:value={item.key}
                    placeholder="APP_KEY"
                    class="{inputField} w-full font-mono"
                  />
                </div>
                <div class="sm:col-span-5 flex items-center gap-2">
                  <input
                    type={isMasked ? 'password' : 'text'}
                    bind:value={item.value}
                    placeholder="value"
                    class="{inputField} w-full font-mono"
                  />
                  {#if item.is_secret}
                    <button
                      type="button"
                      onclick={() => toggleReveal(idx)}
                      class="{btn('secondary', 'sm')} shrink-0"
                    >
                      {isMasked ? tr('Show') : tr('Hide')}
                    </button>
                  {/if}
                </div>
                <div class="sm:col-span-3 flex items-center justify-between sm:justify-end gap-3">
                  <label class="inline-flex items-center gap-1.5 text-sm text-body cursor-pointer">
                    <input type="checkbox" class={checkbox} bind:checked={item.is_secret} />
                    {tr('Secret')}
                  </label>
                  <button
                    type="button"
                    onclick={() => removeRow(idx)}
                    class={btn('danger-soft', 'xs')}
                  >
                    {tr('Remove')}
                  </button>
                </div>
              </div>
            {/each}
          {/if}
        </div>
        <div class="px-4 py-3 border-t border-default bg-neutral-secondary">
          <button
            type="button"
            onclick={addRow}
            class={btn('secondary', 'sm')}
          >
            {tr('Add variable')}
          </button>
        </div>
      </section>

      {#if inherited.length > 0}
        <section class="{card} overflow-hidden">
          <h2 class="px-4 py-3 border-b border-default">{tr('From the shared values')}</h2>
          <ul class="divide-y divide-default">
            {#each inherited as item (item.key)}
              <li class="flex items-center justify-between gap-3 px-4 py-2">
                <span class="min-w-0 truncate font-mono text-sm text-heading">{item.key}</span>
                <button
                  type="button"
                  aria-label={tr('Override {key}', { key: item.key })}
                  onclick={() => overrideShared(item)}
                  class="{btn('secondary', 'xs')} shrink-0"
                >
                  {tr('Override')}
                </button>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
    {:else}
      <section class="{card} p-4 space-y-3">
        <p class="text-sm text-body">
          {tr('Paste standard')} <code class="font-mono text-heading">KEY=VALUE</code> {tr('lines. Comments and quoted values are parsed automatically.')}
        </p>
        <textarea
          bind:value={rawText}
          rows={16}
          spellcheck={false}
          placeholder={'APP_ENV=production\nDB_PASSWORD="super-secret"'}
          class="w-full rounded-base border border-default bg-terminal p-3.5 font-mono text-sm text-[#e2e8f0] placeholder-[#64748b] focus:border-brand focus:outline-none"
        ></textarea>
      </section>
    {/if}
  </div>
{/if}

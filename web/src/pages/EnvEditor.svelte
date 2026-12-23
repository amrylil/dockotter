<script lang="ts">
  import { api } from '../lib/api';
  import { parseDotEnvText, toDotEnvText } from '../lib/format';
  import { router } from '../lib/router.svelte';
  import type { EnvVarItem, Target } from '../lib/types';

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
          throw new Error('This target does not belong to the project');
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
        error = err instanceof Error ? err.message : 'Failed to load environment variables';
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
      notice = `Saved ${res.count} encrypted environment variable(s). Changes apply on next deploy.`;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to save environment variables';
    } finally {
      saving = false;
    }
  }
</script>

{#if loading}
  <div class="p-8 text-[14px] text-[var(--ink-secondary)]">Loading encrypted env vault...</div>
{:else}
  <div class="max-w-4xl space-y-5">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div class="space-y-1">
        <h1>Environment vault</h1>
        <p class="text-[14px] text-[var(--ink-secondary)]">
          Stored encrypted with AES-256-GCM and written atomically to <code class="font-mono text-[13px] text-[var(--ink-primary)]">.env</code> before Compose runs.
        </p>
      </div>

      <button
        type="button"
        disabled={saving || loadFailed}
        onclick={handleSave}
        class="rounded-md bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
      >
        {saving ? 'Saving...' : 'Save variables'}
      </button>
    </div>

    {#if showScope}
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <label for="env-scope" class="text-[13px] font-medium text-[var(--ink-primary)]">Values for</label>
        <select
          id="env-scope"
          value={targetId}
          onchange={(e) => router.setQuery({ target: e.currentTarget.value })}
          class="min-w-0 max-w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 text-[14px] text-[var(--ink-primary)] focus:border-[var(--accent)] focus:outline-none"
        >
          <option value="">All targets (shared)</option>
          {#each targets as t (t.id)}
            <option value={String(t.id)}>{t.name} only</option>
          {/each}
        </select>
        {#if target}
          <span class="text-[13px] text-[var(--ink-secondary)]">These values replace the shared ones on this target.</span>
        {/if}
      </div>
    {/if}

    <div class="border-b border-[var(--border)] flex items-center gap-6" role="tablist" aria-label="Env editor mode">
      <button
        type="button"
        role="tab"
        aria-selected={mode === 'table'}
        onclick={() => switchMode('table')}
        class="-mb-px border-b-2 py-2.5 text-[14px] transition-colors duration-150 {mode === 'table'
          ? 'border-[var(--accent)] font-semibold text-[var(--accent)]'
          : 'border-transparent font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
      >
        Key-value table
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={mode === 'raw'}
        onclick={() => switchMode('raw')}
        class="-mb-px border-b-2 py-2.5 text-[14px] transition-colors duration-150 {mode === 'raw'
          ? 'border-[var(--accent)] font-semibold text-[var(--accent)]'
          : 'border-transparent font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
      >
        Bulk .env
      </button>
    </div>

    {#if notice}
      <div class="rounded-lg border border-[var(--status-ok-border)] bg-[var(--status-ok-bg)] px-4 py-2.5 text-[13px] text-[var(--status-ok-fg)]">
        {notice}
      </div>
    {/if}
    {#if error}
      <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-2.5 text-[13px] text-[var(--status-err-fg)]">
        {error}
      </div>
    {/if}

    {#if mode === 'table'}
      <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
        <div class="divide-y divide-[var(--border)]">
          {#if vars.length === 0}
            <div class="p-8 text-center text-[14px] text-[var(--ink-muted)]">
              {targetId
                ? 'This target uses the shared values as they are. Add a row to give it its own.'
                : 'No environment variables configured. Add a row or switch to Bulk .env to paste directly.'}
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
                    class="w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 font-mono text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                </div>
                <div class="sm:col-span-5 flex items-center gap-2">
                  <input
                    type={isMasked ? 'password' : 'text'}
                    bind:value={item.value}
                    placeholder="value"
                    class="w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-1.5 font-mono text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
                  />
                  {#if item.is_secret}
                    <button
                      type="button"
                      onclick={() => toggleReveal(idx)}
                      class="shrink-0 rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[13px] font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
                    >
                      {isMasked ? 'Show' : 'Hide'}
                    </button>
                  {/if}
                </div>
                <div class="sm:col-span-3 flex items-center justify-between sm:justify-end gap-3">
                  <label class="inline-flex items-center gap-1.5 text-[13px] text-[var(--ink-secondary)] cursor-pointer">
                    <input type="checkbox" bind:checked={item.is_secret} />
                    Secret
                  </label>
                  <button
                    type="button"
                    onclick={() => removeRow(idx)}
                    class="rounded-lg border border-[var(--border)] px-2.5 py-1 text-[13px] font-medium text-[var(--status-err-fg)] hover:bg-[var(--status-err-bg)] transition-colors duration-150"
                  >
                    Remove
                  </button>
                </div>
              </div>
            {/each}
          {/if}
        </div>
        <div class="px-4 py-3 border-t border-[var(--border)] bg-[var(--bg-page)]">
          <button
            type="button"
            onclick={addRow}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
          >
            Add variable
          </button>
        </div>
      </section>

      {#if inherited.length > 0}
        <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
          <h2 class="px-4 py-3 border-b border-[var(--border)]">From the shared values</h2>
          <ul class="divide-y divide-[var(--border)]">
            {#each inherited as item (item.key)}
              <li class="flex items-center justify-between gap-3 px-4 py-2">
                <span class="min-w-0 truncate font-mono text-[13px] text-[var(--ink-primary)]">{item.key}</span>
                <button
                  type="button"
                  aria-label="Override {item.key}"
                  onclick={() => overrideShared(item)}
                  class="shrink-0 rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-1 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
                >
                  Override
                </button>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
    {:else}
      <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-4 space-y-3">
        <p class="text-[13px] text-[var(--ink-secondary)]">
          Paste standard <code class="font-mono text-[var(--ink-primary)]">KEY=VALUE</code> lines. Comments and quoted values are parsed automatically.
        </p>
        <textarea
          bind:value={rawText}
          rows={16}
          spellcheck={false}
          placeholder={'APP_ENV=production\nDB_PASSWORD="super-secret"'}
          class="w-full rounded-lg border border-[var(--border)] bg-[var(--bg-terminal)] p-3.5 font-mono text-[13px] text-[#e2e8f0] placeholder-[#64748b] focus:border-[var(--accent)] focus:outline-none"
        ></textarea>
      </section>
    {/if}
  </div>
{/if}

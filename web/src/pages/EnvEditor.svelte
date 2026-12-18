<script lang="ts">
  import { api } from '../lib/api';
  import { parseDotEnvText, toDotEnvText } from '../lib/format';
  import type { EnvVarItem } from '../lib/types';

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

  $effect(() => {
    if (!projectId) return;
    loading = true;
    error = '';
    notice = '';
    // Load revealed values so saving never overwrites secrets with masked placeholders.
    api
      .getProjectEnv(projectId, true)
      .then((res) => {
        const list = res.env_vars ?? [];
        vars = list;
        rawText = toDotEnvText(list);
      })
      .catch((err) => {
        error = err instanceof Error ? err.message : 'Failed to load environment variables';
      })
      .finally(() => {
        loading = false;
      });
  });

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
      const res = await api.putProjectEnv(projectId, payloadVars);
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
        disabled={saving}
        onclick={handleSave}
        class="rounded-md bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
      >
        {saving ? 'Saving...' : 'Save variables'}
      </button>
    </div>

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
              No environment variables configured. Add a row or switch to Bulk .env to paste directly.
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

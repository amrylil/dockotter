<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import { tr } from '../lib/i18n.svelte';
  import type { DirEntry } from '../lib/types';
  import { alert, btn, card, checkbox, inputField, iconBtn } from '../lib/ui';

  interface Props {
    initialPath?: string;
    onClose: () => void;
    onSelect: (path: string, composeFile?: string) => void;
  }

  let { initialPath = '', onClose, onSelect }: Props = $props();

  let baseDir = $state('');
  let currentPath = $state('');
  let parentPath = $state('');
  let dirExists = $state(true);
  let currentComposeFile = $state('');
  let entries = $state<DirEntry[]>([]);

  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let filter = $state('');
  let showHidden = $state(false);

  let showNewFolder = $state(false);
  let newFolderName = $state('');
  let creatingFolder = $state(false);
  let newFolderError = $state('');
  let newFolderInput: HTMLInputElement | undefined = $state();

  let breadcrumbs = $derived.by(() => {
    if (!baseDir || !currentPath) return [];
    const normBase = baseDir.replace(/\/+$/, '') || '/';
    const normCur = currentPath.replace(/\/+$/, '') || '/';
    const crumbs: { label: string; path: string }[] = [{ label: normBase, path: normBase }];
    if (normCur === normBase) return crumbs;
    const prefix = normBase === '/' ? '/' : normBase + '/';
    if (!normCur.startsWith(prefix)) return crumbs;
    const rest = normCur.slice(prefix.length).split('/').filter(Boolean);
    let acc = normBase === '/' ? '' : normBase;
    for (const part of rest) {
      acc = acc + '/' + part;
      crumbs.push({ label: part, path: acc });
    }
    return crumbs;
  });

  let filteredEntries = $derived.by(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return entries;
    return entries.filter((e) => e.name.toLowerCase().includes(q));
  });

  async function loadDir(targetPath?: string, fallbackToBase = false) {
    loading = true;
    error = '';
    if (!fallbackToBase) {
      notice = '';
    }
    try {
      const res = await api.listDirs(targetPath, showHidden);
      baseDir = res.base_dir;
      currentPath = res.current_path;
      parentPath = res.parent_path ?? '';
      dirExists = res.exists;
      currentComposeFile = res.compose_file ?? '';
      entries = res.entries ?? [];
      filter = '';
    } catch (err) {
      if (fallbackToBase && err instanceof ApiError && (err.status === 404 || err.status === 400)) {
        notice = tr('Folder "{path}" does not exist yet. Showing base directory.', { path: targetPath ?? '' });
        await loadDir(undefined, false);
        return;
      }
      error = err instanceof Error ? err.message : tr('Failed to load directory');
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const cleaned = initialPath.trim().replace(/\/+$/, '');
    loadDir(cleaned || undefined, Boolean(cleaned));
  });

  function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      if (showNewFolder) {
        showNewFolder = false;
        newFolderError = '';
        return;
      }
      onClose();
    }
  }

  function handleToggleHidden() {
    showHidden = !showHidden;
    loadDir(currentPath || undefined, false);
  }

  function openNewFolderForm() {
    showNewFolder = true;
    newFolderError = '';
    newFolderName = '';
    queueMicrotask(() => newFolderInput?.focus());
  }

  async function handleCreateFolder(e: SubmitEvent) {
    e.preventDefault();
    const name = newFolderName.trim();
    if (!name) {
      newFolderError = tr('Folder name is required.');
      return;
    }
    creatingFolder = true;
    newFolderError = '';
    try {
      const created = await api.createDir(currentPath || baseDir, name);
      showNewFolder = false;
      newFolderName = '';
      await loadDir(created.path, false);
    } catch (err) {
      newFolderError = err instanceof Error ? err.message : tr('Failed to create folder');
    } finally {
      creatingFolder = false;
    }
  }

  function handleConfirm() {
    if (!currentPath) return;
    onSelect(currentPath, currentComposeFile || undefined);
  }
</script>

<svelte:window onkeydown={handleKeydown} />

<div
  class="fixed inset-0 z-50 flex items-center justify-center bg-dark-backdrop/70 p-4"
  role="dialog"
  aria-modal="true"
  aria-labelledby="dir-picker-title"
>
  <button
    type="button"
    aria-label={tr('Close directory picker')}
    onclick={onClose}
    class="fixed inset-0 cursor-default bg-transparent"
    tabindex="-1"
  ></button>

  <div class="{card} relative z-10 flex w-full max-w-2xl max-h-[82vh] flex-col overflow-hidden">
    <!-- Header -->
    <div class="flex items-center justify-between px-5 py-4 border-b border-default">
      <div>
        <h2 id="dir-picker-title">{tr('Select work directory')}</h2>
        <p class="text-sm text-body mt-0.5">
          {tr('Allowed base:')} <span class="font-mono text-heading">{baseDir || 'loading...'}</span>
        </p>
      </div>
      <button
        type="button"
        onclick={onClose}
        aria-label={tr('Close modal')}
        class={iconBtn}
      >
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
          <path d="M18 6 6 18M6 6l12 12" />
        </svg>
      </button>
    </div>

    <!-- Breadcrumb & toolbar -->
    <div class="border-b border-default bg-neutral-secondary px-5 py-3 space-y-2.5">
      <div class="flex items-center gap-2 min-w-0">
        <button
          type="button"
          disabled={!parentPath || loading}
          onclick={() => parentPath && loadDir(parentPath)}
          title={tr('Go to parent folder')}
          aria-label={tr('Go to parent folder')}
          class="{iconBtn} shrink-0"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="m15 18-6-6 6-6" />
          </svg>
        </button>

        <nav
          aria-label={tr('Breadcrumb')}
          class="{card} flex items-center gap-1 min-w-0 overflow-x-auto px-2.5 py-1.5 text-sm font-mono flex-1"
        >
          {#each breadcrumbs as crumb, idx (crumb.path)}
            {#if idx > 0}
              <span class="text-body-subtle shrink-0">/</span>
            {/if}
            <button
              type="button"
              onclick={() => loadDir(crumb.path)}
              class="shrink-0 rounded px-1 py-0.5 {idx === breadcrumbs.length - 1
                ? 'font-semibold text-heading'
                : 'text-fg-brand hover:bg-brand-softer'}"
            >
              {crumb.label}
            </button>
          {/each}
        </nav>

        <button
          type="button"
          disabled={loading}
          onclick={() => loadDir(currentPath || undefined)}
          title={tr('Refresh')}
          aria-label={tr('Refresh folder list')}
          class="{iconBtn} shrink-0"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 12a9 9 0 1 1-2.64-6.36" />
            <path d="M21 3v6h-6" />
          </svg>
        </button>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2">
        <input
          type="text"
          bind:value={filter}
          placeholder={tr('Filter folders...')}
          class="{inputField} min-w-[180px] flex-1"
        />

        <div class="flex items-center gap-2">
          <label class="inline-flex items-center gap-1.5 text-sm text-body cursor-pointer select-none">
            <input
              type="checkbox"
              checked={showHidden}
              onchange={handleToggleHidden}
              class={checkbox}
            />
            {tr('Show hidden')}
          </label>

          <button
            type="button"
            onclick={openNewFolderForm}
            disabled={loading}
            class="{btn('secondary', 'sm')} gap-1.5"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 5v14M5 12h14" />
            </svg>
            {tr('New folder')}
          </button>
        </div>
      </div>

      {#if showNewFolder}
        <form onsubmit={handleCreateFolder} class="{card} p-3 space-y-2">
          <div class="flex items-center gap-2">
            <input
              bind:this={newFolderInput}
              type="text"
              bind:value={newFolderName}
              placeholder="my-project"
              disabled={creatingFolder}
              class="{inputField} min-w-0 flex-1 font-mono"
            />
            <button
              type="submit"
              disabled={creatingFolder}
              class="{btn('primary', 'sm')} shrink-0"
            >
              {creatingFolder ? tr('Creating...') : tr('Create')}
            </button>
            <button
              type="button"
              disabled={creatingFolder}
              onclick={() => {
                showNewFolder = false;
                newFolderError = '';
              }}
              class="{btn('secondary', 'sm')} shrink-0"
            >
              {tr('Cancel')}
            </button>
          </div>
          {#if newFolderError}
            <p class="text-sm text-fg-danger-strong">{newFolderError}</p>
          {/if}
        </form>
      {/if}
    </div>

    <!-- Directory list -->
    <div class="flex-1 overflow-y-auto min-h-[240px]">
      {#if notice}
        <div class="{alert('warning')} mx-5 mt-3 px-3 py-2">
          {notice}
        </div>
      {/if}

      {#if error}
        <div class="{alert('danger')} m-5 px-3.5 py-2.5">
          {error}
        </div>
      {:else if loading}
        <div class="flex items-center justify-center py-14 text-sm text-body">
          {tr('Loading folders...')}
        </div>
      {:else if filteredEntries.length === 0}
        <div class="flex flex-col items-center justify-center gap-1.5 py-14 px-6 text-center">
          <div class="text-sm font-medium text-heading">
            {#if !dirExists}
              {tr('Base directory does not exist yet')}
            {:else if filter.trim()}
              {tr('No folders match "{filter}"', { filter: filter.trim() })}
            {:else}
              {tr('No subfolders here')}
            {/if}
          </div>
          <p class="text-sm text-body">
            {#if !dirExists}
              {tr('Click "New folder" to create it automatically, or select this path anyway.')}
            {:else if filter.trim()}
              {tr('Clear the filter to see all subfolders.')}
            {:else}
              {tr('You can select this directory or create a new subfolder above.')}
            {/if}
          </p>
        </div>
      {:else}
        <ul class="divide-y divide-default">
          {#each filteredEntries as entry (entry.path)}
            <li>
              <button
                type="button"
                onclick={() => loadDir(entry.path)}
                class="flex w-full items-center justify-between gap-3 px-5 py-2.5 text-left hover:bg-neutral-tertiary"
              >
                <span class="flex items-center gap-2.5 min-w-0">
                  <svg
                    width="18"
                    height="18"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.7"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    class="shrink-0 text-fg-brand"
                  >
                    <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
                  </svg>
                  <span class="font-mono text-sm font-medium text-heading truncate">
                    {entry.name}
                  </span>
                </span>

                <span class="flex items-center gap-2 shrink-0">
                  {#if entry.has_compose}
                    <span class="rounded border border-success-subtle bg-success-soft px-2 py-0.5 font-mono text-sm text-fg-success-strong">
                      {entry.compose_file}
                    </span>
                  {/if}
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" class="text-body-subtle">
                    <path d="m9 18 6-6-6-6" />
                  </svg>
                </span>
              </button>
            </li>
          {/each}
        </ul>
      {/if}
    </div>

    <!-- Footer -->
    <div class="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 border-t border-default bg-neutral-secondary">
      <div class="min-w-0 flex-1 space-y-0.5">
        <div class="flex items-center gap-2 min-w-0">
          <span class="text-sm text-body shrink-0">{tr('Selected:')}</span>
          <span class="font-mono text-sm font-medium text-heading truncate">
            {currentPath || '-'}
          </span>
        </div>
        {#if currentComposeFile}
          <div class="text-sm text-fg-success-strong">
            {tr('Detected')} <span class="font-mono">{currentComposeFile}</span> {tr('(auto-fills Compose file)')}
          </div>
        {/if}
      </div>

      <div class="flex items-center gap-2 shrink-0">
        <button
          type="button"
          onclick={onClose}
          class={btn('secondary')}
        >
          {tr('Cancel')}
        </button>
        <button
          type="button"
          disabled={!currentPath || loading}
          onclick={handleConfirm}
          class={btn('primary')}
        >
          {tr('Select this folder')}
        </button>
      </div>
    </div>
  </div>
</div>

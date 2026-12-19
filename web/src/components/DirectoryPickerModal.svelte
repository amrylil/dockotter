<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import type { DirEntry } from '../lib/types';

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
        notice = `Folder "${targetPath}" does not exist yet. Showing base directory.`;
        await loadDir(undefined, false);
        return;
      }
      error = err instanceof Error ? err.message : 'Failed to load directory';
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
      newFolderError = 'Folder name is required.';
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
      newFolderError = err instanceof Error ? err.message : 'Failed to create folder';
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
  class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
  role="dialog"
  aria-modal="true"
  aria-labelledby="dir-picker-title"
>
  <button
    type="button"
    aria-label="Close directory picker"
    onclick={onClose}
    class="fixed inset-0 cursor-default bg-transparent"
    tabindex="-1"
  ></button>

  <div class="relative z-10 flex w-full max-w-2xl max-h-[82vh] flex-col rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] shadow-xl overflow-hidden">
    <!-- Header -->
    <div class="flex items-center justify-between px-5 py-4 border-b border-[var(--border)]">
      <div>
        <h2 id="dir-picker-title">Select work directory</h2>
        <p class="text-[13px] text-[var(--ink-secondary)] mt-0.5">
          Allowed base: <span class="font-mono text-[var(--ink-primary)]">{baseDir || 'loading...'}</span>
        </p>
      </div>
      <button
        type="button"
        onclick={onClose}
        aria-label="Close modal"
        class="rounded-md p-1.5 text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
      >
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
          <path d="M18 6 6 18M6 6l12 12" />
        </svg>
      </button>
    </div>

    <!-- Breadcrumb & toolbar -->
    <div class="border-b border-[var(--border)] bg-[var(--bg-page)] px-5 py-3 space-y-2.5">
      <div class="flex items-center gap-2 min-w-0">
        <button
          type="button"
          disabled={!parentPath || loading}
          onclick={() => parentPath && loadDir(parentPath)}
          title="Go to parent folder"
          aria-label="Go to parent folder"
          class="shrink-0 inline-flex items-center justify-center rounded-md border border-[var(--border)] bg-[var(--bg-surface)] p-1.5 text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-40 transition-colors duration-150"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="m15 18-6-6 6-6" />
          </svg>
        </button>

        <nav
          aria-label="Breadcrumb"
          class="flex items-center gap-1 min-w-0 overflow-x-auto rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[13px] font-mono flex-1"
        >
          {#each breadcrumbs as crumb, idx (crumb.path)}
            {#if idx > 0}
              <span class="text-[var(--ink-muted)] shrink-0">/</span>
            {/if}
            <button
              type="button"
              onclick={() => loadDir(crumb.path)}
              class="shrink-0 rounded px-1 py-0.5 transition-colors duration-150 {idx === breadcrumbs.length - 1
                ? 'font-semibold text-[var(--ink-primary)]'
                : 'text-[var(--accent)] hover:bg-[var(--accent-tint)]'}"
            >
              {crumb.label}
            </button>
          {/each}
        </nav>

        <button
          type="button"
          disabled={loading}
          onclick={() => loadDir(currentPath || undefined)}
          title="Refresh"
          aria-label="Refresh folder list"
          class="shrink-0 inline-flex items-center justify-center rounded-md border border-[var(--border)] bg-[var(--bg-surface)] p-1.5 text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] disabled:opacity-40 transition-colors duration-150"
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
          placeholder="Filter folders..."
          class="min-w-[180px] flex-1 rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:outline-none"
        />

        <div class="flex items-center gap-2">
          <label class="inline-flex items-center gap-1.5 text-[13px] text-[var(--ink-secondary)] cursor-pointer select-none">
            <input
              type="checkbox"
              checked={showHidden}
              onchange={handleToggleHidden}
              class="rounded border-[var(--border)]"
            />
            Show hidden
          </label>

          <button
            type="button"
            onclick={openNewFolderForm}
            disabled={loading}
            class="inline-flex items-center gap-1.5 rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-40 transition-colors duration-150"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 5v14M5 12h14" />
            </svg>
            New folder
          </button>
        </div>
      </div>

      {#if showNewFolder}
        <form onsubmit={handleCreateFolder} class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] p-3 space-y-2">
          <div class="flex items-center gap-2">
            <input
              bind:this={newFolderInput}
              type="text"
              bind:value={newFolderName}
              placeholder="my-project"
              disabled={creatingFolder}
              class="min-w-0 flex-1 rounded-md border border-[var(--border)] bg-[var(--bg-page)] px-2.5 py-1.5 text-[13px] font-mono text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:outline-none"
            />
            <button
              type="submit"
              disabled={creatingFolder}
              class="shrink-0 rounded-md bg-[var(--accent-solid)] px-3 py-1.5 text-[13px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-45 transition-colors duration-150"
            >
              {creatingFolder ? 'Creating...' : 'Create'}
            </button>
            <button
              type="button"
              disabled={creatingFolder}
              onclick={() => {
                showNewFolder = false;
                newFolderError = '';
              }}
              class="shrink-0 rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[13px] text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
            >
              Cancel
            </button>
          </div>
          {#if newFolderError}
            <p class="text-[13px] text-[var(--status-err-fg)]">{newFolderError}</p>
          {/if}
        </form>
      {/if}
    </div>

    <!-- Directory list -->
    <div class="flex-1 overflow-y-auto min-h-[240px]">
      {#if notice}
        <div class="mx-5 mt-3 rounded-md border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-3 py-2 text-[13px] text-[var(--status-warn-fg)]">
          {notice}
        </div>
      {/if}

      {#if error}
        <div class="m-5 rounded-md border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-3.5 py-2.5 text-[13px] text-[var(--status-err-fg)]">
          {error}
        </div>
      {:else if loading}
        <div class="flex items-center justify-center py-14 text-[13px] text-[var(--ink-secondary)]">
          Loading folders...
        </div>
      {:else if filteredEntries.length === 0}
        <div class="flex flex-col items-center justify-center gap-1.5 py-14 px-6 text-center">
          <div class="text-[14px] font-medium text-[var(--ink-primary)]">
            {#if !dirExists}
              Base directory does not exist yet
            {:else if filter.trim()}
              No folders match "{filter.trim()}"
            {:else}
              No subfolders here
            {/if}
          </div>
          <p class="text-[13px] text-[var(--ink-secondary)]">
            {#if !dirExists}
              Click "New folder" to create it automatically, or select this path anyway.
            {:else if filter.trim()}
              Clear the filter to see all subfolders.
            {:else}
              You can select this directory or create a new subfolder above.
            {/if}
          </p>
        </div>
      {:else}
        <ul class="divide-y divide-[var(--border)]">
          {#each filteredEntries as entry (entry.path)}
            <li>
              <button
                type="button"
                onclick={() => loadDir(entry.path)}
                class="flex w-full items-center justify-between gap-3 px-5 py-2.5 text-left hover:bg-[var(--bg-subtle)] transition-colors duration-150"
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
                    class="shrink-0 text-[var(--accent)]"
                  >
                    <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
                  </svg>
                  <span class="font-mono text-[13px] font-medium text-[var(--ink-primary)] truncate">
                    {entry.name}
                  </span>
                </span>

                <span class="flex items-center gap-2 shrink-0">
                  {#if entry.has_compose}
                    <span class="rounded border border-[var(--status-ok-border)] bg-[var(--status-ok-bg)] px-2 py-0.5 font-mono text-[13px] text-[var(--status-ok-fg)]">
                      {entry.compose_file}
                    </span>
                  {/if}
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" class="text-[var(--ink-muted)]">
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
    <div class="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 border-t border-[var(--border)] bg-[var(--bg-page)]">
      <div class="min-w-0 flex-1 space-y-0.5">
        <div class="flex items-center gap-2 min-w-0">
          <span class="text-[13px] text-[var(--ink-secondary)] shrink-0">Selected:</span>
          <span class="font-mono text-[13px] font-medium text-[var(--ink-primary)] truncate">
            {currentPath || '-'}
          </span>
        </div>
        {#if currentComposeFile}
          <div class="text-[13px] text-[var(--status-ok-fg)]">
            Detected <span class="font-mono">{currentComposeFile}</span> (auto-fills Compose file)
          </div>
        {/if}
      </div>

      <div class="flex items-center gap-2 shrink-0">
        <button
          type="button"
          onclick={onClose}
          class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
        >
          Cancel
        </button>
        <button
          type="button"
          disabled={!currentPath || loading}
          onclick={handleConfirm}
          class="rounded-lg bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-45 transition-colors duration-150"
        >
          Select this folder
        </button>
      </div>
    </div>
  </div>
</div>

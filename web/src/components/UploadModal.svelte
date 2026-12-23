<script lang="ts">
  import { api } from '../lib/api';
  import { formatBytes } from '../lib/format';
  import { tr } from '../lib/i18n.svelte';
  import type { Deployment } from '../lib/types';
  import { alert, btn, card, iconBtn } from '../lib/ui';

  const CHUNK_SIZE_BYTES = 50 * 1024 * 1024;

  interface Props {
    projectId: number;
    projectName: string;
    onClose: () => void;
    onSuccess: (deployment: Deployment) => void;
  }

  let { projectId, projectName, onClose, onSuccess }: Props = $props();

  let file = $state<File | null>(null);
  let dragging = $state(false);
  let uploading = $state(false);
  let error = $state('');
  let progress = $state({
    uploadedBytes: 0,
    totalBytes: 0,
    chunkIndex: 0,
    totalChunks: 0,
    stage: '',
  });

  let fileInput: HTMLInputElement | undefined = $state();
  let abortCtrl: AbortController | null = null;

  let pct = $derived(
    progress.totalBytes > 0
      ? Math.min(100, Math.round((progress.uploadedBytes / progress.totalBytes) * 100))
      : 0,
  );

  function validateFile(candidate: File | null) {
    error = '';
    if (!candidate) return;
    const lower = candidate.name.toLowerCase();
    if (!lower.endsWith('.tar') && !lower.endsWith('.tar.gz') && !lower.endsWith('.tgz')) {
      error = tr('File must end with .tar, .tar.gz, or .tgz (exported via docker save).');
      return;
    }
    file = candidate;
  }

  async function handleUpload() {
    if (!file || uploading) return;
    error = '';
    uploading = true;

    const totalChunks = Math.max(1, Math.ceil(file.size / CHUNK_SIZE_BYTES));
    const ctrl = new AbortController();
    abortCtrl = ctrl;

    try {
      progress = {
        uploadedBytes: 0,
        totalBytes: file.size,
        chunkIndex: 0,
        totalChunks,
        stage: tr('Initializing chunked upload...'),
      };

      const initRes = await api.initChunkUpload(projectId, file.name, file.size, totalChunks);

      let uploaded = 0;
      for (let i = 0; i < totalChunks; i++) {
        if (ctrl.signal.aborted) {
          throw new DOMException(tr('Upload canceled'), 'AbortError');
        }
        const start = i * CHUNK_SIZE_BYTES;
        const end = Math.min(file.size, start + CHUNK_SIZE_BYTES);
        const chunk = file.slice(start, end);

        progress = {
          uploadedBytes: uploaded,
          totalBytes: file.size,
          chunkIndex: i + 1,
          totalChunks,
          stage: tr('Uploading chunk {n} of {total}...', { n: i + 1, total: totalChunks }),
        };

        await api.uploadChunk(projectId, initRes.upload_id, i, chunk, ctrl.signal);
        uploaded = end;
        progress = {
          uploadedBytes: uploaded,
          totalBytes: file.size,
          chunkIndex: i + 1,
          totalChunks,
          stage: tr('Uploaded chunk {n} of {total}', { n: i + 1, total: totalChunks }),
        };
      }

      progress = {
        ...progress,
        stage: tr('Assembling tarball and queueing docker load...'),
      };
      const completeRes = await api.completeChunkUpload(projectId, initRes.upload_id, ctrl.signal);
      onSuccess(completeRes.deployment);
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        error = tr('Upload canceled.');
      } else if (err instanceof Error) {
        error = err.message;
      } else {
        error = tr('Upload failed.');
      }
      uploading = false;
    } finally {
      abortCtrl = null;
    }
  }

  function handleCancel() {
    if (uploading && abortCtrl) {
      abortCtrl.abort();
      return;
    }
    onClose();
  }
</script>

<div
  class="fixed inset-0 z-50 flex items-center justify-center bg-dark-backdrop/70 p-4"
  role="dialog"
  aria-modal="true"
  aria-labelledby="upload-modal-title"
>
  <div class="{card} w-full max-w-lg overflow-hidden">
    <div class="flex items-center justify-between px-5 py-4 border-b border-default">
      <div>
        <h2 id="upload-modal-title">{tr('Upload image tarball')}</h2>
        <p class="text-sm text-body mt-0.5">
          {tr('{name} (50 MiB chunked transfer)', { name: projectName })}
        </p>
      </div>
      <button
        type="button"
        onclick={handleCancel}
        aria-label={tr('Close modal')}
        class={iconBtn}
      >
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
          <path d="M18 6 6 18M6 6l12 12" />
        </svg>
      </button>
    </div>

    <div class="p-5 space-y-4">
      <div
        role="button"
        tabindex="0"
        ondragover={(e) => {
          e.preventDefault();
          dragging = true;
        }}
        ondragleave={() => (dragging = false)}
        ondrop={(e) => {
          e.preventDefault();
          dragging = false;
          if (!uploading) {
            validateFile(e.dataTransfer?.files?.[0] ?? null);
          }
        }}
        onclick={() => !uploading && fileInput?.click()}
        onkeydown={(e) => {
          if ((e.key === 'Enter' || e.key === ' ') && !uploading) {
            e.preventDefault();
            fileInput?.click();
          }
        }}
        class="cursor-pointer rounded-base border-2 border-dashed p-6 text-center {dragging
          ? 'border-brand bg-brand-softer'
          : 'border-default bg-neutral-secondary hover:border-default-strong'} {uploading
          ? 'opacity-60 pointer-events-none'
          : ''}"
      >
        <input
          bind:this={fileInput}
          type="file"
          accept=".tar,.tar.gz,.tgz"
          class="hidden"
          onchange={(e) => {
            const target = e.currentTarget;
            validateFile(target.files?.[0] ?? null);
          }}
        />
        {#if file}
          <div class="space-y-1">
            <div class="text-sm font-semibold text-heading break-all">{file.name}</div>
            <div class="font-mono text-sm text-body tabular-nums">
              {formatBytes(file.size)}
            </div>
          </div>
        {:else}
          <div class="space-y-1">
            <div class="text-sm font-medium text-heading">
              {tr('Drop a')} <span class="font-mono text-fg-brand">.tar</span> {tr('or')}
              <span class="font-mono text-fg-brand">.tar.gz</span> {tr('archive here')}
            </div>
            <div class="text-sm text-body">{tr('or click to select from disk')}</div>
          </div>
        {/if}
      </div>

      {#if uploading}
        <div class="space-y-2 rounded-base border border-default bg-neutral-secondary p-3.5">
          <div class="flex items-center justify-between text-sm">
            <span class="text-heading font-medium">{progress.stage}</span>
            <span class="font-mono font-medium text-fg-brand tabular-nums">{pct}%</span>
          </div>
          <div class="h-2 w-full rounded-full bg-neutral-tertiary overflow-hidden">
            <div
              class="h-full bg-brand transition-[width] duration-150 ease-[cubic-bezier(0.22,1,0.36,1)]"
              style="width: {pct}%"
            ></div>
          </div>
          <div class="flex items-center justify-between font-mono text-sm text-body tabular-nums">
            <span>{formatBytes(progress.uploadedBytes)} / {formatBytes(progress.totalBytes)}</span>
            <span>{tr('Chunk {chunkIndex} / {totalChunks}', { chunkIndex: progress.chunkIndex, totalChunks: progress.totalChunks })}</span>
          </div>
        </div>
      {/if}

      {#if error}
        <div class="{alert('danger')} px-3.5 py-2.5">
          {error}
        </div>
      {/if}

      <div class="rounded-base border border-default bg-neutral-secondary px-3.5 py-2.5 text-sm text-body">
        {tr('Export tip:')} <code class="font-mono text-heading">docker save your-image:tag | gzip &gt; app.tar.gz</code>
      </div>
    </div>

    <div class="flex items-center justify-end gap-2.5 px-5 py-3.5 border-t border-default bg-neutral-secondary">
      <button
        type="button"
        onclick={handleCancel}
        class={btn('secondary')}
      >
        {uploading ? tr('Cancel upload') : tr('Close')}
      </button>
      <button
        type="button"
        disabled={!file || uploading}
        onclick={handleUpload}
        class={btn('primary')}
      >
        {uploading ? tr('Uploading...') : tr('Upload and deploy')}
      </button>
    </div>
  </div>
</div>

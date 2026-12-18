<script lang="ts">
  import { api } from '../lib/api';
  import { formatBytes } from '../lib/format';
  import type { Deployment } from '../lib/types';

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
      error = 'File must end with .tar, .tar.gz, or .tgz (exported via docker save).';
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
        stage: 'Initializing chunked upload...',
      };

      const initRes = await api.initChunkUpload(projectId, file.name, file.size, totalChunks);

      let uploaded = 0;
      for (let i = 0; i < totalChunks; i++) {
        if (ctrl.signal.aborted) {
          throw new DOMException('Upload canceled', 'AbortError');
        }
        const start = i * CHUNK_SIZE_BYTES;
        const end = Math.min(file.size, start + CHUNK_SIZE_BYTES);
        const chunk = file.slice(start, end);

        progress = {
          uploadedBytes: uploaded,
          totalBytes: file.size,
          chunkIndex: i + 1,
          totalChunks,
          stage: `Uploading chunk ${i + 1} of ${totalChunks}...`,
        };

        await api.uploadChunk(projectId, initRes.upload_id, i, chunk, ctrl.signal);
        uploaded = end;
        progress = {
          uploadedBytes: uploaded,
          totalBytes: file.size,
          chunkIndex: i + 1,
          totalChunks,
          stage: `Uploaded chunk ${i + 1} of ${totalChunks}`,
        };
      }

      progress = {
        ...progress,
        stage: 'Assembling tarball and queueing docker load...',
      };
      const completeRes = await api.completeChunkUpload(projectId, initRes.upload_id, ctrl.signal);
      onSuccess(completeRes.deployment);
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        error = 'Upload canceled.';
      } else if (err instanceof Error) {
        error = err.message;
      } else {
        error = 'Upload failed.';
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
  class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
  role="dialog"
  aria-modal="true"
  aria-labelledby="upload-modal-title"
>
  <div class="w-full max-w-lg rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] shadow-xl overflow-hidden">
    <div class="flex items-center justify-between px-5 py-4 border-b border-[var(--border)]">
      <div>
        <h2 id="upload-modal-title">Upload image tarball</h2>
        <p class="text-[13px] text-[var(--ink-secondary)] mt-0.5">
          {projectName} (50 MiB chunked transfer)
        </p>
      </div>
      <button
        type="button"
        onclick={handleCancel}
        aria-label="Close modal"
        class="rounded-md p-1.5 text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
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
        class="cursor-pointer rounded-lg border-2 border-dashed p-6 text-center transition-colors duration-150 {dragging
          ? 'border-[var(--accent)] bg-[var(--accent-tint)]'
          : 'border-[var(--border)] bg-[var(--bg-page)] hover:border-[var(--ink-muted)]'} {uploading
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
            <div class="text-[14px] font-semibold text-[var(--ink-primary)] break-all">{file.name}</div>
            <div class="font-mono text-[13px] text-[var(--ink-secondary)] tabular-nums">
              {formatBytes(file.size)}
            </div>
          </div>
        {:else}
          <div class="space-y-1">
            <div class="text-[14px] font-medium text-[var(--ink-primary)]">
              Drop a <span class="font-mono text-[var(--accent)]">.tar</span> or
              <span class="font-mono text-[var(--accent)]">.tar.gz</span> archive here
            </div>
            <div class="text-[13px] text-[var(--ink-secondary)]">or click to select from disk</div>
          </div>
        {/if}
      </div>

      {#if uploading}
        <div class="space-y-2 rounded-lg border border-[var(--border)] bg-[var(--bg-page)] p-3.5">
          <div class="flex items-center justify-between text-[13px]">
            <span class="text-[var(--ink-primary)] font-medium">{progress.stage}</span>
            <span class="font-mono font-medium text-[var(--accent)] tabular-nums">{pct}%</span>
          </div>
          <div class="h-2 w-full rounded-full bg-[var(--bg-subtle)] overflow-hidden">
            <div
              class="h-full bg-[var(--accent)] transition-[width] duration-150 ease-[cubic-bezier(0.22,1,0.36,1)]"
              style="width: {pct}%"
            ></div>
          </div>
          <div class="flex items-center justify-between font-mono text-[13px] text-[var(--ink-secondary)] tabular-nums">
            <span>{formatBytes(progress.uploadedBytes)} / {formatBytes(progress.totalBytes)}</span>
            <span>Chunk {progress.chunkIndex} / {progress.totalChunks}</span>
          </div>
        </div>
      {/if}

      {#if error}
        <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-3.5 py-2.5 text-[13px] text-[var(--status-err-fg)]">
          {error}
        </div>
      {/if}

      <div class="rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3.5 py-2.5 text-[13px] text-[var(--ink-secondary)]">
        Export tip: <code class="font-mono text-[var(--ink-primary)]">docker save your-image:tag | gzip &gt; app.tar.gz</code>
      </div>
    </div>

    <div class="flex items-center justify-end gap-2.5 px-5 py-3.5 border-t border-[var(--border)] bg-[var(--bg-page)]">
      <button
        type="button"
        onclick={handleCancel}
        class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
      >
        {uploading ? 'Cancel upload' : 'Close'}
      </button>
      <button
        type="button"
        disabled={!file || uploading}
        onclick={handleUpload}
        class="rounded-lg bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-45 transition-colors duration-150"
      >
        {uploading ? 'Uploading...' : 'Upload and deploy'}
      </button>
    </div>
  </div>
</div>

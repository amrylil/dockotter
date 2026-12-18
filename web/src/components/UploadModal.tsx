import { useRef, useState } from 'react';
import { FileArchive, Upload, X } from 'lucide-react';
import { api } from '../lib/api';
import { formatBytes } from '../lib/format';
import type { Deployment } from '../lib/types';

const CHUNK_SIZE_BYTES = 50 * 1024 * 1024; // 50 MiB per chunk (passes Cloudflare 100 MB limit)

interface UploadModalProps {
  projectId: number;
  projectName: string;
  onClose: () => void;
  onSuccess: (deployment: Deployment) => void;
}

export function UploadModal({ projectId, projectName, onClose, onSuccess }: UploadModalProps) {
  const [file, setFile] = useState<File | null>(null);
  const [dragging, setDragging] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [progress, setProgress] = useState({
    uploadedBytes: 0,
    totalBytes: 0,
    chunkIndex: 0,
    totalChunks: 0,
    stage: '',
  });
  const [error, setError] = useState('');
  const abortRef = useRef<AbortController | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const validateFile = (candidate: File | null) => {
    setError('');
    if (!candidate) return;
    const lower = candidate.name.toLowerCase();
    if (!lower.endsWith('.tar') && !lower.endsWith('.tar.gz') && !lower.endsWith('.tgz')) {
      setError('File must end with .tar, .tar.gz, or .tgz (exported via docker save).');
      return;
    }
    setFile(candidate);
  };

  const handleUpload = async () => {
    if (!file || uploading) return;
    setError('');
    setUploading(true);

    const totalChunks = Math.max(1, Math.ceil(file.size / CHUNK_SIZE_BYTES));
    const ctrl = new AbortController();
    abortRef.current = ctrl;

    try {
      setProgress({
        uploadedBytes: 0,
        totalBytes: file.size,
        chunkIndex: 0,
        totalChunks,
        stage: 'Initializing chunked upload...',
      });

      const initRes = await api.initChunkUpload(projectId, file.name, file.size, totalChunks);

      let uploaded = 0;
      for (let i = 0; i < totalChunks; i++) {
        if (ctrl.signal.aborted) {
          throw new DOMException('Upload canceled', 'AbortError');
        }
        const start = i * CHUNK_SIZE_BYTES;
        const end = Math.min(file.size, start + CHUNK_SIZE_BYTES);
        const chunk = file.slice(start, end);

        setProgress({
          uploadedBytes: uploaded,
          totalBytes: file.size,
          chunkIndex: i + 1,
          totalChunks,
          stage: `Uploading chunk ${i + 1} of ${totalChunks}...`,
        });

        await api.uploadChunk(projectId, initRes.upload_id, i, chunk, ctrl.signal);
        uploaded = end;
        setProgress({
          uploadedBytes: uploaded,
          totalBytes: file.size,
          chunkIndex: i + 1,
          totalChunks,
          stage: `Uploaded chunk ${i + 1} of ${totalChunks}`,
        });
      }

      setProgress((prev) => ({ ...prev, stage: 'Assembling tarball & queueing docker load...' }));
      const completeRes = await api.completeChunkUpload(projectId, initRes.upload_id, ctrl.signal);
      onSuccess(completeRes.deployment);
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        setError('Upload canceled.');
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError('Upload failed.');
      }
      setUploading(false);
    } finally {
      abortRef.current = null;
    }
  };

  const handleCancel = () => {
    if (uploading && abortRef.current) {
      abortRef.current.abort();
      return;
    }
    onClose();
  };

  const pct =
    progress.totalBytes > 0 ? Math.min(100, Math.round((progress.uploadedBytes / progress.totalBytes) * 100)) : 0;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-xs p-4">
      <div className="w-full max-w-lg rounded-2xl border border-slate-800 bg-[#0d1320] shadow-2xl overflow-hidden">
        <div className="flex items-center justify-between px-5 py-4 border-b border-slate-800">
          <div>
            <h2 className="text-base font-semibold text-slate-100">Upload Image Tarball</h2>
            <p className="text-xs text-slate-400">Project: {projectName} (chunked 50 MiB upload)</p>
          </div>
          <button
            type="button"
            onClick={handleCancel}
            className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-slate-100"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="p-5 space-y-4">
          <div
            onDragOver={(e) => {
              e.preventDefault();
              setDragging(true);
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={(e) => {
              e.preventDefault();
              setDragging(false);
              if (!uploading) {
                validateFile(e.dataTransfer.files?.[0] ?? null);
              }
            }}
            onClick={() => !uploading && inputRef.current?.click()}
            className={`cursor-pointer rounded-xl border-2 border-dashed p-6 text-center transition-colors ${
              dragging
                ? 'border-sky-400 bg-sky-500/10'
                : 'border-slate-700 hover:border-slate-500 bg-slate-900/50'
            } ${uploading ? 'opacity-60 pointer-events-none' : ''}`}
          >
            <input
              ref={inputRef}
              type="file"
              accept=".tar,.tar.gz,.tgz"
              className="hidden"
              onChange={(e) => validateFile(e.target.files?.[0] ?? null)}
            />
            {file ? (
              <div className="flex flex-col items-center gap-2">
                <FileArchive className="h-8 w-8 text-teal-400" />
                <div className="text-sm font-medium text-slate-100 break-all">{file.name}</div>
                <div className="font-mono text-xs text-slate-400">{formatBytes(file.size)}</div>
              </div>
            ) : (
              <div className="flex flex-col items-center gap-2">
                <Upload className="h-8 w-8 text-slate-400" />
                <div className="text-sm font-medium text-slate-200">
                  Drag &amp; drop <span className="font-mono text-sky-400">.tar</span> or{' '}
                  <span className="font-mono text-sky-400">.tar.gz</span> here
                </div>
                <div className="text-xs text-slate-400">or click to browse local filesystem</div>
              </div>
            )}
          </div>

          {uploading && (
            <div className="space-y-2 rounded-xl border border-slate-800 bg-slate-900/70 p-3.5">
              <div className="flex items-center justify-between text-xs">
                <span className="text-slate-300">{progress.stage}</span>
                <span className="font-mono text-sky-300">{pct}%</span>
              </div>
              <div className="h-2 w-full rounded-full bg-slate-800 overflow-hidden">
                <div
                  className="h-full bg-sky-500 transition-all duration-200"
                  style={{ width: `${pct}%` }}
                />
              </div>
              <div className="flex items-center justify-between font-mono text-[11px] text-slate-400">
                <span>
                  {formatBytes(progress.uploadedBytes)} / {formatBytes(progress.totalBytes)}
                </span>
                <span>
                  Chunk {progress.chunkIndex} / {progress.totalChunks}
                </span>
              </div>
            </div>
          )}

          {error && (
            <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
              {error}
            </div>
          )}

          <div className="rounded-lg bg-slate-900/80 border border-slate-800 px-3 py-2 text-[11px] text-slate-400">
            Export command: <code className="text-slate-200">docker save your-image:tag | gzip &gt; app.tar.gz</code>
          </div>
        </div>

        <div className="flex items-center justify-end gap-2.5 px-5 py-3.5 border-t border-slate-800 bg-slate-900/40">
          <button
            type="button"
            onClick={handleCancel}
            className="rounded-lg border border-slate-700 px-3.5 py-2 text-xs font-medium text-slate-300 hover:bg-slate-800"
          >
            {uploading ? 'Cancel Upload' : 'Close'}
          </button>
          <button
            type="button"
            disabled={!file || uploading}
            onClick={handleUpload}
            className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-40"
          >
            <Upload className="h-3.5 w-3.5" />
            {uploading ? 'Uploading...' : 'Upload & Deploy'}
          </button>
        </div>
      </div>
    </div>
  );
}

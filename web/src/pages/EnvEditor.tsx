import { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import { Eye, EyeOff, FileCode2, Plus, Save, Table2, Trash2 } from 'lucide-react';
import { api } from '../lib/api';
import { parseDotEnvText, toDotEnvText } from '../lib/format';
import type { EnvVarItem } from '../lib/types';

export function EnvEditor() {
  const { id } = useParams<{ id: string }>();
  const [vars, setVars] = useState<EnvVarItem[]>([]);
  const [mode, setMode] = useState<'table' | 'raw'>('table');
  const [rawText, setRawText] = useState('');
  const [revealedRows, setRevealedRows] = useState<Record<number, boolean>>({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    if (!id) return;
    setLoading(true);
    // Load revealed values so saving never overwrites secrets with masked placeholders.
    api
      .getProjectEnv(id, true)
      .then((res) => {
        const list = res.env_vars ?? [];
        setVars(list);
        setRawText(toDotEnvText(list));
      })
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load environment variables'))
      .finally(() => setLoading(false));
  }, [id]);

  const switchMode = (next: 'table' | 'raw') => {
    if (next === mode) return;
    if (next === 'raw') {
      setRawText(toDotEnvText(vars));
    } else {
      const secretMap = new Map<string, boolean>();
      for (const item of vars) {
        if (item.key) secretMap.set(item.key, item.is_secret);
      }
      setVars(parseDotEnvText(rawText, secretMap));
    }
    setMode(next);
  };

  const addRow = () => {
    setVars((prev) => [...prev, { key: '', value: '', is_secret: true }]);
  };

  const removeRow = (index: number) => {
    setVars((prev) => prev.filter((_, idx) => idx !== index));
  };

  const updateRow = (index: number, patch: Partial<EnvVarItem>) => {
    setVars((prev) => prev.map((item, idx) => (idx === index ? { ...item, ...patch } : item)));
  };

  const handleSave = async () => {
    if (!id) return;
    setSaving(true);
    setError('');
    setNotice('');

    let payloadVars = vars;
    if (mode === 'raw') {
      const secretMap = new Map<string, boolean>();
      for (const item of vars) {
        if (item.key) secretMap.set(item.key, item.is_secret);
      }
      payloadVars = parseDotEnvText(rawText, secretMap);
      setVars(payloadVars);
    } else {
      payloadVars = vars.filter((v) => v.key.trim() !== '' || v.value !== '');
      setRawText(toDotEnvText(payloadVars));
    }

    try {
      const res = await api.putProjectEnv(id, payloadVars);
      setNotice(`Saved ${res.count} encrypted environment variable(s). Will be injected on next deploy.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save environment variables');
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return <div className="p-6 text-xs text-slate-400">Loading encrypted env vault...</div>;
  }

  return (
    <div className="max-w-4xl space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-100">Environment Vault</h1>
          <p className="text-xs text-slate-400">Encrypted at rest with AES-256-GCM and injected atomically into work_dir/.env</p>
        </div>

        <div className="flex items-center gap-2">
          <div className="inline-flex rounded-lg border border-slate-700 bg-slate-900 p-0.5">
            <button
              type="button"
              onClick={() => switchMode('table')}
              className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium ${
                mode === 'table' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              <Table2 className="h-3.5 w-3.5" />
              Key-Value
            </button>
            <button
              type="button"
              onClick={() => switchMode('raw')}
              className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium ${
                mode === 'raw' ? 'bg-sky-500/20 text-sky-300' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              <FileCode2 className="h-3.5 w-3.5" />
              Bulk .env
            </button>
          </div>

          <button
            type="button"
            disabled={saving}
            onClick={handleSave}
            className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
          >
            <Save className="h-3.5 w-3.5" />
            {saving ? 'Saving...' : 'Save Env Vars'}
          </button>
        </div>
      </div>

      {notice && (
        <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-4 py-2.5 text-xs text-emerald-300">
          {notice}
        </div>
      )}
      {error && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-300">
          {error}
        </div>
      )}

      {mode === 'table' ? (
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] overflow-hidden">
          <div className="divide-y divide-slate-800/80">
            {vars.length === 0 ? (
              <div className="p-6 text-center text-xs text-slate-500">
                No environment variables yet. Add rows below or switch to Bulk .env mode to paste.
              </div>
            ) : (
              vars.map((item, idx) => {
                const isMasked = item.is_secret && !revealedRows[idx];
                return (
                  <div key={idx} className="grid grid-cols-1 sm:grid-cols-12 gap-2.5 p-3 items-center">
                    <div className="sm:col-span-4">
                      <input
                        type="text"
                        value={item.key}
                        onChange={(e) => updateRow(idx, { key: e.target.value })}
                        placeholder="APP_KEY"
                        className="w-full rounded-lg border border-slate-700/80 bg-slate-900 px-3 py-1.5 font-mono text-xs text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                      />
                    </div>
                    <div className="sm:col-span-5 flex items-center gap-1.5">
                      <input
                        type={isMasked ? 'password' : 'text'}
                        value={item.value}
                        onChange={(e) => updateRow(idx, { value: e.target.value })}
                        placeholder="value"
                        className="w-full rounded-lg border border-slate-700/80 bg-slate-900 px-3 py-1.5 font-mono text-xs text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                      />
                      {item.is_secret && (
                        <button
                          type="button"
                          onClick={() => setRevealedRows((prev) => ({ ...prev, [idx]: !prev[idx] }))}
                          className="rounded-lg border border-slate-700 bg-slate-900 p-1.5 text-slate-400 hover:text-slate-100"
                          title={isMasked ? 'Reveal' : 'Hide'}
                        >
                          {isMasked ? <Eye className="h-3.5 w-3.5" /> : <EyeOff className="h-3.5 w-3.5" />}
                        </button>
                      )}
                    </div>
                    <div className="sm:col-span-3 flex items-center justify-between sm:justify-end gap-3">
                      <label className="inline-flex items-center gap-1.5 text-xs text-slate-300 cursor-pointer">
                        <input
                          type="checkbox"
                          checked={item.is_secret}
                          onChange={(e) => updateRow(idx, { is_secret: e.target.checked })}
                        />
                        Secret
                      </label>
                      <button
                        type="button"
                        onClick={() => removeRow(idx)}
                        className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-rose-300"
                        title="Remove"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                );
              })
            )}
          </div>
          <div className="px-3 py-2.5 border-t border-slate-800 bg-slate-900/40">
            <button
              type="button"
              onClick={addRow}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
            >
              <Plus className="h-3.5 w-3.5" />
              Add Variable
            </button>
          </div>
        </div>
      ) : (
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-4 space-y-2">
          <div className="text-xs text-slate-400">
            Paste standard <code className="text-slate-200">.env</code> lines (<code className="text-slate-200">KEY=VALUE</code>). Comments and quotes are parsed automatically.
          </div>
          <textarea
            value={rawText}
            onChange={(e) => setRawText(e.target.value)}
            rows={16}
            spellCheck={false}
            placeholder={"APP_ENV=production\nDB_PASSWORD=\"super-secret\""}
            className="w-full rounded-xl border border-slate-800 bg-[#070b13] p-3 font-mono text-xs text-slate-200 placeholder-slate-600 focus:border-sky-500 focus:outline-none"
          />
        </div>
      )}
    </div>
  );
}

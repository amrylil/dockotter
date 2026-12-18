import { FormEvent, useEffect, useState } from 'react';
import {
  Check,
  Copy,
  Cpu,
  HardDrive,
  KeyRound,
  MemoryStick,
  Plus,
  RefreshCw,
  Server,
  Trash2,
} from 'lucide-react';
import { StatusBadge } from '../components/StatusBadge';
import { api } from '../lib/api';
import { formatBytes, formatDateTime, formatUptime } from '../lib/format';
import type { CreateNodeResult, HostMetrics, NodeInfo } from '../lib/types';

export function Nodes() {
  const [nodes, setNodes] = useState<NodeInfo[]>([]);
  const [metricsByNode, setMetricsByNode] = useState<Record<number, HostMetrics>>({});
  const [loading, setLoading] = useState(true);
  const [newName, setNewName] = useState('');
  const [creating, setCreating] = useState(false);
  const [busyNodeId, setBusyNodeId] = useState<number | null>(null);
  const [issuedCreds, setIssuedCreds] = useState<CreateNodeResult | null>(null);
  const [copiedKey, setCopiedKey] = useState('');
  const [error, setError] = useState('');

  const loadNodesAndMetrics = async () => {
    try {
      const res = await api.listNodes();
      const list = res.nodes ?? [];
      setNodes(list);

      const onlineNodes = list.filter((n) => n.status === 'online');
      const entries = await Promise.all(
        onlineNodes.map(async (n) => {
          try {
            const snap = await api.getNodeMetrics(n.id);
            return [n.id, snap] as const;
          } catch {
            return null;
          }
        }),
      );
      const nextMetrics: Record<number, HostMetrics> = {};
      for (const item of entries) {
        if (item) {
          nextMetrics[item[0]] = item[1];
        }
      }
      setMetricsByNode(nextMetrics);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load nodes');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadNodesAndMetrics();
    const timer = window.setInterval(() => {
      void loadNodesAndMetrics();
    }, 5000);
    return () => window.clearInterval(timer);
  }, []);

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault();
    if (!newName.trim()) return;
    setCreating(true);
    setError('');
    try {
      const res = await api.createNode(newName.trim());
      setIssuedCreds(res);
      setNewName('');
      await loadNodesAndMetrics();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create node');
    } finally {
      setCreating(false);
    }
  };

  const handleRotate = async (node: NodeInfo) => {
    setBusyNodeId(node.id);
    setError('');
    try {
      const res = await api.rotateNodeToken(node.id);
      setIssuedCreds(res);
      await loadNodesAndMetrics();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to rotate token');
    } finally {
      setBusyNodeId(null);
    }
  };

  const handleDelete = async (node: NodeInfo) => {
    setBusyNodeId(node.id);
    setError('');
    try {
      await api.deleteNode(node.id);
      if (issuedCreds?.node.id === node.id) {
        setIssuedCreds(null);
      }
      await loadNodesAndMetrics();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete node');
    } finally {
      setBusyNodeId(null);
    }
  };

  const copyValue = async (key: string, val: string) => {
    await navigator.clipboard.writeText(val);
    setCopiedKey(key);
    window.setTimeout(() => setCopiedKey(''), 1800);
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-100">Cluster Nodes</h1>
          <p className="text-xs text-slate-400">
            Manage local host and remote outbound WebSocket worker agents
          </p>
        </div>
        <button
          type="button"
          onClick={() => void loadNodesAndMetrics()}
          className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 transition-colors"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          Refresh
        </button>
      </div>

      {error && (
        <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-300">
          {error}
        </div>
      )}

      {/* Register remote node */}
      <form
        onSubmit={handleCreate}
        className="rounded-xl border border-slate-800 bg-[#0d1320] p-4 flex flex-wrap items-end gap-3"
      >
        <div className="flex-1 min-w-[220px] space-y-1.5">
          <label className="text-xs font-medium text-slate-300">Register Remote Worker Node</label>
          <input
            type="text"
            required
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            placeholder="e.g. worker-sg-1"
            className="w-full rounded-lg border border-slate-700/80 bg-slate-900/90 px-3 py-2 text-sm text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
          />
        </div>
        <button
          type="submit"
          disabled={creating}
          className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-60 transition-colors"
        >
          <Plus className="h-4 w-4" />
          {creating ? 'Registering...' : 'Add Worker Node'}
        </button>
      </form>

      {/* One-time agent token + install command reveal */}
      {issuedCreds && (
        <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-5 space-y-3">
          <div className="flex items-start justify-between gap-2">
            <div>
              <div className="text-sm font-semibold text-emerald-200">
                Agent Credentials for {issuedCreds.node.name}
              </div>
              <p className="text-xs text-emerald-300/80 mt-0.5">
                Copy the token and command now. The raw token is stored hashed and will not be shown again unless rotated.
              </p>
            </div>
            <button
              type="button"
              onClick={() => setIssuedCreds(null)}
              className="text-xs text-emerald-300 hover:text-emerald-100"
            >
              Dismiss
            </button>
          </div>

          <div className="space-y-2">
            <div className="text-[11px] font-medium uppercase tracking-wider text-emerald-300/80">
              Agent Token
            </div>
            <div className="flex items-center gap-2">
              <code className="flex-1 truncate rounded-lg border border-emerald-500/30 bg-slate-950/80 px-3 py-2 font-mono text-xs text-emerald-200">
                {issuedCreds.agent_token}
              </code>
              <button
                type="button"
                onClick={() => void copyValue('token', issuedCreds.agent_token)}
                className="inline-flex items-center gap-1 rounded-lg border border-emerald-500/40 bg-slate-900 px-3 py-2 text-xs text-emerald-200 hover:bg-slate-800"
              >
                {copiedKey === 'token' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                Copy
              </button>
            </div>
          </div>

          <div className="space-y-2">
            <div className="text-[11px] font-medium uppercase tracking-wider text-emerald-300/80">
              Run Command on Worker Server
            </div>
            <div className="flex items-center gap-2">
              <code className="flex-1 truncate rounded-lg border border-emerald-500/30 bg-slate-950/80 px-3 py-2 font-mono text-xs text-sky-200">
                {issuedCreds.install_command}
              </code>
              <button
                type="button"
                onClick={() => void copyValue('cmd', issuedCreds.install_command)}
                className="inline-flex items-center gap-1 rounded-lg border border-emerald-500/40 bg-slate-900 px-3 py-2 text-xs text-emerald-200 hover:bg-slate-800"
              >
                {copiedKey === 'cmd' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                Copy
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Node cards */}
      {loading ? (
        <div className="rounded-xl border border-slate-800 bg-[#0d1320] p-8 text-center text-xs text-slate-400">
          Loading nodes...
        </div>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {nodes.map((node) => {
            const snap = metricsByNode[node.id];
            const busy = busyNodeId === node.id;

            return (
              <div
                key={node.id}
                className="rounded-xl border border-slate-800 bg-[#0d1320] p-5 flex flex-col justify-between gap-4"
              >
                <div className="space-y-3">
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-center gap-2.5">
                      <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-800 bg-slate-900 text-sky-400">
                        <Server className="h-4 w-4" />
                      </div>
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="text-sm font-semibold text-slate-100">{node.name}</span>
                          {node.is_local && (
                            <span className="rounded-md bg-sky-500/15 border border-sky-500/30 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-sky-300">
                              Controller
                            </span>
                          )}
                        </div>
                        <div className="text-[11px] font-mono text-slate-500">
                          ID #{node.id}
                          {node.agent_version ? ` · ${node.agent_version}` : ''}
                        </div>
                      </div>
                    </div>
                    <StatusBadge status={node.status} />
                  </div>

                  {snap ? (
                    <div className="grid grid-cols-3 gap-2.5 rounded-lg border border-slate-800/90 bg-slate-900/50 p-3 text-xs">
                      <div className="space-y-0.5">
                        <div className="flex items-center gap-1 text-[11px] text-slate-400">
                          <Cpu className="h-3 w-3 text-sky-400" />
                          CPU ({snap.cpu_cores})
                        </div>
                        <div className="font-mono font-semibold text-slate-100">
                          {snap.cpu_percent.toFixed(1)}%
                        </div>
                      </div>
                      <div className="space-y-0.5">
                        <div className="flex items-center gap-1 text-[11px] text-slate-400">
                          <MemoryStick className="h-3 w-3 text-emerald-400" />
                          RAM
                        </div>
                        <div className="font-mono font-semibold text-slate-100">
                          {snap.memory.used_percent.toFixed(1)}%
                        </div>
                        <div className="text-[10px] text-slate-500">
                          {formatBytes(snap.memory.used_bytes)} / {formatBytes(snap.memory.total_bytes)}
                        </div>
                      </div>
                      <div className="space-y-0.5">
                        <div className="flex items-center gap-1 text-[11px] text-slate-400">
                          <HardDrive className="h-3 w-3 text-amber-400" />
                          Disk
                        </div>
                        <div className="font-mono font-semibold text-slate-100">
                          {snap.disk_root.used_percent.toFixed(1)}%
                        </div>
                        <div className="text-[10px] text-slate-500">
                          up {formatUptime(snap.uptime_seconds)}
                        </div>
                      </div>
                    </div>
                  ) : (
                    <div className="rounded-lg border border-slate-800/70 bg-slate-900/40 px-3 py-2.5 text-[11px] text-slate-500">
                      {node.status === 'online'
                        ? 'Collecting telemetry...'
                        : 'Agent offline — waiting for outbound WebSocket connection'}
                    </div>
                  )}
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 pt-3 border-t border-slate-800/70 text-[11px] text-slate-400">
                  <span>
                    Last seen: {node.last_seen_at ? formatDateTime(node.last_seen_at) : 'Never'}
                  </span>
                  {!node.is_local && (
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => void handleRotate(node)}
                        className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
                      >
                        <KeyRound className="h-3 w-3" />
                        Rotate Token
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => void handleDelete(node)}
                        className="inline-flex items-center gap-1 rounded-md border border-rose-500/30 bg-rose-500/10 px-2.5 py-1 text-xs font-medium text-rose-300 hover:bg-rose-500/20 disabled:opacity-50"
                      >
                        <Trash2 className="h-3 w-3" />
                        Delete
                      </button>
                    </div>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

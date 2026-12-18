<script lang="ts">
  import StatusPill from '../components/StatusPill.svelte';
  import { api } from '../lib/api';
  import { formatBytes, formatDateTime, formatUptime } from '../lib/format';
  import type { CreateNodeResult, HostMetrics, NodeInfo } from '../lib/types';

  let nodes = $state<NodeInfo[]>([]);
  let metricsByNode = $state<Record<number, HostMetrics>>({});
  let loading = $state(true);
  let newName = $state('');
  let creating = $state(false);
  let busyNodeId = $state<number | null>(null);
  let issuedCreds = $state<CreateNodeResult | null>(null);
  let copiedKey = $state('');
  let error = $state('');

  async function loadNodesAndMetrics() {
    try {
      const res = await api.listNodes();
      const list = res.nodes ?? [];
      nodes = list;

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
      const next: Record<number, HostMetrics> = {};
      for (const item of entries) {
        if (item) next[item[0]] = item[1];
      }
      metricsByNode = next;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load nodes';
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void loadNodesAndMetrics();
    const timer = window.setInterval(() => {
      void loadNodesAndMetrics();
    }, 5000);
    return () => window.clearInterval(timer);
  });

  async function handleCreate(e: SubmitEvent) {
    e.preventDefault();
    if (!newName.trim()) return;
    creating = true;
    error = '';
    try {
      const res = await api.createNode(newName.trim());
      issuedCreds = res;
      newName = '';
      await loadNodesAndMetrics();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to create node';
    } finally {
      creating = false;
    }
  }

  async function handleRotate(node: NodeInfo) {
    busyNodeId = node.id;
    error = '';
    try {
      const res = await api.rotateNodeToken(node.id);
      issuedCreds = res;
      await loadNodesAndMetrics();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to rotate token';
    } finally {
      busyNodeId = null;
    }
  }

  async function handleDelete(node: NodeInfo) {
    busyNodeId = node.id;
    error = '';
    try {
      await api.deleteNode(node.id);
      if (issuedCreds?.node.id === node.id) {
        issuedCreds = null;
      }
      await loadNodesAndMetrics();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to delete node';
    } finally {
      busyNodeId = null;
    }
  }

  async function copyValue(key: string, val: string) {
    await navigator.clipboard.writeText(val);
    copiedKey = key;
    window.setTimeout(() => (copiedKey = ''), 1800);
  }
</script>

<div class="space-y-8">
  <div class="flex flex-wrap items-end justify-between gap-4">
    <div class="space-y-1">
      <h1>Cluster nodes</h1>
      <p class="text-[14px] text-[var(--ink-secondary)]">
        Monitor the controller host and connect outbound WebSocket worker agents.
      </p>
    </div>
    <button
      type="button"
      onclick={() => void loadNodesAndMetrics()}
      class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[14px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
    >
      Refresh telemetry
    </button>
  </div>

  {#if error}
    <div class="rounded-lg border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-4 py-2.5 text-[13px] text-[var(--status-err-fg)]">
      {error}
    </div>
  {/if}

  <!-- Register remote worker -->
  <form
    onsubmit={handleCreate}
    class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-5 flex flex-wrap items-end gap-3"
  >
    <label class="flex-1 min-w-[220px] space-y-1.5">
      <span class="block text-[13px] font-medium text-[var(--ink-primary)]">
        Register worker node
      </span>
      <input
        type="text"
        required
        bind:value={newName}
        placeholder="worker-sg-1"
        class="w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
      />
    </label>
    <button
      type="submit"
      disabled={creating}
      class="rounded-lg bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
    >
      {creating ? 'Registering...' : 'Add worker node'}
    </button>
  </form>

  <!-- One-time credential banner -->
  {#if issuedCreds}
    <div class="rounded-lg border border-[var(--status-ok-border)] bg-[var(--status-ok-bg)] p-5 space-y-3">
      <div class="flex items-start justify-between gap-3">
        <div>
          <h2 class="text-[var(--status-ok-fg)]">Credentials for {issuedCreds.node.name}</h2>
          <p class="text-[13px] text-[var(--status-ok-fg)] mt-0.5">
            Copy this token and launch command now. Only the SHA-256 hash is stored on the controller.
          </p>
        </div>
        <button
          type="button"
          onclick={() => (issuedCreds = null)}
          class="text-[13px] font-medium text-[var(--status-ok-fg)] hover:underline"
        >
          Dismiss
        </button>
      </div>

      <div class="space-y-1.5">
        <div class="text-[13px] font-medium text-[var(--status-ok-fg)]">Agent token</div>
        <div class="flex items-center gap-2">
          <code class="flex-1 truncate rounded-lg border border-[var(--status-ok-border)] bg-[var(--bg-surface)] px-3 py-2 font-mono text-[13px] text-[var(--ink-primary)]">
            {issuedCreds.agent_token}
          </code>
          <button
            type="button"
            onclick={() => issuedCreds && void copyValue('token', issuedCreds.agent_token)}
            class="rounded-lg border border-[var(--status-ok-border)] bg-[var(--bg-surface)] px-3 py-2 text-[13px] font-medium text-[var(--status-ok-fg)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
          >
            {copiedKey === 'token' ? 'Copied' : 'Copy'}
          </button>
        </div>
      </div>

      <div class="space-y-1.5">
        <div class="text-[13px] font-medium text-[var(--status-ok-fg)]">Worker run command</div>
        <div class="flex items-center gap-2">
          <code class="flex-1 truncate rounded-lg border border-[var(--status-ok-border)] bg-[var(--bg-surface)] px-3 py-2 font-mono text-[13px] text-[var(--ink-primary)]">
            {issuedCreds.install_command}
          </code>
          <button
            type="button"
            onclick={() => issuedCreds && void copyValue('cmd', issuedCreds.install_command)}
            class="rounded-lg border border-[var(--status-ok-border)] bg-[var(--bg-surface)] px-3 py-2 text-[13px] font-medium text-[var(--status-ok-fg)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
          >
            {copiedKey === 'cmd' ? 'Copied' : 'Copy'}
          </button>
        </div>
      </div>
    </div>
  {/if}

  <!-- 2-column Host Cards Grid -->
  <section aria-label="Registered hosts" class="space-y-4">
    <div class="flex items-center justify-between">
      <h2>Registered hosts</h2>
      <span class="text-[13px] text-[var(--ink-muted)] tabular-nums">{nodes.length} total</span>
    </div>

    {#if loading}
      <div class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-8 text-center text-[14px] text-[var(--ink-secondary)]">
        Loading nodes...
      </div>
    {:else}
      <div class="grid grid-cols-1 xl:grid-cols-2 gap-4">
        {#each nodes as node (node.id)}
          {@const snap = metricsByNode[node.id]}
          {@const busy = busyNodeId === node.id}
          <article class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] divide-y divide-[var(--border)] flex flex-col justify-between">
            <div class="p-5 space-y-3">
              <div class="flex items-start justify-between gap-3">
                <div>
                  <div class="text-[16px] font-semibold text-[var(--ink-primary)]">{node.name}</div>
                  <div class="text-[13px] text-[var(--ink-secondary)] tabular-nums">
                    Node #{node.id}{node.is_local ? ' (controller)' : ''}{node.agent_version ? ` · ${node.agent_version}` : ''}
                  </div>
                </div>
                <StatusPill status={node.status} />
              </div>

              {#if snap}
                <div class="grid grid-cols-3 gap-4 pt-2 text-[13px] tabular-nums">
                  <div>
                    <div class="text-[var(--ink-muted)]">CPU ({snap.cpu_cores}c)</div>
                    <div class="text-[16px] font-semibold text-[var(--ink-primary)]">{snap.cpu_percent.toFixed(1)}%</div>
                  </div>
                  <div>
                    <div class="text-[var(--ink-muted)]">Memory</div>
                    <div class="text-[16px] font-semibold text-[var(--ink-primary)]">{snap.memory.used_percent.toFixed(1)}%</div>
                    <div class="text-[var(--ink-secondary)]">
                      {formatBytes(snap.memory.used_bytes)} / {formatBytes(snap.memory.total_bytes)}
                    </div>
                  </div>
                  <div>
                    <div class="text-[var(--ink-muted)]">Disk / Uptime</div>
                    <div class="text-[16px] font-semibold text-[var(--ink-primary)]">{snap.disk_root.used_percent.toFixed(1)}%</div>
                    <div class="text-[var(--ink-secondary)]">up {formatUptime(snap.uptime_seconds)}</div>
                  </div>
                </div>
              {:else}
                <div class="pt-1 text-[13px] text-[var(--ink-muted)]">
                  {node.status === 'online'
                    ? 'Collecting host telemetry...'
                    : 'Offline. Waiting for outbound agent connection.'}
                </div>
              {/if}
            </div>

            <div class="px-5 py-3 bg-[var(--bg-page)]/60 flex flex-wrap items-center justify-between gap-2 text-[13px] text-[var(--ink-secondary)] tabular-nums">
              <span>Last seen: {node.last_seen_at ? formatDateTime(node.last_seen_at) : 'Never'}</span>
              {#if !node.is_local}
                <div class="flex items-center gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    onclick={() => void handleRotate(node)}
                    class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45 transition-colors duration-150"
                  >
                    Rotate token
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onclick={() => void handleDelete(node)}
                    class="rounded-md border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-2.5 py-1 text-[13px] font-medium text-[var(--status-err-fg)] hover:opacity-85 disabled:opacity-45 transition-colors duration-150"
                  >
                    Delete
                  </button>
                </div>
              {/if}
            </div>
          </article>
        {/each}
      </div>
    {/if}
  </section>
</div>

<script lang="ts">
  import StatusPill from '../components/StatusPill.svelte';
  import { api } from '../lib/api';
  import { formatBytes, formatDateTime, formatUptime } from '../lib/format';
  import { tr } from '../lib/i18n.svelte';
  import type { CreateNodeResult, HostMetrics, NodeInfo } from '../lib/types';
  import { alert, btn, card, inputField } from '../lib/ui';

  let nodes = $state<NodeInfo[]>([]);
  let metricsByNode = $state<Record<number, HostMetrics>>({});
  let loading = $state(true);
  let newName = $state('');
  let newBaseDir = $state('');
  let creating = $state(false);
  // The node whose folder is being changed.
  let movingId = $state<number | null>(null);
  let movedBaseDir = $state('');
  let busyNodeId = $state<number | null>(null);
  let issuedCreds = $state<CreateNodeResult | null>(null);
  let copiedKey = $state('');
  let error = $state('');

  let panelBaseDir = $derived(nodes.find((n) => n.is_local)?.base_dir ?? '/var/www');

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
      error = err instanceof Error ? err.message : tr('Failed to load nodes');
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
      const res = await api.createNode(newName.trim(), newBaseDir.trim());
      issuedCreds = res;
      newName = '';
      newBaseDir = '';
      await loadNodesAndMetrics();
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to create node');
    } finally {
      creating = false;
    }
  }

  async function handleMove(e: SubmitEvent, node: NodeInfo) {
    e.preventDefault();
    busyNodeId = node.id;
    error = '';
    try {
      issuedCreds = await api.moveNodeBaseDir(node.id, movedBaseDir.trim());
      movingId = null;
      await loadNodesAndMetrics();
      window.scrollTo({ top: 0 });
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to change the folder');
    } finally {
      busyNodeId = null;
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
      error = err instanceof Error ? err.message : tr('Failed to rotate token');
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
      error = err instanceof Error ? err.message : tr('Failed to delete node');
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
      <h1>{tr('Cluster nodes')}</h1>
      <p class="text-sm text-body">
        {tr('Monitor the controller host and connect outbound WebSocket worker agents.')}
      </p>
    </div>
    <button
      type="button"
      onclick={() => void loadNodesAndMetrics()}
      class={btn('secondary')}
    >
      {tr('Refresh telemetry')}
    </button>
  </div>

  {#if error}
    <div class="{alert('danger')} px-4 py-2.5">
      {error}
    </div>
  {/if}

  <!-- Register remote worker -->
  <form
    onsubmit={handleCreate}
    class="{card} p-5 flex flex-wrap items-end gap-3"
  >
    <label class="flex-1 min-w-[220px] space-y-1.5">
      <span class="block text-sm font-medium text-heading">
        {tr('Register worker node')}
      </span>
      <input
        type="text"
        required
        bind:value={newName}
        placeholder="worker-sg-1"
        class="{inputField} w-full"
      />
    </label>
    <label class="flex-1 min-w-[220px] space-y-1.5">
      <span class="block text-sm font-medium text-heading">
        {tr('App folder')}
      </span>
      <input
        type="text"
        bind:value={newBaseDir}
        placeholder={panelBaseDir}
        class="{inputField} w-full font-mono"
      />
    </label>
    <button
      type="submit"
      disabled={creating}
      class={btn('primary')}
    >
      {creating ? tr('Registering...') : tr('Add worker node')}
    </button>
    <p class="basis-full text-sm text-body break-words">
      {tr('All apps on that server must be inside the app folder, for example /www/wwwroot with aaPanel. The agent can write only there. Leave empty to use {dir}.', { dir: panelBaseDir })}
    </p>
  </form>

  <!-- One-time credential banner -->
  {#if issuedCreds}
    <div class="{alert('success')} p-5 space-y-3">
      <div class="flex items-start justify-between gap-3">
        <div>
          <h2 class="text-fg-success-strong">{tr('Credentials for {name}', { name: issuedCreds.node.name })}</h2>
          <p class="text-sm text-fg-success-strong mt-0.5">
            {tr('Copy this token and launch command now. Only the SHA-256 hash is stored on the controller.')}
          </p>
        </div>
        <button
          type="button"
          onclick={() => (issuedCreds = null)}
          class="text-sm font-medium text-fg-success-strong hover:underline"
        >
          {tr('Dismiss')}
        </button>
      </div>

      <div class="space-y-1.5">
        <div class="text-sm font-medium text-fg-success-strong">{tr('Agent token')}</div>
        <div class="flex items-center gap-2">
          <code class="flex-1 truncate rounded-base border border-success-subtle bg-neutral-primary-soft px-3 py-2 font-mono text-sm text-heading">
            {issuedCreds.agent_token}
          </code>
          <button
            type="button"
            onclick={() => issuedCreds && void copyValue('token', issuedCreds.agent_token)}
            class={btn('success-soft', 'sm')}
          >
            {copiedKey === 'token' ? tr('Copied') : tr('Copy')}
          </button>
        </div>
      </div>

      <div class="space-y-1.5">
        <div class="text-sm font-medium text-fg-success-strong">{tr('Worker run command')}</div>
        <div class="flex items-center gap-2">
          <code class="flex-1 truncate rounded-base border border-success-subtle bg-neutral-primary-soft px-3 py-2 font-mono text-sm text-heading">
            {issuedCreds.install_command}
          </code>
          <button
            type="button"
            onclick={() => issuedCreds && void copyValue('cmd', issuedCreds.install_command)}
            class={btn('success-soft', 'sm')}
          >
            {copiedKey === 'cmd' ? tr('Copied') : tr('Copy')}
          </button>
        </div>
        <p class="text-sm text-fg-success-strong">
          {tr('If the agent already runs on that server, remove it first:')}
          <code class="font-mono">docker rm -f dockpilot-agent</code>
        </p>
        {#if window.location.protocol !== 'https:' && issuedCreds.install_command.includes(window.location.host)}
          <p class="{alert('warning')} px-3 py-2">
            {tr('You opened this panel without HTTPS. Before running the command on another server, replace the address after --server with the public https:// address of the panel. Agents refuse http://.')}
          </p>
        {/if}
      </div>
    </div>
  {/if}

  <!-- 2-column Host Cards Grid -->
  <section aria-label={tr('Registered hosts')} class="space-y-4">
    <div class="flex items-center justify-between">
      <h2>{tr('Registered hosts')}</h2>
      <span class="text-sm text-body-subtle tabular-nums">{tr('{count} total', { count: nodes.length })}</span>
    </div>

    {#if loading}
      <div class="{card} p-8 text-center text-sm text-body">
        {tr('Loading nodes...')}
      </div>
    {:else}
      <div class="grid grid-cols-1 xl:grid-cols-2 gap-4">
        {#each nodes as node (node.id)}
          {@const snap = metricsByNode[node.id]}
          {@const busy = busyNodeId === node.id}
          <article class="{card} divide-y divide-default flex flex-col justify-between">
            <div class="p-5 space-y-3">
              <div class="flex items-start justify-between gap-3">
                <div>
                  <div class="text-base font-semibold text-heading">{node.name}</div>
                  <div class="text-sm text-body tabular-nums">
                    Node #{node.id}{node.is_local ? ' (controller)' : ''}{node.agent_version ? ` · ${node.agent_version}` : ''}
                  </div>
                  <div class="text-sm text-body break-all">{tr('App folder')}: <span class="font-mono">{node.base_dir}</span></div>
                </div>
                <StatusPill status={node.status} />
              </div>

              {#if snap}
                <div class="grid grid-cols-3 gap-4 pt-2 text-sm tabular-nums">
                  <div>
                    <div class="text-body-subtle">{tr('CPU ({count} cores)', { count: snap.cpu_cores })}</div>
                    <div class="text-base font-semibold text-heading">{snap.cpu_percent.toFixed(1)}%</div>
                  </div>
                  <div>
                    <div class="text-body-subtle">{tr('Memory')}</div>
                    <div class="text-base font-semibold text-heading">{snap.memory.used_percent.toFixed(1)}%</div>
                    <div class="text-body">
                      {formatBytes(snap.memory.used_bytes)} / {formatBytes(snap.memory.total_bytes)}
                    </div>
                  </div>
                  <div>
                    <div class="text-body-subtle">{tr('Disk / Uptime')}</div>
                    <div class="text-base font-semibold text-heading">{snap.disk_root.used_percent.toFixed(1)}%</div>
                    <div class="text-body">{tr('up {uptime}', { uptime: formatUptime(snap.uptime_seconds) })}</div>
                  </div>
                </div>
              {:else}
                <div class="pt-1 text-sm text-body-subtle">
                  {node.status === 'online'
                    ? tr('Collecting host telemetry...')
                    : tr('Offline. Waiting for outbound agent connection.')}
                </div>
              {/if}
            </div>

            {#if movingId === node.id}
              <form onsubmit={(e) => void handleMove(e, node)} class="p-5 space-y-3 bg-neutral-secondary">
                <label class="block space-y-1.5">
                  <span class="block text-sm font-medium text-heading">{tr('App folder')}</span>
                  <input
                    type="text"
                    bind:value={movedBaseDir}
                    placeholder={panelBaseDir}
                    class="{inputField} w-full font-mono"
                  />
                </label>
                <p class="text-sm text-body">
                  {tr('The agent disconnects and gets a new token. Install it again on that server with the command shown next. Apps keep running, but do not do this during a deployment.')}
                </p>
                <div class="flex items-center gap-2.5">
                  <button type="submit" disabled={busy} class={btn('primary', 'sm')}>
                    {busy ? tr('Saving...') : tr('Change folder')}
                  </button>
                  <button type="button" onclick={() => (movingId = null)} class={btn('secondary', 'sm')}>{tr('Cancel')}</button>
                </div>
              </form>
            {/if}

            <div class="px-5 py-3 bg-neutral-secondary/60 flex flex-wrap items-center justify-between gap-2 text-sm text-body tabular-nums">
              <span>{tr('Last seen:')} {node.last_seen_at ? formatDateTime(node.last_seen_at) : tr('Never')}</span>
              {#if !node.is_local}
                <div class="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    onclick={() => {
                      movingId = node.id;
                      movedBaseDir = node.base_dir;
                    }}
                    class={btn('secondary', 'xs')}
                  >
                    {tr('Change folder')}
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onclick={() => void handleRotate(node)}
                    class={btn('secondary', 'xs')}
                  >
                    {tr('Rotate token')}
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onclick={() => void handleDelete(node)}
                    class={btn('danger-soft', 'xs')}
                  >
                    {tr('Delete')}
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

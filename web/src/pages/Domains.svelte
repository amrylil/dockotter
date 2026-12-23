<script lang="ts">
  import StatusPill from '../components/StatusPill.svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import type {
    DomainItem,
    DomainPreview,
    DomainProvider,
    DomainProviderInfo,
    DomainTLSMode,
    Project,
    SaveDomainProviderPayload,
    Target,
  } from '../lib/types';

  type DomainsView = 'domains' | 'providers';

  let activeView = $state<DomainsView>('domains');
  let loading = $state(true);
  let providers = $state<DomainProviderInfo[]>([]);
  let domains = $state<DomainItem[]>([]);
  let projects = $state<Project[]>([]);

  let error = $state('');
  let notice = $state('');

  // Attach domain form state
  let targetProjectId = $state<string>(''); // "" = Dockotter Panel, otherwise project id
  let targets = $state<Target[]>([]);
  let serverId = $state(0); // target whose tunnel serves the domain, 0 = the panel's own
  let hostname = $state('');
  let targetUrl = $state('http://127.0.0.1:8080');
  let targetUrlTouched = $state(false);
  let selectedProvider = $state<DomainProvider>('cloudflare');
  let tlsMode = $state<DomainTLSMode>('auto');
  let wsEnabled = $state(true);
  let sseEnabled = $state(true);
  let submitting = $state(false);

  // Per-row action state
  let busyDomainId = $state<number | null>(null);
  let forceDeleteId = $state<number | null>(null);
  let previewData = $state<DomainPreview | null>(null);
  let copiedPreview = $state(false);

  // Provider configuration states
  let cfEnabled = $state(false);
  let cfToken = $state('');
  let cfHasToken = $state(false);
  let cfClearToken = $state(false);
  let cfAccountId = $state('');
  let cfTunnelId = $state('');
  let cfZoneId = $state('');

  let caddyEnabled = $state(false);
  let caddySitesDir = $state('');
  let caddyReloadCmd = $state('caddy reload --config /etc/caddy/Caddyfile');
  let caddyAutoReload = $state(false);

  let nginxEnabled = $state(false);
  let nginxSitesDir = $state('');
  let nginxReloadCmd = $state('nginx -t && nginx -s reload');
  let nginxAutoReload = $state(false);
  let nginxCert = $state('');
  let nginxKey = $state('');

  let savingProvider = $state<DomainProvider | ''>('');
  let testingProvider = $state<DomainProvider | ''>('');
  let testFeedback = $state<Record<string, { ok: boolean; message: string }>>({});

  function syncProviderForms(list: DomainProviderInfo[]) {
    for (const p of list) {
      if (p.provider === 'cloudflare') {
        cfEnabled = p.enabled;
        cfHasToken = Boolean(p.has_api_token);
        cfClearToken = false;
        cfToken = '';
        cfAccountId = p.account_id ?? '';
        cfTunnelId = p.tunnel_id ?? '';
        cfZoneId = p.zone_id ?? '';
      } else if (p.provider === 'caddy') {
        caddyEnabled = p.enabled;
        caddySitesDir = p.sites_dir ?? '';
        caddyReloadCmd = p.reload_cmd || 'caddy reload --config /etc/caddy/Caddyfile';
        caddyAutoReload = Boolean(p.auto_reload);
      } else if (p.provider === 'nginx') {
        nginxEnabled = p.enabled;
        nginxSitesDir = p.sites_dir ?? '';
        nginxReloadCmd = p.reload_cmd || 'nginx -t && nginx -s reload';
        nginxAutoReload = Boolean(p.auto_reload);
        nginxCert = p.default_ssl_cert ?? '';
        nginxKey = p.default_ssl_key ?? '';
      }
    }
  }

  async function loadAll(silent = false) {
    if (!silent) loading = true;
    try {
      const [provRes, domRes, projRes] = await Promise.all([
        api.listDomainProviders(),
        api.listDomains(),
        api.listProjects(),
      ]);
      providers = provRes.providers ?? [];
      domains = domRes.domains ?? [];
      projects = projRes.projects ?? [];
      syncProviderForms(providers);

      // Default selectedProvider to first enabled provider if present.
      const firstEnabled = providers.find((p) => p.enabled);
      if (firstEnabled && domains.length === 0) {
        selectedProvider = firstEnabled.provider;
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to load domain settings';
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const qProj = router.queryParam('project');
    if (qProj) {
      targetProjectId = qProj;
      if (!targetUrlTouched) {
        targetUrl = 'http://127.0.0.1:3000';
      }
    }
    const qTab = router.queryParam('view');
    if (qTab === 'providers') {
      activeView = 'providers';
    }
  });

  $effect(() => {
    void loadAll(false);
  });

  $effect(() => {
    const id = targetProjectId;
    targets = [];
    serverId = 0;
    if (!id) return;
    let active = true;
    api
      .listTargets(id)
      .then((res) => {
        if (!active) return;
        targets = res.targets;
        // The primary target, unless its server cannot serve domains yet.
        if (canServe(targets[0])) serverId = targets[0].id;
      })
      .catch((err) => {
        if (active) error = err instanceof Error ? err.message : 'Failed to load targets';
      });
    return () => {
      active = false;
    };
  });

  /** The panel's own tunnel also serves targets on the panel's server. */
  function canServe(t: Target): boolean {
    return t.tunnel_id !== '' || t.node_id === 1;
  }

  let selectedProviderInfo = $derived(providers.find((p) => p.provider === selectedProvider) ?? null);

  function handleTargetChange(val: string) {
    targetProjectId = val;
    if (!targetUrlTouched) {
      targetUrl = val === '' ? 'http://127.0.0.1:8080' : 'http://127.0.0.1:3000';
    }
  }

  async function handleAttachDomain(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    notice = '';
    submitting = true;

    const projNum = targetProjectId ? Number(targetProjectId) : null;
    try {
      const res = await api.createDomain({
        project_id: projNum && Number.isFinite(projNum) ? projNum : null,
        target_id: selectedProvider === 'cloudflare' ? serverId : 0,
        hostname: hostname.trim(),
        provider: selectedProvider,
        target_url: targetUrl.trim(),
        tls_mode: tlsMode,
        websocket_enabled: wsEnabled,
        sse_enabled: sseEnabled,
      });
      hostname = '';
      if (res.sync_error) {
        error = `Domain saved, but sync failed: ${res.sync_error}`;
      } else {
        notice = `Attached and synced ${res.domain.hostname} via ${res.domain.provider}.`;
      }
      await loadAll(true);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to attach domain';
    } finally {
      submitting = false;
    }
  }

  async function handleSync(d: DomainItem) {
    busyDomainId = d.id;
    error = '';
    notice = '';
    try {
      const res = await api.syncDomain(d.id);
      if (res.sync_error) {
        error = `Sync failed for ${d.hostname}: ${res.sync_error}`;
      } else {
        notice = `Synced ${res.domain.hostname} (${res.domain.status}).`;
      }
      await loadAll(true);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Sync failed';
    } finally {
      busyDomainId = null;
    }
  }

  async function handlePreview(d: DomainItem) {
    busyDomainId = d.id;
    error = '';
    try {
      previewData = await api.previewDomain(d.id);
      copiedPreview = false;
    } catch (err) {
      error = err instanceof Error ? err.message : 'Preview failed';
    } finally {
      busyDomainId = null;
    }
  }

  async function handleDelete(d: DomainItem, force = false) {
    busyDomainId = d.id;
    error = '';
    notice = '';
    try {
      await api.deleteDomain(d.id, force);
      forceDeleteId = null;
      notice = `Removed domain ${d.hostname}.`;
      await loadAll(true);
    } catch (err) {
      forceDeleteId = d.id;
      error = err instanceof Error ? err.message : 'Failed to delete domain';
    } finally {
      busyDomainId = null;
    }
  }

  async function saveProvider(provider: DomainProvider) {
    savingProvider = provider;
    error = '';
    notice = '';
    let payload: SaveDomainProviderPayload;
    if (provider === 'cloudflare') {
      payload = {
        enabled: cfEnabled,
        api_token: cfToken.trim() || undefined,
        clear_api_token: cfClearToken || undefined,
        account_id: cfAccountId.trim(),
        tunnel_id: cfTunnelId.trim(),
        zone_id: cfZoneId.trim(),
      };
    } else if (provider === 'caddy') {
      payload = {
        enabled: caddyEnabled,
        sites_dir: caddySitesDir.trim(),
        reload_cmd: caddyReloadCmd.trim(),
        auto_reload: caddyAutoReload,
      };
    } else {
      payload = {
        enabled: nginxEnabled,
        sites_dir: nginxSitesDir.trim(),
        reload_cmd: nginxReloadCmd.trim(),
        auto_reload: nginxAutoReload,
        default_ssl_cert: nginxCert.trim(),
        default_ssl_key: nginxKey.trim(),
      };
    }

    try {
      await api.saveDomainProvider(provider, payload);
      notice = `Saved ${provider} provider settings.`;
      await loadAll(true);
    } catch (err) {
      error = err instanceof Error ? err.message : `Failed to save ${provider} settings`;
    } finally {
      savingProvider = '';
    }
  }

  async function testProvider(provider: DomainProvider) {
    testingProvider = provider;
    try {
      const res = await api.testDomainProvider(provider);
      testFeedback = { ...testFeedback, [provider]: { ok: res.ok, message: res.message } };
    } catch (err) {
      testFeedback = {
        ...testFeedback,
        [provider]: { ok: false, message: err instanceof Error ? err.message : 'Connection test failed' },
      };
    } finally {
      testingProvider = '';
    }
  }

  async function copyPreviewText() {
    if (!previewData) return;
    await navigator.clipboard.writeText(previewData.config_text);
    copiedPreview = true;
    window.setTimeout(() => (copiedPreview = false), 1800);
  }

  function domainHref(d: DomainItem): string {
    return `${d.tls_mode === 'off' ? 'http' : 'https'}://${d.hostname}`;
  }

  const inputCls =
    'w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none';
</script>

<div class="space-y-6">
  <div class="space-y-1">
    <h1>Domains and SSL</h1>
    <p class="text-[14px] text-[var(--ink-secondary)]">
      Attach custom domains to Dockotter Panel or deployed apps using Cloudflare Tunnel, Caddy, or Nginx.
    </p>
  </div>

  <!-- Cloudflare-style full-width underline tabs -->
  <div class="border-b border-[var(--border)] flex items-center gap-6" role="tablist" aria-label="Domain sections">
    <button
      type="button"
      role="tab"
      aria-selected={activeView === 'domains'}
      onclick={() => {
        activeView = 'domains';
        router.setQuery({ view: null }, true);
      }}
      class="-mb-px border-b-2 py-2.5 text-[14px] transition-colors duration-150 {activeView === 'domains'
        ? 'border-[var(--accent)] font-semibold text-[var(--accent)]'
        : 'border-transparent font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
    >
      Attached domains
    </button>
    <button
      type="button"
      role="tab"
      aria-selected={activeView === 'providers'}
      onclick={() => {
        activeView = 'providers';
        router.setQuery({ view: 'providers' }, true);
      }}
      class="-mb-px border-b-2 py-2.5 text-[14px] transition-colors duration-150 {activeView === 'providers'
        ? 'border-[var(--accent)] font-semibold text-[var(--accent)]'
        : 'border-transparent font-medium text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]'}"
    >
      Provider settings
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

  {#if loading}
    <div class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-8 text-center text-[14px] text-[var(--ink-secondary)]">
      Loading domain configuration...
    </div>
  {:else if activeView === 'domains'}
    <!-- Attach domain form -->
    <form
      onsubmit={handleAttachDomain}
      class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-6 space-y-5"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2>Attach new domain</h2>
        {#if selectedProviderInfo && !selectedProviderInfo.enabled}
          <button
            type="button"
            onclick={() => (activeView = 'providers')}
            class="text-[13px] font-medium text-[var(--status-warn-fg)] underline hover:opacity-80"
          >
            Provider "{selectedProvider}" is currently disabled. Configure provider settings.
          </button>
        {/if}
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Target application</span>
          <select
            value={targetProjectId}
            onchange={(e) => handleTargetChange(e.currentTarget.value)}
            class={inputCls}
          >
            <option value="">Dockotter Panel (control plane)</option>
            {#each projects as proj (proj.id)}
              <option value={String(proj.id)}>{proj.name} ({proj.slug})</option>
            {/each}
          </select>
        </label>

        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Hostname *</span>
          <input
            type="text"
            required
            bind:value={hostname}
            placeholder="app.example.com"
            class="{inputCls} font-mono"
          />
        </label>

        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Upstream target URL *</span>
          <input
            type="text"
            required
            value={targetUrl}
            oninput={(e) => {
              targetUrlTouched = true;
              targetUrl = e.currentTarget.value;
            }}
            placeholder="http://127.0.0.1:8080"
            class="{inputCls} font-mono"
          />
        </label>

        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Provider</span>
          <select bind:value={selectedProvider} class={inputCls}>
            <option value="cloudflare">Cloudflare Tunnel + DNS</option>
            <option value="caddy">Caddy Reverse Proxy</option>
            <option value="nginx">Nginx Reverse Proxy</option>
          </select>
        </label>

        {#if selectedProvider === 'cloudflare' && targets.length > 0}
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Tunnel</span>
            <select bind:value={serverId} class={inputCls}>
              {#each targets as t (t.id)}
                <option value={t.id} disabled={!canServe(t)}>{t.name}{canServe(t) ? '' : ' (no tunnel ID set)'}</option>
              {/each}
              <option value={0}>Panel's own tunnel</option>
            </select>
          </label>
          <p class="text-[13px] text-[var(--ink-secondary)] md:col-span-1 lg:col-span-3 self-end lg:pb-2">
            The upstream URL is opened by cloudflared on that server, so
            <code class="font-mono">127.0.0.1</code> means that server. Tunnel IDs are set per server in
            <a
              href="/projects/{targetProjectId}/targets"
              onclick={(e) => {
                e.preventDefault();
                router.navigate(`/projects/${targetProjectId}/targets`);
              }}
              class="font-medium text-[var(--accent)] hover:underline">Targets</a
            >.
          </p>
        {/if}
      </div>

      <div class="flex flex-wrap items-center justify-between gap-4 pt-2 border-t border-[var(--border)]">
        <div class="flex flex-wrap items-center gap-5 text-[13px] text-[var(--ink-primary)]">
          <label class="inline-flex items-center gap-2">
            <span class="text-[var(--ink-secondary)]">TLS mode</span>
            <select
              bind:value={tlsMode}
              class="rounded-md border border-[var(--border)] bg-[var(--bg-page)] px-2.5 py-1 text-[13px] text-[var(--ink-primary)]"
            >
              <option value="auto">Auto HTTPS</option>
              <option value="off">HTTP only</option>
              <option value="custom">Custom certificate</option>
            </select>
          </label>

          <label class="inline-flex items-center gap-2 cursor-pointer">
            <input type="checkbox" bind:checked={wsEnabled} />
            WebSocket upgrades
          </label>

          <label class="inline-flex items-center gap-2 cursor-pointer">
            <input type="checkbox" bind:checked={sseEnabled} />
            SSE unbuffered streaming
          </label>
        </div>

        <button
          type="submit"
          disabled={submitting}
          class="rounded-lg bg-[var(--accent-solid)] px-4 py-2 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
        >
          {submitting ? 'Provisioning...' : 'Attach domain'}
        </button>
      </div>
    </form>

    <!-- Domains table -->
    <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] overflow-hidden">
      <div class="px-5 py-3.5 border-b border-[var(--border)] flex items-center justify-between">
        <h2>Managed domains</h2>
        <span class="text-[13px] text-[var(--ink-muted)] tabular-nums">{domains.length} total</span>
      </div>

      {#if domains.length === 0}
        <div class="p-8 text-center text-[14px] text-[var(--ink-muted)]">
          No domains attached yet. Configure a provider or attach your first domain above.
        </div>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-left border-collapse">
            <thead>
              <tr class="border-b border-[var(--border)] bg-[var(--bg-page)] text-[13px] font-medium text-[var(--ink-secondary)]">
                <th class="px-5 py-2.5">Hostname</th>
                <th class="px-4 py-2.5">Target &amp; upstream</th>
                <th class="px-4 py-2.5">Provider</th>
                <th class="px-4 py-2.5">Status</th>
                <th class="px-5 py-2.5 text-right">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] text-[13px]">
              {#each domains as d (d.id)}
                {@const busy = busyDomainId === d.id}
                <tr class="hover:bg-[var(--bg-page)]/70 transition-colors duration-150">
                  <td class="px-5 py-3.5">
                    <a
                      href={domainHref(d)}
                      target="_blank"
                      rel="noopener noreferrer"
                      class="font-mono text-[14px] font-semibold text-[var(--accent)] hover:underline"
                    >
                      {d.hostname}
                    </a>
                    <div class="text-[13px] text-[var(--ink-secondary)]">
                      TLS: {d.tls_mode}{d.websocket_enabled ? ' · WS' : ''}{d.sse_enabled ? ' · SSE' : ''}
                    </div>
                  </td>
                  <td class="px-4 py-3.5">
                    <div class="font-medium text-[var(--ink-primary)]">{d.target_label}{d.target_name ? `, ${d.target_name}` : ''}</div>
                    <div class="font-mono text-[var(--ink-secondary)]">{d.target_url}</div>
                  </td>
                  <td class="px-4 py-3.5 font-medium text-[var(--ink-primary)]">
                    {d.provider}
                  </td>
                  <td class="px-4 py-3.5 max-w-xs">
                    <StatusPill status={d.status} />
                    {#if d.last_error}
                      <div class="mt-1 text-[13px] text-[var(--status-err-fg)] break-words">{d.last_error}</div>
                    {/if}
                  </td>
                  <td class="px-5 py-3.5 text-right whitespace-nowrap space-x-2">
                    <button
                      type="button"
                      disabled={busy}
                      onclick={() => void handlePreview(d)}
                      class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45 transition-colors duration-150"
                    >
                      Preview
                    </button>
                    <button
                      type="button"
                      disabled={busy}
                      onclick={() => void handleSync(d)}
                      class="rounded-md border border-[var(--accent)]/30 bg-[var(--accent-tint)] px-2.5 py-1 text-[13px] font-medium text-[var(--accent)] hover:bg-[var(--accent-solid)] hover:text-white disabled:opacity-45 transition-colors duration-150"
                    >
                      Re-sync
                    </button>
                    {#if forceDeleteId === d.id}
                      <button
                        type="button"
                        disabled={busy}
                        onclick={() => void handleDelete(d, true)}
                        class="rounded-md bg-[var(--status-err-solid)] px-2.5 py-1 text-[13px] font-semibold text-white hover:bg-[var(--status-err-solid-hover)] disabled:opacity-45 transition-colors duration-150"
                      >
                        Force delete
                      </button>
                    {:else}
                      <button
                        type="button"
                        disabled={busy}
                        onclick={() => void handleDelete(d, false)}
                        class="rounded-md border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-2.5 py-1 text-[13px] font-medium text-[var(--status-err-fg)] hover:opacity-85 disabled:opacity-45 transition-colors duration-150"
                      >
                        Delete
                      </button>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </section>
  {:else}
    <!-- Provider Settings View -->
    <div class="space-y-6 max-w-4xl">
      <!-- Cloudflare Tunnel API -->
      <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-6 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2>Cloudflare Zero Trust Tunnel + DNS</h2>
            <p class="text-[13px] text-[var(--ink-secondary)]">
              Automatically updates cloudflared Tunnel ingress rules and creates proxied CNAME records.
            </p>
          </div>
          <label class="inline-flex items-center gap-2 text-[14px] font-medium text-[var(--ink-primary)] cursor-pointer">
            <input type="checkbox" bind:checked={cfEnabled} />
            Enabled
          </label>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div class="space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">
              API token {cfHasToken ? '(saved, leave empty to keep)' : ''}
            </span>
            <input
              type="password"
              bind:value={cfToken}
              placeholder={cfHasToken ? 'Leave empty to keep stored token' : 'Cloudflare API Bearer token'}
              class={inputCls}
            />
            {#if cfHasToken}
              <label class="inline-flex items-center gap-1.5 text-[13px] text-[var(--ink-secondary)]">
                <input type="checkbox" bind:checked={cfClearToken} />
                Clear stored API token
              </label>
            {/if}
          </div>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Account ID</span>
            <input type="text" bind:value={cfAccountId} placeholder="32-char Cloudflare Account ID" class="{inputCls} font-mono" />
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Tunnel ID</span>
            <input type="text" bind:value={cfTunnelId} placeholder="UUID of cloudflared tunnel" class="{inputCls} font-mono" />
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">DNS Zone ID</span>
            <input type="text" bind:value={cfZoneId} placeholder="32-char Zone ID for your domain" class="{inputCls} font-mono" />
          </label>
        </div>

        {#if testFeedback.cloudflare}
          <div
            class="rounded-lg border px-3.5 py-2 text-[13px] {testFeedback.cloudflare.ok
              ? 'border-[var(--status-ok-border)] bg-[var(--status-ok-bg)] text-[var(--status-ok-fg)]'
              : 'border-[var(--status-err-border)] bg-[var(--status-err-bg)] text-[var(--status-err-fg)]'}"
          >
            {testFeedback.cloudflare.message}
          </div>
        {/if}

        <div class="flex flex-wrap items-center justify-end gap-2.5 pt-2">
          <button
            type="button"
            disabled={testingProvider === 'cloudflare'}
            onclick={() => void testProvider('cloudflare')}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45 transition-colors duration-150"
          >
            {testingProvider === 'cloudflare' ? 'Testing...' : 'Test connection'}
          </button>
          <button
            type="button"
            disabled={savingProvider === 'cloudflare'}
            onclick={() => void saveProvider('cloudflare')}
            class="rounded-lg bg-[var(--accent-solid)] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-45 transition-colors duration-150"
          >
            {savingProvider === 'cloudflare' ? 'Saving...' : 'Save Cloudflare'}
          </button>
        </div>
      </section>

      <!-- Caddy Reverse Proxy -->
      <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-6 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2>Caddy Reverse Proxy</h2>
            <p class="text-[13px] text-[var(--ink-secondary)]">
              Generates Caddy site snippets with automatic Let's Encrypt HTTPS and SSE streaming support.
            </p>
          </div>
          <label class="inline-flex items-center gap-2 text-[14px] font-medium text-[var(--ink-primary)] cursor-pointer">
            <input type="checkbox" bind:checked={caddyEnabled} />
            Enabled
          </label>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Sites directory</span>
            <input type="text" bind:value={caddySitesDir} placeholder="/etc/caddy/conf.d" class="{inputCls} font-mono" />
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Reload command</span>
            <input type="text" bind:value={caddyReloadCmd} class="{inputCls} font-mono" />
          </label>
        </div>

        <label class="inline-flex items-center gap-2 text-[13px] text-[var(--ink-primary)] cursor-pointer">
          <input type="checkbox" bind:checked={caddyAutoReload} />
          Run reload command automatically after writing config (rolls back on error)
        </label>

        {#if testFeedback.caddy}
          <div
            class="rounded-lg border px-3.5 py-2 text-[13px] {testFeedback.caddy.ok
              ? 'border-[var(--status-ok-border)] bg-[var(--status-ok-bg)] text-[var(--status-ok-fg)]'
              : 'border-[var(--status-err-border)] bg-[var(--status-err-bg)] text-[var(--status-err-fg)]'}"
          >
            {testFeedback.caddy.message}
          </div>
        {/if}

        <div class="flex flex-wrap items-center justify-end gap-2.5 pt-2">
          <button
            type="button"
            disabled={testingProvider === 'caddy'}
            onclick={() => void testProvider('caddy')}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45 transition-colors duration-150"
          >
            {testingProvider === 'caddy' ? 'Checking...' : 'Test directory'}
          </button>
          <button
            type="button"
            disabled={savingProvider === 'caddy'}
            onclick={() => void saveProvider('caddy')}
            class="rounded-lg bg-[var(--accent-solid)] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-45 transition-colors duration-150"
          >
            {savingProvider === 'caddy' ? 'Saving...' : 'Save Caddy'}
          </button>
        </div>
      </section>

      <!-- Nginx Reverse Proxy -->
      <section class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-6 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2>Nginx Reverse Proxy</h2>
            <p class="text-[13px] text-[var(--ink-secondary)]">
              Generates Nginx server blocks with WebSocket Upgrade headers and SSE buffering disabled.
            </p>
          </div>
          <label class="inline-flex items-center gap-2 text-[14px] font-medium text-[var(--ink-primary)] cursor-pointer">
            <input type="checkbox" bind:checked={nginxEnabled} />
            Enabled
          </label>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Sites directory</span>
            <input type="text" bind:value={nginxSitesDir} placeholder="/etc/nginx/conf.d" class="{inputCls} font-mono" />
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Reload command</span>
            <input type="text" bind:value={nginxReloadCmd} class="{inputCls} font-mono" />
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Default SSL certificate (for Custom TLS)</span>
            <input type="text" bind:value={nginxCert} placeholder="/etc/ssl/certs/fullchain.pem" class="{inputCls} font-mono" />
          </label>
          <label class="block space-y-1.5">
            <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Default SSL key (for Custom TLS)</span>
            <input type="text" bind:value={nginxKey} placeholder="/etc/ssl/private/privkey.pem" class="{inputCls} font-mono" />
          </label>
        </div>

        <label class="inline-flex items-center gap-2 text-[13px] text-[var(--ink-primary)] cursor-pointer">
          <input type="checkbox" bind:checked={nginxAutoReload} />
          Run reload command automatically after writing config (rolls back on error)
        </label>

        {#if testFeedback.nginx}
          <div
            class="rounded-lg border px-3.5 py-2 text-[13px] {testFeedback.nginx.ok
              ? 'border-[var(--status-ok-border)] bg-[var(--status-ok-bg)] text-[var(--status-ok-fg)]'
              : 'border-[var(--status-err-border)] bg-[var(--status-err-bg)] text-[var(--status-err-fg)]'}"
          >
            {testFeedback.nginx.message}
          </div>
        {/if}

        <div class="flex flex-wrap items-center justify-end gap-2.5 pt-2">
          <button
            type="button"
            disabled={testingProvider === 'nginx'}
            onclick={() => void testProvider('nginx')}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45 transition-colors duration-150"
          >
            {testingProvider === 'nginx' ? 'Checking...' : 'Test directory'}
          </button>
          <button
            type="button"
            disabled={savingProvider === 'nginx'}
            onclick={() => void saveProvider('nginx')}
            class="rounded-lg bg-[var(--accent-solid)] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-45 transition-colors duration-150"
          >
            {savingProvider === 'nginx' ? 'Saving...' : 'Save Nginx'}
          </button>
        </div>
      </section>
    </div>
  {/if}

  <!-- Preview config modal -->
  {#if previewData}
    <div
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
      role="dialog"
      aria-modal="true"
      aria-labelledby="preview-modal-title"
    >
      <div class="w-full max-w-2xl rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] shadow-xl overflow-hidden">
        <div class="flex items-center justify-between px-5 py-4 border-b border-[var(--border)]">
          <div>
            <h2 id="preview-modal-title">Generated {previewData.provider} config</h2>
            {#if previewData.target_path}
              <p class="font-mono text-[13px] text-[var(--ink-secondary)] mt-0.5">{previewData.target_path}</p>
            {/if}
          </div>
          <button
            type="button"
            onclick={() => (previewData = null)}
            class="rounded-md px-2.5 py-1 text-[13px] font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)]"
          >
            Close
          </button>
        </div>
        <div class="p-5">
          <pre class="overflow-x-auto rounded-lg bg-[var(--bg-terminal)] p-4 font-mono text-[13px] text-[#e2e8f0] leading-relaxed">{previewData.config_text}</pre>
        </div>
        <div class="flex justify-end gap-2.5 px-5 py-3.5 border-t border-[var(--border)] bg-[var(--bg-page)]">
          <button
            type="button"
            onclick={() => void copyPreviewText()}
            class="rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] px-3.5 py-2 text-[13px] font-medium text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
          >
            {copiedPreview ? 'Copied' : 'Copy snippet'}
          </button>
          <button
            type="button"
            onclick={() => (previewData = null)}
            class="rounded-lg bg-[var(--accent-solid)] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[var(--accent-hover)] transition-colors duration-150"
          >
            Done
          </button>
        </div>
      </div>
    </div>
  {/if}
</div>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import BrandMark from './BrandMark.svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import { theme } from '../lib/theme.svelte';
  import type { HealthInfo, Project, User } from '../lib/types';

  interface Props {
    user: User;
    onLogout: () => void;
    children: Snippet;
  }

  let { user, onLogout, children }: Props = $props();

  let health = $state<HealthInfo | null>(null);
  let projectsList = $state<Project[]>([]);
  let collapsed = $state(false);
  let mobileOpen = $state(false);

  let jumpQuery = $state('');
  let jumpFocused = $state(false);

  $effect(() => {
    void router.pathname;
    let active = true;
    api
      .getHealth()
      .then((res) => {
        if (active) health = res;
      })
      .catch(() => {
        if (active) health = null;
      });
    api
      .listProjects()
      .then((res) => {
        if (active) projectsList = res.projects ?? [];
      })
      .catch(() => {});
    mobileOpen = false;
    return () => {
      active = false;
    };
  });

  let projectMatch = $derived(router.matchProject());

  let activeProject = $derived(
    projectMatch ? projectsList.find((p) => String(p.id) === projectMatch.id) ?? null : null,
  );

  let breadcrumb = $derived.by(() => {
    if (router.pathname === '/nodes') return 'Cluster nodes';
    if (router.pathname === '/registries') return 'Registries';
    if (router.pathname === '/domains') return 'Domains & SSL';
    if (router.pathname === '/projects/new') return 'Add a project';
    if (projectMatch) {
      const subLabel: Record<string, string> = {
        detail: 'Overview',
        logs: 'Live logs',
        targets: 'Targets',
        env: 'Env vault',
        settings: 'Settings',
      };
      const projLabel = activeProject ? activeProject.name : `Project #${projectMatch.id}`;
      return `${projLabel} / ${subLabel[projectMatch.subpage] ?? 'Overview'}`;
    }
    return 'Account Home';
  });

  interface JumpItem {
    label: string;
    hint: string;
    path: string;
  }

  let jumpResults = $derived.by(() => {
    const q = jumpQuery.trim().toLowerCase();
    const baseRoutes: JumpItem[] = [
      { label: 'Overview', hint: 'Account Home', path: '/' },
      { label: 'Cluster nodes', hint: 'Hosts & WebSocket agents', path: '/nodes' },
      { label: 'Registries', hint: 'GHCR, Docker Hub, custom', path: '/registries' },
      { label: 'Domains & SSL', hint: 'Cloudflare, Caddy, Nginx', path: '/domains' },
      { label: 'Add a project', hint: 'Create Compose stack', path: '/projects/new' },
    ];
    const projRoutes: JumpItem[] = projectsList.map((p) => ({
      label: p.name,
      hint: `${p.slug} / ${p.deploy_mode}`,
      path: `/projects/${p.id}`,
    }));
    const all = [...projRoutes, ...baseRoutes];
    if (!q) return all.slice(0, 7);
    return all
      .filter((item) => item.label.toLowerCase().includes(q) || item.hint.toLowerCase().includes(q))
      .slice(0, 8);
  });

  function go(e: MouseEvent, path: string) {
    e.preventDefault();
    mobileOpen = false;
    jumpFocused = false;
    jumpQuery = '';
    router.navigate(path);
  }

  function jumpTo(path: string) {
    jumpFocused = false;
    jumpQuery = '';
    router.navigate(path);
  }

  async function handleLogout() {
    try {
      await api.logout();
    } finally {
      onLogout();
      router.navigate('/login', true);
    }
  }

  function isPrimaryActive(path: string): boolean {
    if (path === '/') {
      return router.pathname === '/' || router.pathname === '';
    }
    if (path === '/projects/new') {
      return router.pathname === '/projects/new';
    }
    return router.pathname.startsWith(path);
  }
</script>

{#snippet railContent(isCollapsed: boolean)}
  <div class="flex h-full flex-col justify-between bg-[var(--bg-sidebar)] border-r border-[var(--border)] select-none">
    <div class="flex-1 overflow-y-auto py-3 px-2.5 space-y-1">
      {#if projectMatch}
        <!-- Zone Context Switch (Project Sidebar like Cloudflare Zone menu) -->
        <a
          href="/"
          onclick={(e) => go(e, '/')}
          title="Back to all projects"
          class="flex items-center gap-2 rounded-md px-2.5 py-2 text-[13px] font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
            <path d="m15 18-6-6 6-6" />
          </svg>
          {#if !isCollapsed}
            <span class="truncate">All projects</span>
          {/if}
        </a>

        {#if !isCollapsed}
          <div class="px-2.5 pt-2 pb-1.5 border-b border-[var(--border)] mb-2">
            <div class="text-[14px] font-semibold text-[var(--ink-primary)] truncate">
              {activeProject ? activeProject.name : `Project #${projectMatch.id}`}
            </div>
            {#if activeProject}
              <div class="font-mono text-[13px] text-[var(--ink-muted)] truncate">{activeProject.slug}</div>
            {/if}
          </div>
        {/if}

        <nav class="space-y-0.5" aria-label="Project navigation">
          {#each [
            { sub: 'detail', label: 'Overview', href: `/projects/${projectMatch.id}` },
            { sub: 'logs', label: 'Live logs', href: `/projects/${projectMatch.id}/logs` },
            { sub: 'targets', label: 'Targets', href: `/projects/${projectMatch.id}/targets` },
            { sub: 'env', label: 'Env vault', href: `/projects/${projectMatch.id}/env` },
            { sub: 'settings', label: 'Settings', href: `/projects/${projectMatch.id}/settings` },
          ] as item (item.sub)}
            {@const active = projectMatch.subpage === item.sub}
            <a
              href={item.href}
              onclick={(e) => go(e, item.href)}
              title={item.label}
              class="relative flex items-center gap-2.5 rounded-md px-2.5 py-2 text-[14px] transition-colors duration-150 {active
                ? 'bg-[var(--accent-tint)] font-semibold text-[var(--accent)]'
                : 'font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]'}"
            >
              {#if active}
                <span class="absolute left-0 top-1.5 bottom-1.5 w-[3px] rounded-r bg-[var(--accent)]"></span>
              {/if}
              {#if item.sub === 'detail'}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z" />
                  <path d="m3.3 7 8.7 5 8.7-5M12 22V12" />
                </svg>
              {:else if item.sub === 'logs'}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <polyline points="4 17 10 11 4 5" />
                  <line x1="12" x2="20" y1="19" y2="19" />
                </svg>
              {:else if item.sub === 'targets'}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <circle cx="12" cy="5" r="3" />
                  <circle cx="5" cy="19" r="3" />
                  <circle cx="19" cy="19" r="3" />
                  <path d="M12 8v4M5 16v-1a3 3 0 0 1 3-3h8a3 3 0 0 1 3 3v1" />
                </svg>
              {:else if item.sub === 'env'}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <circle cx="7.5" cy="15.5" r="5.5" />
                  <path d="m21 2-9.6 9.6M15.5 7.5l3 3L22 7l-3-3" />
                </svg>
              {:else}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <circle cx="12" cy="12" r="3" />
                  <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.77 1 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" />
                </svg>
              {/if}
              {#if !isCollapsed}
                <span class="truncate">{item.label}</span>
              {/if}
            </a>
          {/each}

          <a
            href="/domains?project={projectMatch.id}"
            onclick={(e) => go(e, `/domains?project=${projectMatch!.id}`)}
            title="Project domains"
            class="flex items-center gap-2.5 rounded-md px-2.5 py-2 text-[14px] font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
          >
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
              <circle cx="12" cy="12" r="10" />
              <path d="M2 12h20M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z" />
            </svg>
            {#if !isCollapsed}
              <span class="truncate">Domains</span>
            {/if}
          </a>
        </nav>

        <div class="pt-3 mt-3 border-t border-[var(--border)] space-y-0.5">
          <a
            href="/nodes"
            onclick={(e) => go(e, '/nodes')}
            title="Cluster nodes"
            class="flex items-center gap-2.5 rounded-md px-2.5 py-2 text-[13px] font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
              <rect x="2" y="3" width="20" height="7" rx="2" />
              <rect x="2" y="14" width="20" height="7" rx="2" />
              <path d="M6 6.5h.01M6 17.5h.01" />
            </svg>
            {#if !isCollapsed}
              <span class="truncate">Cluster nodes</span>
            {/if}
          </a>
        </div>
      {:else}
        <!-- Primary Account Navigation -->
        <nav class="space-y-0.5" aria-label="Account navigation">
          {#each [
            { path: '/', label: 'Overview' },
            { path: '/nodes', label: 'Cluster nodes' },
            { path: '/registries', label: 'Registries' },
            { path: '/domains', label: 'Domains & SSL' },
            { path: '/projects/new', label: 'Add a project' },
          ] as item (item.path)}
            {@const active = isPrimaryActive(item.path)}
            <a
              href={item.path}
              onclick={(e) => go(e, item.path)}
              title={item.label}
              class="relative flex items-center gap-2.5 rounded-md px-2.5 py-2 text-[14px] transition-colors duration-150 {active
                ? 'bg-[var(--accent-tint)] font-semibold text-[var(--accent)]'
                : 'font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)]'}"
            >
              {#if active}
                <span class="absolute left-0 top-1.5 bottom-1.5 w-[3px] rounded-r bg-[var(--accent)]"></span>
              {/if}
              {#if item.path === '/'}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <rect x="3" y="3" width="7" height="9" rx="1" />
                  <rect x="14" y="3" width="7" height="5" rx="1" />
                  <rect x="14" y="12" width="7" height="9" rx="1" />
                  <rect x="3" y="16" width="7" height="5" rx="1" />
                </svg>
              {:else if item.path === '/nodes'}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <rect x="2" y="3" width="20" height="7" rx="2" />
                  <rect x="2" y="14" width="20" height="7" rx="2" />
                  <path d="M6 6.5h.01M6 17.5h.01" />
                </svg>
              {:else if item.path === '/registries'}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <ellipse cx="12" cy="5" rx="8" ry="3" />
                  <path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5" />
                  <path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3" />
                </svg>
              {:else if item.path === '/domains'}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <circle cx="12" cy="12" r="10" />
                  <path d="M2 12h20M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z" />
                </svg>
              {:else}
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
                  <path d="M12 5v14M5 12h14" />
                </svg>
              {/if}
              {#if !isCollapsed}
                <span class="truncate">{item.label}</span>
              {/if}
            </a>
          {/each}
        </nav>
      {/if}
    </div>

    <!-- Bottom collapse toggle & status -->
    <div class="border-t border-[var(--border)] p-2.5 space-y-2">
      {#if !isCollapsed}
        <div class="px-2 py-1 text-[13px] text-[var(--ink-muted)] tabular-nums flex items-center justify-between">
          <span>Dockotter</span>
          <span class="font-mono">{health?.version ?? 'dev'}</span>
        </div>
      {/if}
      <button
        type="button"
        onclick={() => (collapsed = !collapsed)}
        title={isCollapsed ? 'Expand sidebar' : 'Collapse sidebar'}
        class="hidden lg:flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-[13px] font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="shrink-0">
          {#if isCollapsed}
            <path d="m9 18 6-6-6-6" />
          {:else}
            <path d="m15 18-6-6 6-6" />
          {/if}
        </svg>
        {#if !isCollapsed}
          <span>Collapse sidebar</span>
        {/if}
      </button>
    </div>
  </div>
{/snippet}

<div class="min-h-screen flex flex-col bg-[var(--bg-page)] text-[var(--ink-primary)]">
  <!-- Full-width Cloudflare-style Top Utility Bar -->
  <header class="sticky top-0 z-40 h-14 border-b border-[var(--border)] bg-[var(--bg-surface)] px-4 sm:px-5 flex items-center justify-between gap-4">
    <div class="flex items-center gap-3 min-w-0">
      <button
        type="button"
        onclick={() => (mobileOpen = !mobileOpen)}
        aria-label="Toggle navigation menu"
        class="lg:hidden inline-flex items-center justify-center rounded-md border border-[var(--border)] p-1.5 text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
      >
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
          <path d="M4 7h16M4 12h16M4 17h16" />
        </svg>
      </button>

      <a href="/" onclick={(e) => go(e, '/')} class="flex items-center gap-2 shrink-0">
        <BrandMark variant={theme.isDark ? 'dark' : 'light'} size={24} />
        <span class="text-[18px] font-bold tracking-[-0.03em] text-[var(--ink-primary)]">Dockotter</span>
      </a>

      <span class="hidden sm:inline-block h-4 w-px bg-[var(--border)]" aria-hidden="true"></span>
      <span class="hidden sm:inline-block truncate text-[14px] font-medium text-[var(--ink-secondary)]">
        {breadcrumb}
      </span>
    </div>

    <!-- Quick Jump Search -->
    <div class="relative hidden md:block w-64 lg:w-80">
      <div class="relative">
        <svg
          width="15"
          height="15"
          viewBox="0 0 24 24"
          fill="none"
          stroke="var(--ink-muted)"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
          class="absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
        >
          <circle cx="11" cy="11" r="8" />
          <path d="m21 21-4.3-4.3" />
        </svg>
        <input
          type="text"
          bind:value={jumpQuery}
          onfocus={() => (jumpFocused = true)}
          onblur={() => window.setTimeout(() => (jumpFocused = false), 150)}
          placeholder="Quick jump to project or page..."
          class="w-full rounded-md border border-[var(--border)] bg-[var(--bg-page)] pl-9 pr-3 py-1.5 text-[13px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
        />
      </div>

      {#if jumpFocused && jumpResults.length > 0}
        <div class="absolute left-0 right-0 mt-1.5 rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] shadow-lg py-1 z-50">
          {#each jumpResults as item (item.path)}
            <button
              type="button"
              onmousedown={(e) => {
                e.preventDefault();
                jumpTo(item.path);
              }}
              class="w-full px-3 py-2 text-left flex items-center justify-between gap-2 hover:bg-[var(--bg-subtle)] transition-colors duration-150"
            >
              <span class="text-[13px] font-medium text-[var(--ink-primary)] truncate">{item.label}</span>
              <span class="text-[13px] text-[var(--ink-muted)] truncate">{item.hint}</span>
            </button>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Account controls -->
    <div class="flex items-center gap-2.5 sm:gap-3 shrink-0 text-[13px]">
      <span class="hidden sm:inline-flex items-center gap-1.5 text-[var(--ink-secondary)] tabular-nums">
        <span
          class="h-2 w-2 rounded-full"
          style="background-color: {health?.status === 'ok' ? 'var(--status-ok-dot)' : 'var(--status-idle-dot)'};"
        ></span>
        {health?.status === 'ok' ? 'Online' : 'Checking'}
      </span>
      <span class="hidden sm:inline-block h-3.5 w-px bg-[var(--border)]" aria-hidden="true"></span>
      <button
        type="button"
        onclick={() => theme.toggle()}
        aria-label={theme.isDark ? 'Switch to light mode' : 'Switch to dark mode'}
        title={theme.isDark ? 'Switch to light mode' : 'Switch to dark mode'}
        class="inline-flex items-center justify-center rounded-md border border-[var(--border)] bg-[var(--bg-surface)] p-1.5 text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
      >
        {#if theme.isDark}
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
          </svg>
        {:else}
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
          </svg>
        {/if}
      </button>
      <span class="hidden sm:inline-block font-medium text-[var(--ink-primary)]">{user.username}</span>
      <button
        type="button"
        onclick={handleLogout}
        class="rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[13px] font-medium text-[var(--ink-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--ink-primary)] transition-colors duration-150"
      >
        Sign out
      </button>
    </div>
  </header>

  <!-- Body: Light Collapsible Rail + Main Workspace -->
  <div class="flex-1 flex min-h-0">
    <aside class="hidden lg:block shrink-0 sticky top-14 h-[calc(100vh-3.5rem)] transition-[width] duration-150 {collapsed ? 'w-16' : 'w-60'}">
      {@render railContent(collapsed)}
    </aside>

    {#if mobileOpen}
      <div class="fixed inset-0 top-14 z-50 flex lg:hidden">
        <button
          type="button"
          aria-label="Close navigation menu"
          onclick={() => (mobileOpen = false)}
          class="fixed inset-0 top-14 bg-black/50"
        ></button>
        <aside class="relative z-10 w-64 h-full">
          {@render railContent(false)}
        </aside>
      </div>
    {/if}

    <main class="flex-1 min-w-0 px-4 sm:px-6 lg:px-8 py-6 max-w-[1320px] w-full mx-auto">
      {@render children()}
    </main>
  </div>
</div>

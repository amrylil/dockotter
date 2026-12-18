<script lang="ts">
  import type { Snippet } from 'svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import type { HealthInfo, User } from '../lib/types';

  interface Props {
    user: User;
    onLogout: () => void;
    children: Snippet;
  }

  let { user, onLogout, children }: Props = $props();

  let health = $state<HealthInfo | null>(null);
  let mobileOpen = $state(false);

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
    mobileOpen = false;
    return () => {
      active = false;
    };
  });

  let projectMatch = $derived(router.matchProject());

  let breadcrumb = $derived.by(() => {
    if (router.pathname === '/nodes') return 'Cluster nodes';
    if (router.pathname === '/domains') return 'Domains';
    if (router.pathname === '/projects/new') return 'New project';
    if (projectMatch) {
      const subLabel: Record<string, string> = {
        detail: 'Overview',
        logs: 'Unified logs',
        env: 'Env vault',
        settings: 'Settings',
      };
      return `Projects / #${projectMatch.id} / ${subLabel[projectMatch.subpage] ?? 'Overview'}`;
    }
    return 'Dashboard';
  });

  function go(e: MouseEvent, path: string) {
    e.preventDefault();
    mobileOpen = false;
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

{#snippet sidebarBody()}
  <div class="flex h-full flex-col justify-between bg-[#0f172a] text-[#e2e8f0] border-r border-[#1e293b]">
    <div class="flex-1 overflow-y-auto">
      <!-- Brand header -->
      <div class="flex items-center justify-between px-4 h-14 border-b border-[#1e293b]">
        <a href="/" onclick={(e) => go(e, '/')} class="flex items-center gap-2.5">
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" aria-hidden="true" class="shrink-0">
            <rect x="2" y="2" width="20" height="20" rx="5" fill="#2563eb" />
            <path
              d="M7 14.5h10M8.5 10.5h3v4h-3v-4Zm4-3h3v7h-3v-7Z"
              stroke="#ffffff"
              stroke-width="1.6"
              stroke-linejoin="round"
            />
          </svg>
          <div>
            <div class="text-[17px] font-bold tracking-[-0.03em] text-white leading-tight">DockPilot</div>
            <div class="text-[13px] text-[#94a3b8] leading-tight">Control panel</div>
          </div>
        </a>
        <button
          type="button"
          onclick={() => (mobileOpen = false)}
          aria-label="Close navigation drawer"
          class="lg:hidden rounded-md p-1 text-[#94a3b8] hover:text-white transition-colors duration-150"
        >
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
      </div>

      <!-- Primary Admin Navigation -->
      <nav class="p-3 space-y-1" aria-label="Sidebar navigation">
        <a
          href="/"
          onclick={(e) => go(e, '/')}
          class="relative flex items-center gap-2.5 rounded-lg px-3 py-2 text-[14px] font-medium transition-colors duration-150 {isPrimaryActive('/')
            ? 'bg-[#1e293b] text-white'
            : 'text-[#94a3b8] hover:bg-[#1e293b]/60 hover:text-white'}"
        >
          {#if isPrimaryActive('/')}
            <span class="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-[#3b82f6]"></span>
          {/if}
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="3" y="3" width="7" height="9" rx="1" />
            <rect x="14" y="3" width="7" height="5" rx="1" />
            <rect x="14" y="12" width="7" height="9" rx="1" />
            <rect x="3" y="16" width="7" height="5" rx="1" />
          </svg>
          Dashboard
        </a>

        <a
          href="/nodes"
          onclick={(e) => go(e, '/nodes')}
          class="relative flex items-center gap-2.5 rounded-lg px-3 py-2 text-[14px] font-medium transition-colors duration-150 {isPrimaryActive('/nodes')
            ? 'bg-[#1e293b] text-white'
            : 'text-[#94a3b8] hover:bg-[#1e293b]/60 hover:text-white'}"
        >
          {#if isPrimaryActive('/nodes')}
            <span class="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-[#3b82f6]"></span>
          {/if}
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="2" y="3" width="20" height="7" rx="2" />
            <rect x="2" y="14" width="20" height="7" rx="2" />
            <path d="M6 6.5h.01M6 17.5h.01" />
          </svg>
          Cluster nodes
        </a>

        <a
          href="/domains"
          onclick={(e) => go(e, '/domains')}
          class="relative flex items-center gap-2.5 rounded-lg px-3 py-2 text-[14px] font-medium transition-colors duration-150 {isPrimaryActive('/domains')
            ? 'bg-[#1e293b] text-white'
            : 'text-[#94a3b8] hover:bg-[#1e293b]/60 hover:text-white'}"
        >
          {#if isPrimaryActive('/domains')}
            <span class="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-[#3b82f6]"></span>
          {/if}
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="10" />
            <path d="M2 12h20M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z" />
          </svg>
          Domains
        </a>

        <a
          href="/projects/new"
          onclick={(e) => go(e, '/projects/new')}
          class="relative flex items-center gap-2.5 rounded-lg px-3 py-2 text-[14px] font-medium transition-colors duration-150 {isPrimaryActive('/projects/new')
            ? 'bg-[#1e293b] text-white'
            : 'text-[#94a3b8] hover:bg-[#1e293b]/60 hover:text-white'}"
        >
          {#if isPrimaryActive('/projects/new')}
            <span class="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-[#3b82f6]"></span>
          {/if}
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M12 5v14M5 12h14" />
          </svg>
          New project
        </a>

        <!-- Contextual Project Group -->
        {#if projectMatch}
          <div class="pt-4 mt-4 border-t border-[#1e293b] space-y-1">
            <div class="px-3 pb-1 text-[13px] font-medium text-[#94a3b8]">
              Project #{projectMatch.id}
            </div>

            <a
              href="/projects/{projectMatch.id}"
              onclick={(e) => go(e, `/projects/${projectMatch!.id}`)}
              class="relative flex items-center gap-2.5 rounded-lg px-3 py-2 text-[14px] font-medium transition-colors duration-150 {projectMatch.subpage === 'detail'
                ? 'bg-[#1e293b] text-white'
                : 'text-[#94a3b8] hover:bg-[#1e293b]/60 hover:text-white'}"
            >
              {#if projectMatch.subpage === 'detail'}
                <span class="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-[#3b82f6]"></span>
              {/if}
              <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z" />
                <path d="m3.3 7 8.7 5 8.7-5M12 22V12" />
              </svg>
              Overview &amp; deploys
            </a>

            <a
              href="/projects/{projectMatch.id}/logs"
              onclick={(e) => go(e, `/projects/${projectMatch!.id}/logs`)}
              class="relative flex items-center gap-2.5 rounded-lg px-3 py-2 text-[14px] font-medium transition-colors duration-150 {projectMatch.subpage === 'logs'
                ? 'bg-[#1e293b] text-white'
                : 'text-[#94a3b8] hover:bg-[#1e293b]/60 hover:text-white'}"
            >
              {#if projectMatch.subpage === 'logs'}
                <span class="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-[#3b82f6]"></span>
              {/if}
              <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <polyline points="4 17 10 11 4 5" />
                <line x1="12" x2="20" y1="19" y2="19" />
              </svg>
              Unified logs
            </a>

            <a
              href="/projects/{projectMatch.id}/env"
              onclick={(e) => go(e, `/projects/${projectMatch!.id}/env`)}
              class="relative flex items-center gap-2.5 rounded-lg px-3 py-2 text-[14px] font-medium transition-colors duration-150 {projectMatch.subpage === 'env'
                ? 'bg-[#1e293b] text-white'
                : 'text-[#94a3b8] hover:bg-[#1e293b]/60 hover:text-white'}"
            >
              {#if projectMatch.subpage === 'env'}
                <span class="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-[#3b82f6]"></span>
              {/if}
              <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <circle cx="7.5" cy="15.5" r="5.5" />
                <path d="m21 2-9.6 9.6M15.5 7.5l3 3L22 7l-3-3" />
              </svg>
              Env vault
            </a>

            <a
              href="/projects/{projectMatch.id}/settings"
              onclick={(e) => go(e, `/projects/${projectMatch!.id}/settings`)}
              class="relative flex items-center gap-2.5 rounded-lg px-3 py-2 text-[14px] font-medium transition-colors duration-150 {projectMatch.subpage === 'settings'
                ? 'bg-[#1e293b] text-white'
                : 'text-[#94a3b8] hover:bg-[#1e293b]/60 hover:text-white'}"
            >
              {#if projectMatch.subpage === 'settings'}
                <span class="absolute left-0 top-1.5 bottom-1.5 w-1 rounded-r bg-[#3b82f6]"></span>
              {/if}
              <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <circle cx="12" cy="12" r="3" />
                <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.77 1 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" />
              </svg>
              Settings
            </a>
          </div>
        {/if}
      </nav>
    </div>

    <!-- Sidebar footer -->
    <div class="p-3.5 border-t border-[#1e293b] space-y-3">
      <div class="rounded-lg bg-[#162033] border border-[#1e293b] px-3 py-2 text-[13px] space-y-0.5">
        <div class="flex items-center justify-between gap-2">
          <span class="inline-flex items-center gap-1.5 text-[#e2e8f0] font-medium">
            <span
              class="h-2 w-2 rounded-full"
              style="background-color: {health?.status === 'ok' ? '#34d399' : '#94a3b8'};"
            ></span>
            {health?.status === 'ok' ? 'Controller online' : 'Checking host'}
          </span>
          <span class="font-mono text-[#93c5fd] tabular-nums">{health?.version ?? 'dev'}</span>
        </div>
        {#if health?.commit && health.commit !== 'none'}
          <div class="font-mono text-[13px] text-[#94a3b8]">commit {health.commit}</div>
        {/if}
      </div>

      <div class="flex items-center justify-between gap-2 px-1">
        <div class="flex items-center gap-2.5 min-w-0">
          <div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[#1e293b] text-[13px] font-semibold text-white">
            {user.username.slice(0, 1).toUpperCase()}
          </div>
          <div class="min-w-0">
            <div class="truncate text-[13px] font-medium text-white">{user.username}</div>
            <div class="text-[13px] text-[#94a3b8]">{user.role}</div>
          </div>
        </div>
        <button
          type="button"
          onclick={handleLogout}
          title="Sign out"
          aria-label="Sign out"
          class="rounded-md px-2.5 py-1 text-[13px] font-medium text-[#cbd5e1] hover:bg-[#1e293b] hover:text-white transition-colors duration-150"
        >
          Sign out
        </button>
      </div>
    </div>
  </div>
{/snippet}

<div class="min-h-screen flex bg-[var(--bg-page)] text-[var(--ink-primary)]">
  <!-- Persistent Desktop Admin Sidebar -->
  <aside class="hidden lg:block w-64 shrink-0 sticky top-0 h-screen">
    {@render sidebarBody()}
  </aside>

  <!-- Mobile Sidebar Drawer -->
  {#if mobileOpen}
    <div class="fixed inset-0 z-50 flex lg:hidden">
      <button
        type="button"
        aria-label="Dismiss navigation overlay"
        onclick={() => (mobileOpen = false)}
        class="fixed inset-0 bg-[#0f172a]/50"
      ></button>
      <aside class="relative z-10 w-64 h-full">
        {@render sidebarBody()}
      </aside>
    </div>
  {/if}

  <!-- Right Workspace Column -->
  <div class="flex-1 flex flex-col min-w-0">
    <!-- Compact Admin Top Bar -->
    <header class="sticky top-0 z-30 flex h-14 items-center justify-between gap-4 border-b border-[var(--border)] bg-[var(--bg-surface)]/95 backdrop-blur-xs px-4 sm:px-6 lg:px-8">
      <div class="flex items-center gap-3 min-w-0">
        <button
          type="button"
          onclick={() => (mobileOpen = true)}
          aria-label="Open navigation menu"
          class="lg:hidden inline-flex items-center justify-center rounded-md border border-[var(--border)] p-1.5 text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] transition-colors duration-150"
        >
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
            <path d="M4 7h16M4 12h16M4 17h16" />
          </svg>
        </button>

        <div class="truncate text-[14px] font-medium text-[var(--ink-secondary)]">
          {breadcrumb}
        </div>
      </div>

      <div class="flex items-center gap-3 shrink-0">
        {#if router.pathname !== '/projects/new'}
          <a
            href="/projects/new"
            onclick={(e) => go(e, '/projects/new')}
            class="hidden sm:inline-flex items-center rounded-lg bg-[var(--accent)] px-3 py-1.5 text-[13px] font-semibold text-white hover:bg-[var(--accent-hover)] transition-colors duration-150"
          >
            New project
          </a>
        {/if}
        <span class="hidden sm:inline-flex items-center gap-1.5 text-[13px] text-[var(--ink-secondary)] tabular-nums">
          <span
            class="h-2 w-2 rounded-full"
            style="background-color: {health?.status === 'ok' ? '#0e7c47' : '#94a3b8'};"
          ></span>
          {health?.version ?? 'dev'}
        </span>
      </div>
    </header>

    <main class="flex-1 px-4 sm:px-6 lg:px-8 py-6 max-w-7xl w-full mx-auto">
      {@render children()}
    </main>
  </div>
</div>

<script lang="ts">
  import { tick, type Snippet } from 'svelte';
  import Drawer from 'flowbite/lib/esm/components/drawer';
  import BrandMark from './BrandMark.svelte';
  import Icon, { type IconName } from './Icon.svelte';
  import LanguageSwitch from './LanguageSwitch.svelte';
  import { api } from '../lib/api';
  import { tr } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import { theme } from '../lib/theme.svelte';
  import type { HealthInfo, Project, User } from '../lib/types';

  interface Props {
    user: User;
    onLogout: () => void;
    children: Snippet;
  }

  interface NavItem {
    label: string;
    href: string;
    icon: IconName;
    active: boolean;
  }

  let { user, onLogout, children }: Props = $props();

  let health = $state<HealthInfo | null>(null);
  let projectsList = $state<Project[]>([]);
  let collapsed = $state(false);

  let sidebar: HTMLElement;
  let menuButton: HTMLButtonElement;
  let drawer: Drawer | null = null;
  let drawerOpen = $state(false);

  let jumpQuery = $state('');
  let jumpFocused = $state(false);
  let jumpIndex = $state(0);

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
    closeDrawer();
    return () => {
      active = false;
    };
  });

  // Below the sm breakpoint the sidebar is a Flowbite drawer; above it, it is always visible.
  $effect(() => {
    const desktop = window.matchMedia('(min-width: 40rem)');

    // Flowbite marks a closed drawer aria-hidden even where the sidebar is visible, and leaves its links focusable.
    // It asks the drawer, not drawerOpen: reading that state here would rebuild the drawer whenever it opens.
    const syncAccess = () => {
      const hidden = !desktop.matches && !instance.isVisible();
      sidebar.inert = hidden;
      if (hidden) sidebar.setAttribute('aria-hidden', 'true');
      else sidebar.removeAttribute('aria-hidden');
    };

    const instance = new Drawer(sidebar, {
      backdropClasses: 'bg-dark-backdrop/70 fixed inset-0 z-30',
      onShow: () => {
        drawerOpen = true;
        syncAccess();
        sidebar.querySelector<HTMLElement>('a, button')?.focus();
      },
      onHide: () => {
        drawerOpen = false;
        syncAccess();
        // The button is inert until the state above is rendered.
        void tick().then(() => menuButton?.focus());
      },
    });
    drawer = instance;
    syncAccess();

    const onBreakpoint = () => {
      closeDrawer();
      syncAccess();
    };
    desktop.addEventListener('change', onBreakpoint);
    return () => {
      desktop.removeEventListener('change', onBreakpoint);
      drawer = null;
      if (instance.isVisible()) instance.hide();
      instance.destroyAndRemoveInstance();
    };
  });

  function closeDrawer() {
    if (drawer?.isVisible()) drawer.hide();
  }

  let projectMatch = $derived(router.matchProject());

  let activeProject = $derived(
    projectMatch ? projectsList.find((p) => String(p.id) === projectMatch.id) ?? null : null,
  );

  let projectName = $derived(activeProject?.name ?? (projectMatch ? `${tr('Project')} #${projectMatch.id}` : ''));

  let navItems = $derived.by((): NavItem[] => {
    const path = router.pathname;
    if (projectMatch) {
      const base = `/projects/${projectMatch.id}`;
      const sub = projectMatch.subpage;
      return [
        { label: tr('Overview'), href: base, icon: 'chart-pie', active: sub === 'detail' },
        { label: tr('Live logs'), href: `${base}/logs`, icon: 'terminal', active: sub === 'logs' },
        { label: tr('Targets'), href: `${base}/targets`, icon: 'share-nodes', active: sub === 'targets' },
        { label: tr('Env vault'), href: `${base}/env`, icon: 'lock', active: sub === 'env' },
        { label: tr('Settings'), href: `${base}/settings`, icon: 'cog', active: sub === 'settings' },
        { label: tr('Domains'), href: `/domains?project=${projectMatch.id}`, icon: 'globe', active: false },
      ];
    }
    return [
      { label: tr('Overview'), href: '/', icon: 'chart-pie', active: path === '/' || path === '' },
      { label: tr('Cluster nodes'), href: '/nodes', icon: 'server', active: path.startsWith('/nodes') },
      { label: tr('Registries'), href: '/registries', icon: 'database', active: path.startsWith('/registries') },
      { label: tr('Domains & SSL'), href: '/domains', icon: 'globe', active: path.startsWith('/domains') },
      { label: tr('Backup'), href: '/backup', icon: 'download', active: path === '/backup' },
      { label: tr('Add a project'), href: '/projects/new', icon: 'circle-plus', active: path === '/projects/new' },
    ];
  });

  let onAccount = $derived(router.pathname === '/account');
  let pageTitle = $derived(
    onAccount ? tr('Account') : (navItems.find((item) => item.active)?.label ?? tr('Overview')),
  );

  interface JumpItem {
    label: string;
    hint: string;
    path: string;
  }

  let jumpResults = $derived.by(() => {
    const q = jumpQuery.trim().toLowerCase();
    const baseRoutes: JumpItem[] = [
      { label: tr('Overview'), hint: tr('Account Home'), path: '/' },
      { label: tr('Cluster nodes'), hint: tr('Hosts & WebSocket agents'), path: '/nodes' },
      { label: tr('Registries'), hint: tr('GHCR, Docker Hub, custom'), path: '/registries' },
      { label: tr('Domains & SSL'), hint: tr('Cloudflare, Caddy, Nginx'), path: '/domains' },
      { label: tr('Add a project'), hint: tr('Create Compose stack'), path: '/projects/new' },
      { label: tr('Backup'), hint: tr('Download or restore panel data'), path: '/backup' },
      { label: tr('Account'), hint: tr('Change password'), path: '/account' },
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

  let jumpOpen = $derived(jumpFocused && jumpResults.length > 0);

  function go(e: MouseEvent, path: string) {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    closeDrawer();
    router.navigate(path);
  }

  function jumpTo(path: string) {
    jumpFocused = false;
    jumpQuery = '';
    router.navigate(path);
  }

  function handleJumpKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      jumpFocused = false;
      return;
    }
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      jumpFocused = true;
      const count = jumpResults.length;
      if (count > 0) jumpIndex = (jumpIndex + (e.key === 'ArrowDown' ? 1 : count - 1)) % count;
      return;
    }
    if (e.key === 'Enter' && jumpOpen) {
      e.preventDefault();
      jumpTo(jumpResults[jumpIndex].path);
    }
  }

  async function handleLogout() {
    try {
      await api.logout();
    } finally {
      onLogout();
      router.navigate('/login', true);
    }
  }

  const itemCls =
    'flex w-full items-center px-2 py-1.5 rounded-base hover:bg-neutral-tertiary hover:text-fg-brand focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand group';
  const iconCls = 'w-5 h-5 transition duration-75 group-hover:text-fg-brand';
  // Labels stay available to screen readers when the sidebar is collapsed to icons.
  const labelCls = 'ms-3 truncate sm:group-data-collapsed/sidebar:sr-only';
  const iconButtonCls =
    'inline-flex items-center justify-center text-body bg-transparent box-border border border-transparent hover:bg-neutral-secondary-medium hover:text-heading focus:ring-4 focus:ring-neutral-tertiary rounded-base p-2 focus:outline-none';
</script>

<aside
  bind:this={sidebar}
  id="default-sidebar"
  data-collapsed={collapsed || undefined}
  class="group/sidebar fixed top-0 left-0 z-40 w-64 h-full transition-transform -translate-x-full sm:translate-x-0 sm:data-collapsed:w-16"
  aria-label={tr('Sidebar')}
>
  <div class="flex h-full flex-col px-3 py-4 overflow-y-auto bg-neutral-primary-soft border-e border-default">
    <div class="mb-5 flex items-center justify-between">
      <a
        href="/"
        onclick={(e) => go(e, '/')}
        class="flex min-w-0 items-center px-2 rounded-base focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand sm:group-data-collapsed/sidebar:px-1.5"
      >
        <BrandMark wordmark size={26} class="sm:group-data-collapsed/sidebar:hidden" />
        <BrandMark size={28} class="hidden sm:group-data-collapsed/sidebar:block" />
        <span class="sr-only">Dockotter</span>
      </a>
      <button type="button" onclick={closeDrawer} class="{iconButtonCls} sm:hidden">
        <span class="sr-only">{tr('Close sidebar')}</span>
        <Icon name="close" />
      </button>
    </div>

    {#if projectMatch}
      <div class="mb-4 border-b border-default pb-4">
        <a href="/" onclick={(e) => go(e, '/')} title={tr('All projects')} class="{itemCls} font-medium text-body">
          <Icon name="arrow-left" class={iconCls} />
          <span class={labelCls}>{tr('All projects')}</span>
        </a>
        <div class="mt-3 px-2 sm:group-data-collapsed/sidebar:hidden">
          <div class="truncate font-semibold text-heading">{projectName}</div>
          {#if activeProject}
            <div class="truncate font-mono text-xs text-body-subtle">{activeProject.slug}</div>
          {/if}
        </div>
      </div>
    {/if}

    <nav aria-label={projectMatch ? tr('Project navigation') : tr('Account navigation')}>
      <ul class="space-y-2 font-medium">
        {#each navItems as item (item.href)}
          <li>
            <a
              href={item.href}
              onclick={(e) => go(e, item.href)}
              title={item.label}
              aria-current={item.active ? 'page' : undefined}
              class="{itemCls} {item.active ? 'bg-neutral-tertiary text-fg-brand-strong' : 'text-body'}"
            >
              <Icon name={item.icon} class={iconCls} />
              <span class={labelCls}>{item.label}</span>
            </a>
          </li>
        {/each}
      </ul>
    </nav>

    <div class="mt-auto space-y-2 border-t border-default pt-4 font-medium">
      <div class="flex items-center px-2 py-1.5 text-sm font-normal text-body-subtle">
        <span class="flex h-5 w-5 shrink-0 items-center justify-center">
          <span class="h-2 w-2 rounded-full {health?.status === 'ok' ? 'bg-success' : 'bg-neutral-quaternary-medium'}"></span>
        </span>
        <span class="{labelCls} flex-1">{health?.status === 'ok' ? tr('Online') : tr('Checking')}</span>
        <span class="ms-2 truncate font-mono text-xs sm:group-data-collapsed/sidebar:sr-only">{health?.version ?? 'dev'}</span>
      </div>
      <button
        type="button"
        onclick={() => (collapsed = !collapsed)}
        title={collapsed ? tr('Expand sidebar') : tr('Collapse sidebar')}
        aria-expanded={!collapsed}
        class="{itemCls} hidden text-body sm:flex"
      >
        <Icon name={collapsed ? 'open-sidebar' : 'close-sidebar'} class={iconCls} />
        <span class={labelCls}>{collapsed ? tr('Expand sidebar') : tr('Collapse sidebar')}</span>
      </button>
    </div>
  </div>
</aside>

<div inert={drawerOpen} class="min-h-screen {collapsed ? 'sm:ml-16' : 'sm:ml-64'}">
  <header class="sticky top-0 z-20 flex h-16 items-center gap-3 border-b border-default bg-neutral-primary-soft px-4 lg:px-6">
    <button
      bind:this={menuButton}
      type="button"
      onclick={() => drawer?.show()}
      aria-controls="default-sidebar"
      aria-expanded={drawerOpen}
      class="{iconButtonCls} text-heading sm:hidden"
    >
      <span class="sr-only">{tr('Open sidebar')}</span>
      <Icon name="bars" class="w-6 h-6" />
    </button>

    <div class="flex min-w-0 flex-1 items-center gap-2 text-sm font-medium">
      {#if projectMatch}
        <span class="hidden truncate text-body md:inline">{projectName}</span>
        <Icon name="chevron-right" class="hidden w-4 h-4 text-body-subtle md:block" />
      {/if}
      <span class="truncate text-heading">{pageTitle}</span>
    </div>

    <div class="relative hidden w-72 lg:block">
      <div class="pointer-events-none absolute inset-y-0 start-0 flex items-center ps-3 text-body">
        <Icon name="search" class="w-4 h-4" />
      </div>
      <input
        type="text"
        role="combobox"
        aria-label={tr('Quick jump to project or page')}
        aria-autocomplete="list"
        aria-expanded={jumpOpen}
        aria-controls="quick-jump-results"
        aria-activedescendant={jumpOpen ? `quick-jump-${jumpIndex}` : undefined}
        autocomplete="off"
        bind:value={jumpQuery}
        oninput={() => {
          jumpIndex = 0;
          jumpFocused = true;
        }}
        onfocus={() => {
          jumpIndex = 0;
          jumpFocused = true;
        }}
        onblur={() => (jumpFocused = false)}
        onkeydown={handleJumpKey}
        placeholder={tr('Quick jump...')}
        class="block w-full ps-9 pe-3 py-2 bg-neutral-secondary-medium border border-default-medium text-heading text-sm rounded-base focus:ring-brand focus:border-brand shadow-xs placeholder:text-body"
      />
      <ul
        id="quick-jump-results"
        role="listbox"
        aria-label={tr('Projects and pages')}
        class="absolute inset-x-0 mt-2 rounded-base border border-default-medium bg-neutral-primary-medium p-2 text-sm font-medium shadow-lg {jumpOpen ? '' : 'hidden'}"
      >
        {#each jumpResults as item, i (item.path)}
          <!-- The input keeps the focus and handles the keyboard. -->
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li
            id="quick-jump-{i}"
            role="option"
            aria-selected={i === jumpIndex}
            onmousedown={(e) => e.preventDefault()}
            onmousemove={() => (jumpIndex = i)}
            onclick={() => jumpTo(item.path)}
            class="flex cursor-pointer items-center justify-between gap-3 rounded p-2 {i === jumpIndex
              ? 'bg-neutral-tertiary-medium text-heading'
              : 'text-body'}"
          >
            <span class="truncate">{item.label}</span>
            <span class="truncate text-xs font-normal text-body">{item.hint}</span>
          </li>
        {/each}
      </ul>
    </div>

    <div class="flex shrink-0 items-center gap-2 text-sm">
      <LanguageSwitch />
      <button
        type="button"
        onclick={() => theme.toggle()}
        title={theme.isDark ? tr('Switch to light mode') : tr('Switch to dark mode')}
        class={iconButtonCls}
      >
        <span class="sr-only">{theme.isDark ? tr('Switch to light mode') : tr('Switch to dark mode')}</span>
        <Icon name={theme.isDark ? 'sun' : 'moon'} />
      </button>
      <a
        href="/account"
        onclick={(e) => go(e, '/account')}
        title={tr('Account')}
        aria-current={onAccount ? 'page' : undefined}
        class="{iconButtonCls} gap-2 font-medium text-heading"
      >
        <Icon name="user" />
        <span class="sr-only">{tr('Account')}</span>
        <span class="hidden md:inline">{user.username}</span>
      </a>
      <button type="button" onclick={handleLogout} title={tr('Sign out')} class={iconButtonCls}>
        <span class="sr-only">{tr('Sign out')}</span>
        <Icon name="arrow-right-to-bracket" />
      </button>
    </div>
  </header>

  <main class="w-full p-4 lg:p-6">
    {@render children()}
  </main>
</div>

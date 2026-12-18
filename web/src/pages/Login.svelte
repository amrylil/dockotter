<script lang="ts">
  import BrandMark from '../components/BrandMark.svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import { theme } from '../lib/theme.svelte';
  import type { User } from '../lib/types';

  interface Props {
    onLogin: (user: User) => void;
  }

  let { onLogin }: Props = $props();

  let username = $state('');
  let password = $state('');
  let loading = $state(false);
  let error = $state('');

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    loading = true;
    try {
      const res = await api.login(username.trim(), password);
      onLogin(res.user);
      router.navigate('/', true);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Sign in failed';
    } finally {
      loading = false;
    }
  }
</script>

<div class="min-h-screen flex flex-col bg-[var(--bg-page)]">
  <header class="h-14 border-b border-[var(--border)] bg-[var(--bg-surface)] px-6 flex items-center justify-between">
    <div class="flex items-center gap-2.5">
      <BrandMark variant={theme.isDark ? 'dark' : 'light'} size={24} />
      <span class="text-[18px] font-bold tracking-[-0.03em] text-[var(--ink-primary)]">DockPilot</span>
    </div>
    <div class="flex items-center gap-3">
      <span class="hidden sm:inline text-[13px] text-[var(--ink-secondary)]">Self-hosted PaaS Control Panel</span>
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
    </div>
  </header>

  <main class="flex-1 flex items-center justify-center px-4 py-10">
    <div class="w-full max-w-sm rounded-lg border border-[var(--border)] bg-[var(--bg-surface)] p-7 space-y-6">
      <div class="space-y-1">
        <h1>Sign in to DockPilot</h1>
        <p class="text-[14px] text-[var(--ink-secondary)]">
          Access your projects, nodes, domains, and logs.
        </p>
      </div>

      <form onsubmit={handleSubmit} class="space-y-4">
        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Username</span>
          <input
            type="text"
            required
            bind:value={username}
            placeholder="admin"
            class="w-full rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:outline-none"
          />
        </label>

        <label class="block space-y-1.5">
          <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Password</span>
          <input
            type="password"
            required
            bind:value={password}
            placeholder="Enter password"
            class="w-full rounded-md border border-[var(--border)] bg-[var(--bg-surface)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:outline-none"
          />
        </label>

        {#if error}
          <div class="rounded-md border border-[var(--status-err-border)] bg-[var(--status-err-bg)] px-3.5 py-2.5 text-[13px] text-[var(--status-err-fg)]">
            {error}
          </div>
        {/if}

        <button
          type="submit"
          disabled={loading}
          class="w-full rounded-md bg-[var(--accent-solid)] px-4 py-2.5 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
        >
          {loading ? 'Signing in...' : 'Sign in'}
        </button>
      </form>
    </div>
  </main>
</div>

<script lang="ts">
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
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

<div class="min-h-screen flex items-center justify-center bg-[var(--bg-page)] px-4">
  <div class="w-full max-w-sm rounded-xl border border-[var(--border)] bg-[var(--bg-surface)] shadow-sm overflow-hidden">
    <div class="bg-[#0f172a] px-6 py-5 text-white space-y-1.5">
      <div class="flex items-center gap-2.5">
        <svg width="26" height="26" viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <rect x="2" y="2" width="20" height="20" rx="5" fill="#2563eb" />
          <path
            d="M7 14.5h10M8.5 10.5h3v4h-3v-4Zm4-3h3v7h-3v-7Z"
            stroke="#ffffff"
            stroke-width="1.6"
            stroke-linejoin="round"
          />
        </svg>
        <span class="text-[19px] font-bold tracking-[-0.03em] text-white">DockPilot</span>
      </div>
      <p class="text-[13px] text-[#94a3b8]">Self-hosted PaaS and CI/CD control panel</p>
    </div>

    <form onsubmit={handleSubmit} class="p-6 space-y-4">
      <h1>Sign in</h1>
      <label class="block space-y-1.5">
        <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Username</span>
        <input
          type="text"
          required
          bind:value={username}
          placeholder="admin"
          class="w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
        />
      </label>

      <label class="block space-y-1.5">
        <span class="block text-[13px] font-medium text-[var(--ink-primary)]">Password</span>
        <input
          type="password"
          required
          bind:value={password}
          placeholder="Enter password"
          class="w-full rounded-lg border border-[var(--border)] bg-[var(--bg-page)] px-3 py-2 text-[14px] text-[var(--ink-primary)] placeholder-[var(--ink-muted)] focus:border-[var(--accent)] focus:bg-[var(--bg-surface)] focus:outline-none"
        />
      </label>

      {#if error}
        <div class="rounded-lg border border-[#c62828]/30 bg-[#fdecec] px-3.5 py-2.5 text-[13px] text-[#c62828]">
          {error}
        </div>
      {/if}

      <button
        type="submit"
        disabled={loading}
        class="w-full rounded-lg bg-[var(--accent)] px-4 py-2.5 text-[14px] font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50 transition-colors duration-150"
      >
        {loading ? 'Signing in...' : 'Sign in'}
      </button>
    </form>
  </div>
</div>

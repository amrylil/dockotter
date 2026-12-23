<script lang="ts">
  import BrandMark from '../components/BrandMark.svelte';
  import Icon from '../components/Icon.svelte';
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import { theme } from '../lib/theme.svelte';
  import type { User } from '../lib/types';
  import { alert, btn, card, inputField, iconBtn } from '../lib/ui';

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

<div class="min-h-screen flex flex-col bg-neutral-primary">
  <header class="h-16 border-b border-default bg-neutral-primary-soft px-6 flex items-center justify-between">
    <div class="flex items-center gap-2.5">
      <BrandMark variant={theme.isDark ? 'dark' : 'light'} size={24} />
      <span class="font-brand text-lg font-bold tracking-[-0.03em] text-heading">Dockotter</span>
    </div>
    <div class="flex items-center gap-3">
      <span class="hidden sm:inline text-sm text-body">Self-hosted PaaS Control Panel</span>
      <button
        type="button"
        onclick={() => theme.toggle()}
        aria-label={theme.isDark ? 'Switch to light mode' : 'Switch to dark mode'}
        title={theme.isDark ? 'Switch to light mode' : 'Switch to dark mode'}
        class={iconBtn}
      >
        <Icon name={theme.isDark ? 'sun' : 'moon'} />
      </button>
    </div>
  </header>

  <main class="flex-1 flex items-center justify-center px-4 py-10">
    <div class="{card} w-full max-w-sm p-7 space-y-6">
      <div class="space-y-1">
        <h1>Sign in to Dockotter</h1>
        <p class="text-sm text-body">
          Access your projects, nodes, domains, and logs.
        </p>
      </div>

      <form onsubmit={handleSubmit} class="space-y-4">
        <label class="block space-y-1.5">
          <span class="block text-sm font-medium text-heading">Username</span>
          <input
            type="text"
            required
            bind:value={username}
            placeholder="admin"
            class="{inputField} w-full"
          />
        </label>

        <label class="block space-y-1.5">
          <span class="block text-sm font-medium text-heading">Password</span>
          <input
            type="password"
            required
            bind:value={password}
            placeholder="Enter password"
            class="{inputField} w-full"
          />
        </label>

        {#if error}
          <div class="{alert('danger')} px-3.5 py-2.5">
            {error}
          </div>
        {/if}

        <button
          type="submit"
          disabled={loading}
          class="{btn('primary')} w-full"
        >
          {loading ? 'Signing in...' : 'Sign in'}
        </button>
      </form>
    </div>
  </main>
</div>

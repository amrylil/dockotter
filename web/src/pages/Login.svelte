<script lang="ts">
  import BrandMark from '../components/BrandMark.svelte';
  import DeployScene from '../components/DeployScene.svelte';
  import Icon from '../components/Icon.svelte';
  import LanguageSwitch from '../components/LanguageSwitch.svelte';
  import ServerSkyline from '../components/ServerSkyline.svelte';
  import { api } from '../lib/api';
  import { tr } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import { theme } from '../lib/theme.svelte';
  import type { User } from '../lib/types';
  import { alert, btn, card, fieldLabel, iconBtn, inputField } from '../lib/ui';

  interface Props {
    onLogin: (user: User) => void;
  }

  let { onLogin }: Props = $props();

  let username = $state('');
  let password = $state('');
  let showPassword = $state(false);
  let loading = $state(false);
  let error = $state('');

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    // Hide it again before the page changes or the browser offers to save it.
    showPassword = false;
    loading = true;
    try {
      const res = await api.login(username.trim(), password);
      onLogin(res.user);
      router.navigate('/', true);
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Sign in failed');
    } finally {
      loading = false;
    }
  }
</script>

<div class="relative isolate flex min-h-screen flex-col overflow-hidden bg-neutral-secondary">
  <ServerSkyline class="pointer-events-none absolute inset-x-0 bottom-0 -z-10 dark:opacity-60" />

  <header class="flex h-16 items-center justify-between px-4 sm:px-6 lg:px-12 xl:px-24">
    <div class="flex items-center gap-2.5">
      <BrandMark variant={theme.isDark ? 'dark' : 'light'} size={28} />
      <span class="font-brand text-lg font-bold tracking-[-0.03em] text-heading">Dockotter</span>
    </div>
    <div class="flex items-center gap-3">
      <LanguageSwitch />
      <button
        type="button"
        onclick={() => theme.toggle()}
        aria-label={theme.isDark ? tr('Switch to light mode') : tr('Switch to dark mode')}
        title={theme.isDark ? tr('Switch to light mode') : tr('Switch to dark mode')}
        class={iconBtn}
      >
        <Icon name={theme.isDark ? 'sun' : 'moon'} />
      </button>
    </div>
  </header>

  <main
    class="grid flex-1 grid-cols-1 items-center justify-items-center gap-12 px-4 pt-6 pb-44 sm:px-6 lg:grid-cols-[25rem_minmax(0,1fr)] lg:px-12 xl:gap-20 xl:px-24"
  >
    <div class="{card} w-full max-w-100 space-y-6 p-6 sm:p-8">
      <div class="space-y-1.5">
        <h1>{tr('Sign in to Dockotter')}</h1>
        <p class="text-sm text-body">
          {tr('Access your projects, nodes, domains, and logs.')}
        </p>
      </div>

      <form onsubmit={handleSubmit} class="space-y-5">
        <div>
          <label for="login-username" class={fieldLabel}>{tr('Username')}</label>
          <input
            id="login-username"
            type="text"
            name="username"
            required
            autocomplete="username"
            autocapitalize="none"
            spellcheck="false"
            bind:value={username}
            placeholder="admin"
            class="{inputField} w-full"
          />
        </div>

        <div>
          <label for="login-password" class={fieldLabel}>{tr('Password')}</label>
          <div class="relative">
            <input
              id="login-password"
              type={showPassword ? 'text' : 'password'}
              name="password"
              required
              autocomplete="current-password"
              autocapitalize="none"
              spellcheck="false"
              bind:value={password}
              placeholder={tr('Enter password')}
              class="{inputField} w-full pe-11"
            />
            <button
              type="button"
              onclick={() => (showPassword = !showPassword)}
              aria-controls="login-password"
              aria-label={showPassword ? tr('Hide password') : tr('Show password')}
              title={showPassword ? tr('Hide password') : tr('Show password')}
              class="absolute inset-y-0 end-0 flex w-10 items-center justify-center rounded-e-base text-body hover:text-heading focus:outline-none focus-visible:ring-2 focus-visible:ring-brand"
            >
              <Icon name={showPassword ? 'eye-slash' : 'eye'} />
            </button>
          </div>
        </div>

        {#if error}
          <div role="alert" class="{alert('danger')} px-3.5 py-2.5">
            {error}
          </div>
        {/if}

        <button type="submit" disabled={loading} class="{btn('primary')} w-full">
          {loading ? tr('Signing in...') : tr('Sign in')}
        </button>
      </form>
    </div>

    <DeployScene class="hidden max-h-[62vh] w-full lg:block" />
  </main>
</div>

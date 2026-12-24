<script lang="ts">
  import BrandMark from '../components/BrandMark.svelte';
  import CodeField from '../components/CodeField.svelte';
  import DeployScene from '../components/DeployScene.svelte';
  import Icon from '../components/Icon.svelte';
  import LanguageSwitch from '../components/LanguageSwitch.svelte';
  import PasswordField from '../components/PasswordField.svelte';
  import ServerSkyline from '../components/ServerSkyline.svelte';
  import { api, needsTwoFactorCode } from '../lib/api';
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
  let code = $state('');
  let askCode = $state(false);
  let loading = $state(false);
  let error = $state('');

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    loading = true;
    try {
      const res = await api.login(username.trim(), password, code.trim());
      onLogin(res.user);
      router.navigate('/', true);
    } catch (err) {
      if (needsTwoFactorCode(err)) {
        askCode = true;
        return;
      }
      code = '';
      error = err instanceof Error ? err.message : tr('Sign in failed');
    } finally {
      loading = false;
    }
  }

  function startOver() {
    askCode = false;
    password = '';
    code = '';
    error = '';
  }
</script>

<div class="relative isolate flex min-h-screen flex-col overflow-hidden bg-neutral-secondary">
  <ServerSkyline class="pointer-events-none absolute inset-x-0 bottom-0 -z-10 dark:opacity-60" />

  <header class="flex h-16 items-center justify-between px-4 sm:px-6 lg:px-12 xl:px-24">
    <div>
      <BrandMark wordmark size={26} />
      <span class="sr-only">Dockotter</span>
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
        {#if askCode}
          <CodeField
            id="login-code"
            label={tr('Two-factor code')}
            hint={tr('The 6 digits from your app, or a recovery code.')}
            autofocus
            bind:value={code}
          />
        {:else}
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

          <PasswordField
            id="login-password"
            label={tr('Password')}
            autocomplete="current-password"
            placeholder={tr('Enter password')}
            bind:value={password}
          />
        {/if}

        {#if error}
          <div role="alert" class="{alert('danger')} px-3.5 py-2.5">
            {error}
          </div>
        {/if}

        <button type="submit" disabled={loading} class="{btn('primary')} w-full">
          {loading ? tr('Signing in...') : tr('Sign in')}
        </button>
        {#if askCode}
          <button type="button" onclick={startOver} class="{btn('secondary')} w-full">{tr('Back')}</button>
        {/if}
      </form>
    </div>

    <DeployScene class="hidden max-h-[62vh] w-full lg:block" />
  </main>
</div>

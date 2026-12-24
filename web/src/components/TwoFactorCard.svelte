<script lang="ts">
  import CodeField from './CodeField.svelte';
  import PasswordField from './PasswordField.svelte';
  import QrCode from './QrCode.svelte';
  import { api } from '../lib/api';
  import { tr } from '../lib/i18n.svelte';
  import type { TwoFactorSetup, TwoFactorStatus } from '../lib/types';
  import { alert, btn, card } from '../lib/ui';

  let status = $state<TwoFactorStatus | null>(null);
  let setup = $state<TwoFactorSetup | null>(null);
  let recoveryCodes = $state<string[]>([]);
  let password = $state('');
  let code = $state('');
  let busy = $state(false);
  let copied = $state(false);
  let error = $state('');

  async function load() {
    try {
      status = (await api.getTwoFactor()).two_factor;
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to load two-factor authentication');
    }
  }

  $effect(() => {
    void load();
  });

  /** Runs one step of the forms below. The code is cleared either way, because it works only once. */
  async function run(e: SubmitEvent, step: () => Promise<void>) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      await step();
      password = '';
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Something went wrong');
    } finally {
      code = '';
      busy = false;
    }
  }

  async function start() {
    setup = (await api.setupTwoFactor(password)).setup;
  }

  async function enable() {
    recoveryCodes = (await api.enableTwoFactor(code)).recovery_codes;
    setup = null;
    await load();
  }

  async function disable() {
    await api.disableTwoFactor(password, code);
    await load();
  }

  async function copyCodes() {
    await navigator.clipboard.writeText(recoveryCodes.join('\n'));
    copied = true;
    window.setTimeout(() => (copied = false), 1800);
  }
</script>

<section class="{card} space-y-5 p-5">
  <div class="space-y-1">
    <div class="flex flex-wrap items-center gap-3">
      <h2>{tr('Two-factor authentication')}</h2>
      {#if status}
        <span class="{alert(status.enabled ? 'success' : 'warning')} px-2 py-0.5 text-xs font-medium">
          {status.enabled ? tr('On') : tr('Off')}
        </span>
      {/if}
    </div>
    <p class="text-sm text-body">
      {tr('Signing in also needs a code from an app on your phone, so a stolen password is not enough.')}
    </p>
  </div>

  {#if recoveryCodes.length > 0}
    <div class="{alert('success')} space-y-3 p-4">
      <p class="font-medium">{tr('Two-factor authentication is on. Save these recovery codes now.')}</p>
      <p>
        {tr('Each code signs you in once if you lose your phone. They are not shown again, so keep them outside this panel.')}
      </p>
      <ul class="grid max-w-md grid-cols-1 gap-x-8 gap-y-1 font-mono text-sm text-heading sm:grid-cols-2">
        {#each recoveryCodes as recovery (recovery)}
          <li>{recovery}</li>
        {/each}
      </ul>
      <div class="flex flex-wrap gap-2">
        <button type="button" onclick={() => void copyCodes()} class={btn('secondary')}>
          {copied ? tr('Copied') : tr('Copy')}
        </button>
        <button type="button" onclick={() => (recoveryCodes = [])} class={btn('primary')}>
          {tr('I have saved them')}
        </button>
      </div>
    </div>
  {:else if setup}
    <form onsubmit={(e) => run(e, enable)} class="flex flex-col gap-6 sm:flex-row">
      <QrCode text={setup.uri} label={tr('QR code for the authenticator app')} />
      <div class="min-w-0 flex-1 space-y-5">
        <div class="space-y-2 text-sm text-body">
          <p>
            {tr('Scan the code with an authenticator app, such as Google Authenticator, Microsoft Authenticator, or 2FAS. You can also type this key:')}
          </p>
          <code class="block font-mono break-all text-heading">{setup.secret}</code>
        </div>
        <CodeField
          id="setup-code"
          label={tr('Code from the app')}
          hint={tr('The 6 digits that the app shows now.')}
          digitsOnly
          autofocus
          bind:value={code}
        />
        <div class="flex flex-wrap gap-2">
          <button type="submit" disabled={busy} class={btn('primary')}>{tr('Turn on')}</button>
          <button type="button" onclick={() => ((setup = null), (error = ''))} class={btn('secondary')}>
            {tr('Cancel')}
          </button>
        </div>
      </div>
    </form>
  {:else if status?.enabled}
    <p class="text-sm {status.recovery_codes_left < 3 ? 'text-fg-warning' : 'text-body'}">
      {tr('Recovery codes left: {count}. For new codes, turn this off and on again.', {
        count: status.recovery_codes_left,
      })}
    </p>
    <form onsubmit={(e) => run(e, disable)} class="space-y-5">
      <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <PasswordField
          id="disable-password"
          label={tr('Current password')}
          autocomplete="current-password"
          bind:value={password}
        />
        <CodeField
          id="disable-code"
          label={tr('Two-factor code')}
          hint={tr('The 6 digits from your app, or a recovery code.')}
          bind:value={code}
        />
      </div>
      <button type="submit" disabled={busy} class={btn('danger-soft')}>{tr('Turn off')}</button>
    </form>
  {:else if status}
    <form onsubmit={(e) => run(e, start)} class="space-y-5">
      <div class="lg:w-1/2">
        <PasswordField
          id="setup-password"
          label={tr('Current password')}
          autocomplete="current-password"
          bind:value={password}
        />
      </div>
      <button type="submit" disabled={busy} class={btn('primary')}>{tr('Set up')}</button>
    </form>
  {/if}

  {#if error}
    <div role="alert" class="{alert('danger')} px-3.5 py-2.5">{error}</div>
  {/if}
</section>

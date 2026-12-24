<script lang="ts">
  import PasswordField from '../components/PasswordField.svelte';
  import TwoFactorCard from '../components/TwoFactorCard.svelte';
  import { api } from '../lib/api';
  import { tr } from '../lib/i18n.svelte';
  import type { User } from '../lib/types';
  import { alert, btn, card } from '../lib/ui';

  interface Props {
    user: User;
  }

  let { user }: Props = $props();

  let current = $state('');
  let next = $state('');
  let repeated = $state('');
  let saving = $state(false);
  let saved = $state(false);
  let error = $state('');

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    saved = false;
    if (next !== repeated) {
      error = tr('The new passwords do not match.');
      return;
    }
    saving = true;
    try {
      await api.changePassword(current, next);
      current = next = repeated = '';
      saved = true;
    } catch (err) {
      error = err instanceof Error ? err.message : tr('Failed to change password');
    } finally {
      saving = false;
    }
  }
</script>

<div class="space-y-6">
  <div class="space-y-1">
    <h1>{tr('Account')}</h1>
    <p class="text-sm text-body">{tr('Signed in as {name}', { name: user.username })}</p>
  </div>

  <form onsubmit={handleSubmit} class="{card} space-y-5 p-5">
    <div class="space-y-1">
      <h2>{tr('Change password')}</h2>
      <p class="text-sm text-body">{tr('Other devices will be signed out. You stay signed in here.')}</p>
    </div>

    <!-- Tells password managers which login to update. -->
    <input type="text" name="username" autocomplete="username" value={user.username} readonly hidden />

    <div class="grid grid-cols-1 gap-5 lg:grid-cols-3">
      <PasswordField
        id="current-password"
        label={tr('Current password')}
        autocomplete="current-password"
        bind:value={current}
      />
      <PasswordField
        id="new-password"
        label={tr('New password')}
        autocomplete="new-password"
        hint={tr('At least 12 characters.')}
        bind:value={next}
      />
      <PasswordField
        id="repeat-password"
        label={tr('Repeat new password')}
        autocomplete="new-password"
        bind:value={repeated}
      />
    </div>

    {#if error}
      <div role="alert" class="{alert('danger')} px-3.5 py-2.5">{error}</div>
    {:else if saved}
      <div role="status" class="{alert('success')} px-3.5 py-2.5">
        {tr('Password changed. Other devices have been signed out.')}
      </div>
    {/if}

    <button type="submit" disabled={saving} class={btn('primary')}>
      {saving ? tr('Saving...') : tr('Change password')}
    </button>
  </form>

  <TwoFactorCard />
</div>

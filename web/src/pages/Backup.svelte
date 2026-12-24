<script lang="ts">
  import PasswordField from '../components/PasswordField.svelte';
  import { api } from '../lib/api';
  import { tr } from '../lib/i18n.svelte';
  import { alert, btn, card, fieldLabel, inputField } from '../lib/ui';

  let password = $state('');
  let backupPassword = $state('');
  let repeated = $state('');
  let creating = $state(false);
  let savedAs = $state('');
  let createError = $state('');

  let files = $state<FileList | undefined>();
  let filePassword = $state('');
  let currentPassword = $state('');
  let restoring = $state(false);
  let restored = $state(false);
  let restoreError = $state('');

  async function create(e: SubmitEvent) {
    e.preventDefault();
    createError = savedAs = '';
    if (backupPassword !== repeated) {
      createError = tr('The backup passwords do not match.');
      return;
    }
    creating = true;
    try {
      const { file, name } = await api.createBackup(password, backupPassword);
      const url = URL.createObjectURL(file);
      const link = document.createElement('a');
      link.href = url;
      link.download = name;
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
      password = backupPassword = repeated = '';
      savedAs = name;
    } catch (err) {
      createError = err instanceof Error ? err.message : tr('Failed to create the backup');
    } finally {
      creating = false;
    }
  }

  async function restore(e: SubmitEvent) {
    e.preventDefault();
    const file = files?.[0];
    if (!file) return;
    restoreError = '';
    restoring = true;
    try {
      await api.restoreBackup(file, filePassword, currentPassword);
      filePassword = currentPassword = '';
      restored = true;
    } catch (err) {
      restoreError = err instanceof Error ? err.message : tr('Failed to restore the backup');
    } finally {
      restoring = false;
    }
  }
</script>

<div class="space-y-6">
  <div class="space-y-1">
    <h1>{tr('Backup')}</h1>
    <p class="text-sm text-body">
      {tr('Save all data of this panel to one file, and restore it here or on a new server.')}
    </p>
  </div>

  <form onsubmit={create} class="{card} space-y-5 p-5">
    <div class="space-y-1">
      <h2>{tr('Download a backup')}</h2>
      <p class="text-sm text-body">
        {tr('Contains projects, targets, env vars, registries, domains, nodes, users, and the deployment history. The databases and files of your applications are not included.')}
      </p>
    </div>

    <div class="grid grid-cols-1 gap-5 lg:grid-cols-3">
      <PasswordField
        id="backup-current-password"
        label={tr('Current password')}
        autocomplete="current-password"
        hint={tr('The one you sign in with.')}
        bind:value={password}
      />
      <PasswordField
        id="backup-password"
        label={tr('Backup password')}
        autocomplete="new-password"
        hint={tr('Locks the file. At least 12 characters.')}
        bind:value={backupPassword}
      />
      <PasswordField
        id="repeat-backup-password"
        label={tr('Repeat backup password')}
        autocomplete="new-password"
        bind:value={repeated}
      />
    </div>
    <p class="{alert('warning')} px-3.5 py-2.5">
      {tr('Keep the backup password safe. Without it, nobody can open the file. With it, anyone can read all your secrets.')}
    </p>

    {#if createError}
      <div role="alert" class="{alert('danger')} px-3.5 py-2.5">{createError}</div>
    {:else if savedAs}
      <div role="status" class="{alert('success')} px-3.5 py-2.5">
        {tr('Downloaded {name}. Keep it outside this server.', { name: savedAs })}
      </div>
    {/if}

    <button type="submit" disabled={creating} class={btn('primary')}>
      {creating ? tr('Creating backup...') : tr('Download backup')}
    </button>
  </form>

  <form onsubmit={restore} class="{card} space-y-5 p-5">
    <div class="space-y-1">
      <h2>{tr('Restore a backup')}</h2>
      <p class="text-sm text-body">
        {tr('Replaces all data of this panel. Everyone is signed out; then sign in with the username and password from the backup.')}
      </p>
    </div>

    {#if restored}
      <div role="status" class="{alert('success')} space-y-3 p-4">
        <p>{tr('Backup restored. Sign in with the username and password from the backup.')}</p>
        <button type="button" onclick={() => window.location.assign('/login')} class={btn('primary')}>
          {tr('Sign in')}
        </button>
      </div>
    {:else}
      <div class="grid grid-cols-1 gap-5 lg:grid-cols-3">
        <div>
          <label for="backup-file" class={fieldLabel}>{tr('Backup file')}</label>
          <input id="backup-file" type="file" accept=".backup" required bind:files class="{inputField} w-full" />
        </div>
        <PasswordField
          id="restore-backup-password"
          label={tr('Backup password')}
          autocomplete="off"
          hint={tr('The one chosen when the backup was made.')}
          bind:value={filePassword}
        />
        <PasswordField
          id="restore-current-password"
          label={tr('Current password')}
          autocomplete="current-password"
          hint={tr('The one you use for this panel now.')}
          bind:value={currentPassword}
        />
      </div>

      {#if restoreError}
        <div role="alert" class="{alert('danger')} px-3.5 py-2.5">{restoreError}</div>
      {/if}

      <button type="submit" disabled={restoring} class={btn('danger')}>
        {restoring ? tr('Restoring...') : tr('Replace data with this backup')}
      </button>
    {/if}
  </form>
</div>

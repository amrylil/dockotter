<script lang="ts">
  import { tr } from '../lib/i18n.svelte';
  import { fieldHint } from '../lib/ui';
  import Toggle from './Toggle.svelte';

  interface Props {
    checked: boolean;
  }

  let { checked = $bindable() }: Props = $props();
</script>

<div>
  <Toggle bind:checked label={tr('Send the Compose file from the repository')} />
  <span class={fieldHint}>
    {tr('Every deployment and rollback puts the Compose file of its commit on each server, so you no longer place it there yourself. It must not mount other files of the repository, because only this file is sent. A file already on a server is backed up first.')}
  </span>
</div>

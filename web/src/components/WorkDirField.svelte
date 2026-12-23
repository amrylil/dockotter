<script lang="ts">
  import DirectoryPickerModal from './DirectoryPickerModal.svelte';
  import Icon from './Icon.svelte';
  import { tr } from '../lib/i18n.svelte';
  import { btn, fieldHint, fieldLabel, inputField } from '../lib/ui';

  interface Props {
    value: string;
    nodeId: number;
    /** Reports a typed or chosen folder, with the Compose file found in it. */
    onChange: (path: string, composeFile?: string) => void;
  }

  let { value, nodeId, onChange }: Props = $props();

  let picking = $state(false);
  let remote = $derived(nodeId > 1);
</script>

<div>
  <label for="project-work-dir" class={fieldLabel}>{tr('Work directory *')}</label>
  <div class="flex">
    <input
      id="project-work-dir"
      type="text"
      required
      {value}
      oninput={(e) => onChange(e.currentTarget.value)}
      class="{inputField} w-full min-w-0 font-mono {remote ? '' : 'rounded-e-none'}"
    />
    {#if !remote}
      <button type="button" onclick={() => (picking = true)} class="{btn('secondary')} -ms-px shrink-0 rounded-s-none">
        <Icon name="folder-open" class="me-1.5 w-4 h-4" />
        {tr('Browse')}
      </button>
    {/if}
  </div>
  <span class={fieldHint}>
    {remote ? tr('Folder of the app on that server. Type the path, it cannot be browsed from here.') : tr('Folder of the app on this server.')}
  </span>
</div>

{#if picking}
  <DirectoryPickerModal
    initialPath={value}
    onClose={() => (picking = false)}
    onSelect={(path, composeFile) => {
      onChange(path, composeFile || undefined);
      picking = false;
    }}
  />
{/if}

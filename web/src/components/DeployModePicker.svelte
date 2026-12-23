<script lang="ts">
  import Icon, { type IconName } from './Icon.svelte';
  import { tr, type MessageKey } from '../lib/i18n.svelte';
  import type { DeployMode } from '../lib/types';

  interface Props {
    value: DeployMode;
  }

  let { value = $bindable() }: Props = $props();

  const modes: { id: DeployMode; title: MessageKey; desc: MessageKey; icon: IconName }[] = [
    { id: 'build', title: 'Build from git', desc: 'Dockotter builds the image from your repository.', icon: 'code-branch' },
    { id: 'pull', title: 'Pull from registry', desc: 'Uses an image built elsewhere, such as by GitHub Actions.', icon: 'download' },
    { id: 'upload', title: 'Upload tarball', desc: 'You upload an image exported with docker save.', icon: 'cloud-arrow-up' },
  ];
</script>

<fieldset>
  <legend class="mb-2 text-sm font-medium text-heading">{tr('Deployment mode')}</legend>
  <ul class="grid gap-3 md:grid-cols-3">
    {#each modes as mode (mode.id)}
      <li>
        <input
          type="radio"
          id="deploy-mode-{mode.id}"
          name="deploy_mode"
          value={mode.id}
          checked={value === mode.id}
          onchange={() => (value = mode.id)}
          class="peer sr-only"
        />
        <label
          for="deploy-mode-{mode.id}"
          class="flex h-full cursor-pointer items-start gap-3 rounded-base border p-4 text-body peer-focus-visible:ring-4 peer-focus-visible:ring-brand-medium {value ===
          mode.id
            ? 'border-brand bg-brand-softer ring-1 ring-brand'
            : 'border-default-medium bg-neutral-secondary-medium hover:bg-neutral-tertiary-medium'}"
        >
          <Icon name={mode.icon} class="w-6 h-6 {value === mode.id ? 'text-fg-brand-strong' : ''}" />
          <span>
            <span class="block text-sm font-semibold text-heading">{tr(mode.title)}</span>
            <span class="mt-1 block text-sm">{tr(mode.desc)}</span>
          </span>
        </label>
      </li>
    {/each}
  </ul>
</fieldset>

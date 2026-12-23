<script lang="ts">
  import { api } from '../lib/api';
  import { tr } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import type { Registry } from '../lib/types';
  import { fieldHint, fieldLabel, selectField } from '../lib/ui';

  interface Props {
    /** Selected registry ID; 0 means the project stores its own login. */
    value: number;
    /** Address of the selected registry, or empty. */
    host: string;
    /** Label of the option without a shared registry. */
    noneLabel?: string;
  }

  let { value = $bindable(), host = $bindable(), noneLabel }: Props = $props();

  let registries = $state<Registry[]>([]);
  let error = $state('');

  $effect(() => {
    api
      .listRegistries()
      .then((res) => (registries = res.registries))
      .catch((err) => (error = err instanceof Error ? err.message : tr('Failed to load registries')));
  });

  $effect(() => {
    host = registries.find((r) => r.id === value)?.host ?? '';
  });
</script>

<div>
  <label for="project-registry" class={fieldLabel}>{tr('Registry')}</label>
  <select
    id="project-registry"
    value={String(value)}
    onchange={(e) => (value = Number(e.currentTarget.value))}
    class="{selectField} w-full"
  >
    <option value="0">{noneLabel ?? tr('Login for this project only')}</option>
    {#each registries as r (r.id)}
      <option value={String(r.id)}>{r.name} ({r.host})</option>
    {/each}
    {#if value !== 0 && !registries.some((r) => r.id === value)}
      <option value={String(value)}>{tr('Registry #{value}', { value })}</option>
    {/if}
  </select>
  <p class={fieldHint}>
    {#if error}
      <span class="text-fg-danger-strong">{error}.</span>
    {/if}
    {tr('Save a registry once and share it between projects in')}
    <a
      href="/registries"
      onclick={(e) => {
        e.preventDefault();
        router.navigate('/registries');
      }}
      class="font-medium text-fg-brand hover:underline">{tr('Registries')}</a
    >.
  </p>
</div>

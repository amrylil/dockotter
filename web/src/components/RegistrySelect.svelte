<script lang="ts">
  import { api } from '../lib/api';
  import { router } from '../lib/router.svelte';
  import type { Registry } from '../lib/types';

  interface Props {
    /** Selected registry ID; 0 means the project stores its own login. */
    value: number;
    /** Address of the selected registry, or empty. */
    host: string;
    class: string;
    /** Label of the option without a shared registry. */
    noneLabel?: string;
  }

  let { value = $bindable(), host = $bindable(), class: inputCls, noneLabel = 'Login for this project only' }: Props = $props();

  let registries = $state<Registry[]>([]);
  let error = $state('');

  $effect(() => {
    api
      .listRegistries()
      .then((res) => (registries = res.registries))
      .catch((err) => (error = err instanceof Error ? err.message : 'Failed to load registries'));
  });

  $effect(() => {
    host = registries.find((r) => r.id === value)?.host ?? '';
  });
</script>

<div class="space-y-1.5">
  <label for="project-registry" class="block text-[13px] font-medium text-[var(--ink-primary)]">Registry</label>
  <select
    id="project-registry"
    value={String(value)}
    onchange={(e) => (value = Number(e.currentTarget.value))}
    class={inputCls}
  >
    <option value="0">{noneLabel}</option>
    {#each registries as r (r.id)}
      <option value={String(r.id)}>{r.name} ({r.host})</option>
    {/each}
    {#if value !== 0 && !registries.some((r) => r.id === value)}
      <option value={String(value)}>Registry #{value}</option>
    {/if}
  </select>
  <p class="text-[13px] text-[var(--ink-secondary)]">
    {#if error}
      <span class="text-[var(--status-err-fg)]">{error}.</span>
    {/if}
    Save a registry once and share it between projects in
    <a
      href="/registries"
      onclick={(e) => {
        e.preventDefault();
        router.navigate('/registries');
      }}
      class="font-medium text-[var(--accent)] hover:underline">Registries</a
    >.
  </p>
</div>

<script lang="ts">
  import { language, tr, type Language } from '../lib/i18n.svelte';

  const options: { id: Language; short: string; name: string }[] = [
    { id: 'id', short: 'ID', name: 'Bahasa Indonesia' },
    { id: 'en', short: 'EN', name: 'English' },
  ];
</script>

<div role="group" aria-label={tr('Language')} class="inline-flex rounded-base shadow-xs">
  {#each options as option, i (option.id)}
    {@const active = language.current === option.id}
    <button
      type="button"
      onclick={() => language.set(option.id)}
      aria-pressed={active}
      aria-label="{option.short} - {option.name}"
      title={option.name}
      lang={option.id}
      class="border px-2.5 py-1.5 text-xs font-medium focus:z-10 focus:outline-none focus:ring-4 focus:ring-neutral-tertiary {i ===
      0
        ? 'rounded-s-base'
        : '-ms-px rounded-e-base'} {active
        ? 'border-brand-subtle bg-brand-softer text-fg-brand-strong'
        : 'border-default-medium bg-neutral-secondary-medium text-body hover:bg-neutral-tertiary-medium hover:text-heading'}"
    >
      {option.short}
    </button>
  {/each}
</div>

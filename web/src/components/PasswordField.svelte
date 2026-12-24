<script lang="ts">
  import Icon from './Icon.svelte';
  import { tr } from '../lib/i18n.svelte';
  import { fieldHint, fieldLabel, inputField } from '../lib/ui';

  interface Props {
    id: string;
    label: string;
    value: string;
    autocomplete: 'current-password' | 'new-password' | 'off';
    placeholder?: string;
    hint?: string;
  }

  let { id, label, value = $bindable(), autocomplete, placeholder, hint }: Props = $props();

  let input: HTMLInputElement;
  let visible = $state(false);

  // Hide it again before the page changes or the browser offers to save it.
  $effect(() => {
    const form = input.form;
    const hide = () => (visible = false);
    form?.addEventListener('submit', hide);
    return () => form?.removeEventListener('submit', hide);
  });
</script>

<div>
  <label for={id} class={fieldLabel}>{label}</label>
  <div class="relative">
    <input
      bind:this={input}
      {id}
      type={visible ? 'text' : 'password'}
      name={id}
      required
      {autocomplete}
      autocapitalize="none"
      spellcheck="false"
      bind:value
      {placeholder}
      aria-describedby={hint ? `${id}-hint` : undefined}
      class="{inputField} w-full pe-11"
    />
    <button
      type="button"
      onclick={() => (visible = !visible)}
      aria-controls={id}
      aria-label={visible ? tr('Hide password') : tr('Show password')}
      title={visible ? tr('Hide password') : tr('Show password')}
      class="absolute inset-y-0 end-0 flex w-10 items-center justify-center rounded-e-base text-body hover:text-heading focus:outline-none focus-visible:ring-2 focus-visible:ring-brand"
    >
      <Icon name={visible ? 'eye-slash' : 'eye'} />
    </button>
  </div>
  {#if hint}
    <span id="{id}-hint" class={fieldHint}>{hint}</span>
  {/if}
</div>

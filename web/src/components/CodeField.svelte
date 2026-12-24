<script lang="ts">
  import { fieldHint, fieldLabel, inputField } from '../lib/ui';

  interface Props {
    id: string;
    label: string;
    hint: string;
    value: string;
    /** Only codes of the authenticator app, so phones can show the number keys. */
    digitsOnly?: boolean;
    autofocus?: boolean;
  }

  let { id, label, hint, value = $bindable(), digitsOnly = false, autofocus = false }: Props = $props();

  let input: HTMLInputElement;

  $effect(() => {
    if (autofocus) input.focus();
  });
</script>

<div>
  <label for={id} class={fieldLabel}>{label}</label>
  <input
    bind:this={input}
    {id}
    type="text"
    name={id}
    required
    inputmode={digitsOnly ? 'numeric' : 'text'}
    autocomplete="one-time-code"
    autocapitalize="none"
    spellcheck="false"
    bind:value
    aria-describedby="{id}-hint"
    class="{inputField} w-full font-mono"
  />
  <span id="{id}-hint" class={fieldHint}>{hint}</span>
</div>

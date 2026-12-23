<script lang="ts">
  interface Props {
    checked: boolean;
    label: string;
  }

  let { checked = $bindable(), label }: Props = $props();
</script>

<label class="inline-flex cursor-pointer items-center">
  <input type="checkbox" role="switch" bind:checked class="peer sr-only" />
  <span
    class="relative h-5 w-9 shrink-0 rounded-full bg-neutral-quaternary peer-checked:bg-brand peer-focus-visible:ring-4 peer-focus-visible:ring-brand-soft after:absolute after:start-[2px] after:top-[2px] after:h-4 after:w-4 after:rounded-full after:bg-white after:transition-all after:content-[''] peer-checked:after:translate-x-full"
  ></span>
  <span class="ms-3 select-none text-sm font-medium text-heading">{label}</span>
</label>

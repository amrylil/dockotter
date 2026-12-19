<script lang="ts">
  interface Props {
    size?: number;
    variant?: 'dark' | 'light' | 'mono';
    class?: string;
  }

  let { size = 28, variant = 'dark', class: className = '' }: Props = $props();

  const ringPath =
    'M 128 20 A 108 108 0 1 1 127.99 20 Z M 128 40 A 88 88 0 1 0 128.01 40 Z';
  const headPath =
    'M 54.2 176 A 88 88 0 0 0 201.8 176 C 202 148 199 124 196 108 A 17 17 0 0 0 175.5 81.3 C 158 70 98 70 80.5 81.3 A 17 17 0 0 0 60 108 C 57 124 54 148 54.2 176 Z';
  const muzzlePath =
    'M 128 136 C 156 136 180 148 180 166 C 180 186 156 198 128 198 C 100 198 76 186 76 166 C 76 148 100 136 128 136 Z';
  const noseSmilePath =
    'M 128 147 C 139 147 146 151 146 157 C 146 163 137 168 131 169 L 131 175 C 135 179 142 179 146 175 C 148 173 152 176 150 179 C 143 186 134 186 128 181 C 122 186 113 186 106 179 C 104 176 108 173 110 175 C 114 179 121 179 125 175 L 125 169 C 119 168 110 163 110 157 C 110 151 117 147 128 147 Z';
  const monoCutoutPath = `${ringPath} ${headPath} M 96 108.5 A 9.5 9.5 0 1 0 96 127.5 A 9.5 9.5 0 1 0 96 108.5 Z M 160 108.5 A 9.5 9.5 0 1 0 160 127.5 A 9.5 9.5 0 1 0 160 108.5 Z ${muzzlePath} ${noseSmilePath}`;
  const lightHeadCutoutPath = `${headPath} M 96 108.5 A 9.5 9.5 0 1 0 96 127.5 A 9.5 9.5 0 1 0 96 108.5 Z M 160 108.5 A 9.5 9.5 0 1 0 160 127.5 A 9.5 9.5 0 1 0 160 108.5 Z ${muzzlePath} ${noseSmilePath}`;
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 256 256"
  fill="none"
  aria-hidden="true"
  class="shrink-0 {className}"
>
  {#if variant === 'mono'}
    <path fill="currentColor" fill-rule="evenodd" d={monoCutoutPath} />
  {:else if variant === 'light'}
    <path fill="#0B57D0" fill-rule="evenodd" d={ringPath} />
    <path fill="#0F1F33" fill-rule="evenodd" d={lightHeadCutoutPath} />
  {:else}
    <path fill="#3B82F6" fill-rule="evenodd" d={ringPath} />
    <path fill="#CBD5E1" d={headPath} />
    <path fill="#FFFFFF" d={muzzlePath} />
    <g fill="#0F172A">
      <circle cx="96" cy="118" r="9.5" />
      <circle cx="160" cy="118" r="9.5" />
      <path d={noseSmilePath} />
    </g>
  {/if}
</svg>

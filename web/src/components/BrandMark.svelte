<script lang="ts">
  interface Props {
    size?: number;
    variant?: 'dark' | 'light' | 'mono';
    class?: string;
  }

  let { size = 26, variant = 'dark', class: className = '' }: Props = $props();

  let colors = $derived.by(() => {
    if (variant === 'mono') {
      return { ring: 'currentColor', beacon: 'currentColor', inner: 56, hub: 28 };
    }
    if (variant === 'light') {
      return { ring: '#0F172A', beacon: '#0B57D0', inner: 56, hub: 28 };
    }
    // Dark background variant uses slight optical thinning (-2 units) for clean dark/light irradiation balance.
    return { ring: '#FFFFFF', beacon: '#3B82F6', inner: 58, hub: 26 };
  });
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 256 256"
  fill="none"
  aria-hidden="true"
  class="shrink-0 {className}"
>
  <path
    fill={colors.ring}
    d="M 128 24 A 104 104 0 1 0 232 128 H {128 + colors.inner} A {colors.inner} {colors.inner} 0 1 1 128 {128 - colors.inner} Z"
  />
  <circle cx="128" cy="128" r={colors.hub} fill={colors.ring} />
  <path
    fill={colors.beacon}
    d="M 152 24 H 232 V 104 H {128 + colors.inner} V {128 - colors.inner} H 152 Z"
  />
</svg>

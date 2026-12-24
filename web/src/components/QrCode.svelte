<script lang="ts">
  import { encode } from 'uqr';

  interface Props {
    text: string;
    label: string;
  }

  let { text, label }: Props = $props();

  // The border is part of the code: scanners need the quiet zone.
  let qr = $derived(encode(text, { border: 4 }));
  let path = $derived(
    qr.data.flatMap((row, y) => row.flatMap((dark, x) => (dark ? [`M${x} ${y}h1v1h-1z`] : []))).join(''),
  );
</script>

<!-- Always dark on light, because many scanners cannot read an inverted code. -->
<svg
  role="img"
  aria-label={label}
  viewBox="0 0 {qr.size} {qr.size}"
  shape-rendering="crispEdges"
  class="h-52 w-52 shrink-0 rounded-base border border-default bg-white"
>
  <path d={path} fill="#000" />
</svg>

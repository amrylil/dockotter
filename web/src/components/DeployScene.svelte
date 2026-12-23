<script lang="ts">
  // Decorative drawing of a deployment: a push is built into an image, which
  // then goes to every server at once. One cycle takes 9 seconds. The styles
  // outside the keyframes show the finished deployment, which is what people
  // who prefer reduced motion see.
  import type { IconName } from './Icon.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    class?: string;
  }

  let { class: className = '' }: Props = $props();

  const midY = 260;
  const stations: { id: string; x: number; label: string; icon: IconName }[] = [
    { id: 'push', x: 60, label: 'push', icon: 'code-branch' },
    { id: 'build', x: 236, label: 'build', icon: 'cog' },
    { id: 'image', x: 412, label: 'image', icon: 'cube' },
  ];
  const wires = [
    { id: 'to-build', d: `M100 ${midY}H196` },
    { id: 'to-image', d: `M276 ${midY}H372` },
  ];
  const servers = [65, 195, 325, 455].map((y) => ({
    y,
    d: `M452 ${midY}H480C540 ${midY} 510 ${y} 590 ${y}`,
  }));
  const units = [0, 1, 2];
</script>

<svg viewBox="0 0 760 520" fill="none" aria-hidden="true" class="scene {className}">
  <g class="stroke-neutral-quaternary" stroke-width="2.5">
    {#each [...wires, ...servers] as wire (wire.d)}
      <path d={wire.d} />
    {/each}
  </g>

  <g class="stroke-brand" stroke-width="5" stroke-linecap="round">
    {#each wires as wire (wire.id)}
      <path d={wire.d} pathLength="100" class="comet {wire.id}" />
    {/each}
    {#each servers as server (server.y)}
      <path d={server.d} pathLength="100" class="comet to-servers" />
    {/each}
  </g>

  {#each stations as station (station.id)}
    <g transform="translate({station.x} {midY})">
      <circle r="40" class="fill-neutral-primary-soft stroke-neutral-quaternary" stroke-width="2.5" />
      <circle r="40" class="active {station.id} fill-brand-softer stroke-brand" stroke-width="2.5" />
      <g class="text-body" transform="translate(-18 -18) scale(1.5)">
        <g class="icon-{station.id}">
          <Icon name={station.icon} class="" />
        </g>
      </g>
      <text y="68" text-anchor="middle" class="hidden xl:block fill-body font-mono text-[15px]">{station.label}</text>
    </g>
  {/each}

  {#each servers as server, i (server.y)}
    <g transform="translate(590 {server.y - 45})">
      {#each units as unit (unit)}
        <g transform="translate(0 {unit * 31})">
          <rect width="150" height="28" rx="6" class="fill-neutral-quaternary" />
          <path d="M62 14H134" class="stroke-neutral-primary" stroke-width="3" stroke-dasharray="3 6" />
          <circle cx="18" cy="14" r="4" class="fill-neutral-primary" />
          <circle cx="34" cy="14" r="4" class="fill-neutral-primary" />
          <circle
            cx="18"
            cy="14"
            r="4"
            class="light fill-success"
            style:animation-delay="{i * 0.12 + unit * 0.18}s"
          />
        </g>
      {/each}
    </g>
  {/each}
</svg>

<style>
  .scene {
    --cycle: 9s;
  }

  .comet {
    opacity: 0;
    stroke-dasharray: 12 200;
    animation: var(--cycle) linear infinite;
  }

  .active {
    opacity: 0;
    animation: var(--cycle) ease-in-out infinite;
  }

  .light {
    /* backwards keeps the light off until its delay has passed. */
    animation: light var(--cycle) ease-out infinite backwards;
  }

  .to-build {
    animation-name: to-build;
  }

  .to-image {
    animation-name: to-image;
  }

  .to-servers {
    animation-name: to-servers;
  }

  .push {
    animation-name: push;
  }

  .build {
    animation-name: build;
  }

  .image {
    animation-name: image;
  }

  .icon-build {
    transform-box: fill-box;
    transform-origin: center;
    animation: turn var(--cycle) ease-in-out infinite;
  }

  @keyframes push {
    0%, 14% { opacity: 0; }
    3%, 7% { opacity: 1; }
  }

  @keyframes to-build {
    0%, 6% { opacity: 0; stroke-dashoffset: 6; }
    7% { opacity: 1; }
    15% { opacity: 1; }
    16%, 100% { opacity: 0; stroke-dashoffset: -94; }
  }

  @keyframes build {
    0%, 15% { opacity: 0; }
    18%, 34% { opacity: 1; }
    40%, 100% { opacity: 0; }
  }

  @keyframes turn {
    0%, 16% { transform: rotate(0deg); }
    36%, 100% { transform: rotate(180deg); }
  }

  @keyframes to-image {
    0%, 35% { opacity: 0; stroke-dashoffset: 6; }
    36% { opacity: 1; }
    44% { opacity: 1; }
    45%, 100% { opacity: 0; stroke-dashoffset: -94; }
  }

  @keyframes image {
    0%, 44% { opacity: 0; }
    47%, 54% { opacity: 1; }
    60%, 100% { opacity: 0; }
  }

  @keyframes to-servers {
    0%, 53% { opacity: 0; stroke-dashoffset: 6; }
    54% { opacity: 1; }
    67% { opacity: 1; }
    68%, 100% { opacity: 0; stroke-dashoffset: -94; }
  }

  @keyframes light {
    0%, 67% { opacity: 0; }
    69%, 93% { opacity: 1; }
    100% { opacity: 0; }
  }
</style>

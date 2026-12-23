<script lang="ts">
  // Decorative silhouettes of server racks and stacked containers along the
  // bottom of a page. The drawing repeats, so it fits any width unscaled.
  interface Props {
    class?: string;
  }

  let { class: className = '' }: Props = $props();

  const height = 200;
  const tile = 960;
  const tiles = [0, 1, 2, 3];

  const backRacks = [
    { x: 40, w: 74, h: 150 },
    { x: 214, w: 62, h: 112 },
    { x: 400, w: 84, h: 172 },
    { x: 590, w: 62, h: 128 },
    { x: 742, w: 74, h: 158 },
    { x: 884, w: 56, h: 104 },
  ];
  const frontRacks = [
    { x: 0, w: 66, h: 94 },
    { x: 128, w: 72, h: 122 },
    { x: 330, w: 62, h: 84 },
    { x: 500, w: 72, h: 112 },
    { x: 676, w: 66, h: 78 },
    { x: 826, w: 72, h: 118 },
  ];
  // Containers per level, from the ground up.
  const stacks = [
    { x: 208, levels: [2, 1] },
    { x: 580, levels: [1, 1, 1] },
    { x: 902, levels: [1, 1] },
  ];
  const box = { w: 54, h: 24 };

  const containers = stacks.flatMap((stack) =>
    stack.levels.flatMap((count, level) =>
      Array.from({ length: count }, (_, i) => ({
        x: stack.x + i * (box.w + 3),
        y: height - (level + 1) * (box.h + 2),
      })),
    ),
  );

  function slots(rackHeight: number): number[] {
    return Array.from({ length: Math.floor((rackHeight - 14) / 14) }, (_, i) => 12 + i * 14);
  }
</script>

<svg {height} width="100%" fill="none" aria-hidden="true" class={className}>
  {#each tiles as t (t)}
    <g transform="translate({t * tile} 0)">
      <g class="fill-neutral-tertiary">
        {#each backRacks as rack (rack.x)}
          <rect x={rack.x} y={height - rack.h} width={rack.w} height={rack.h + 6} rx="5" />
        {/each}
      </g>

      {#each frontRacks as rack, i (rack.x)}
        <g transform="translate({rack.x} {height - rack.h})">
          <rect width={rack.w} height={rack.h + 6} rx="5" class="fill-neutral-quaternary" />
          {#each slots(rack.h) as y, row (y)}
            <path d="M20 {y}H{rack.w - 10}" class="stroke-neutral-tertiary" stroke-width="3" />
            <circle
              cx="11"
              cy={y}
              r="2"
              class={(i + row) % 4 === 0 ? 'blink fill-brand' : 'fill-neutral-tertiary'}
              style:animation-delay="{((i * 7 + row * 3) % 10) * -0.6}s"
            />
          {/each}
        </g>
      {/each}

      {#each containers as c (`${c.x}-${c.y}`)}
        <g transform="translate({c.x} {c.y})">
          <rect width={box.w} height={box.h} rx="2" class="fill-neutral-quaternary" />
          <path
            d="M9 5V19M18 5V19M27 5V19M36 5V19M45 5V19"
            class="stroke-neutral-tertiary"
            stroke-width="2"
          />
        </g>
      {/each}
    </g>
  {/each}
</svg>

<style>
  .blink {
    animation: blink 6s ease-in-out infinite;
  }

  @keyframes blink {
    0%, 40%, 100% { opacity: 1; }
    55%, 70% { opacity: 0.15; }
  }
</style>

<script lang="ts">
  import { api } from '../lib/api';
  import { formatImage, formatPorts } from '../lib/format';
  import { tr, trDockerStatus } from '../lib/i18n.svelte';
  import { router } from '../lib/router.svelte';
  import type { ActiveContainer, NodeInfo } from '../lib/types';
  import { alert, btn, card, inputField, selectField } from '../lib/ui';
  import StatusPill from './StatusPill.svelte';

  interface Props {
    nodes: NodeInfo[];
  }

  let { nodes }: Props = $props();

  const shortList = 10;

  let nodeId = $state(1);
  let containers = $state<ActiveContainer[] | null>(null);
  let error = $state('');
  let search = $state('');
  let showAll = $state(false);

  $effect(() => {
    const id = nodeId;
    let active = true;
    containers = null;
    error = '';

    const load = () =>
      api
        .listContainers(id)
        .then((res) => {
          if (!active) return;
          containers = res.containers;
          error = '';
        })
        .catch((err) => {
          if (active) error = err instanceof Error ? err.message : tr('Failed to load containers');
        });

    void load();
    const timer = window.setInterval(load, 10_000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  });

  let filtered = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return (containers ?? [])
      .filter((c) => [c.name, c.image, c.compose_project, c.project?.name].some((v) => v?.toLowerCase().includes(q)))
      .sort((a, b) => Number(!a.project) - Number(!b.project));
  });
  let visible = $derived(showAll ? filtered : filtered.slice(0, shortList));
</script>

<section aria-labelledby="active-containers" class="{card} overflow-hidden">
  <div class="flex flex-wrap items-center justify-between gap-3 border-b border-default px-5 py-3.5">
    <div>
      <div class="flex items-baseline gap-2">
        <h2 id="active-containers">{tr('Active containers')}</h2>
        {#if containers && !error}
          <span class="text-sm tabular-nums text-body-subtle">({containers.length})</span>
        {/if}
      </div>
      <p class="text-sm text-body">{tr('Everything Docker is running on this server, including apps outside Dockotter.')}</p>
    </div>
    <div class="flex w-full flex-wrap gap-2 sm:w-auto">
      {#if nodes.length > 1}
        <select bind:value={nodeId} aria-label={tr('Server')} class="{selectField} w-full sm:w-auto">
          {#each nodes as n (n.id)}
            <option value={n.id}>{n.name} ({n.status})</option>
          {/each}
        </select>
      {/if}
      <input
        type="search"
        bind:value={search}
        aria-label={tr('Search containers')}
        placeholder={tr('Search containers...')}
        class="{inputField} w-full sm:w-56"
      />
    </div>
  </div>

  {#if error}
    <div role="alert" class="{alert('danger')} m-5 px-4 py-2.5">{error}</div>
  {:else if !containers}
    <div class="p-8 text-center text-sm text-body">{tr('Loading containers...')}</div>
  {:else if filtered.length === 0}
    <div class="p-8 text-center text-sm text-body">
      {containers.length === 0 ? tr('No containers are running on this server.') : tr('No containers match your search.')}
    </div>
  {:else}
    <div class="overflow-x-auto">
      <table class="w-full border-collapse text-left">
        <thead>
          <tr class="whitespace-nowrap border-b border-default bg-neutral-secondary-medium text-sm font-medium text-body">
            <th class="px-5 py-2.5">{tr('Container')}</th>
            <th class="px-4 py-2.5">{tr('Part of')}</th>
            <th class="px-4 py-2.5">{tr('Status')}</th>
            <th class="px-5 py-2.5">{tr('Ports')}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-default text-sm">
          {#each visible as c (c.id)}
            {@const owner = c.project}
            <tr class="hover:bg-neutral-secondary">
              <td class="min-w-[220px] px-5 py-3">
                <div class="break-all font-mono font-medium text-heading">{c.name || c.short_id}</div>
                <div class="break-all font-mono text-xs text-body">{formatImage(c.image)}</div>
              </td>
              <td class="px-4 py-3">
                {#if owner}
                  <a
                    href="/projects/{owner.id}"
                    onclick={(e) => {
                      e.preventDefault();
                      router.navigate(`/projects/${owner.id}`);
                    }}
                    class="font-medium text-fg-brand hover:underline">{owner.name}</a
                  >
                  <div class="text-xs text-body">{tr('Dockotter project')}</div>
                {:else if c.compose_project}
                  <div class="text-heading">{c.compose_project}</div>
                  <div class="text-xs text-body">{tr('Outside Dockotter')}</div>
                {:else}
                  <div class="text-heading">{tr('Single container')}</div>
                  <div class="text-xs text-body">{tr('Outside Dockotter')}</div>
                {/if}
              </td>
              <td class="whitespace-nowrap px-4 py-3">
                <StatusPill status={c.state} />
                <div class="mt-1 text-xs text-body">{trDockerStatus(c.status)}</div>
              </td>
              <td class="px-5 py-3 font-mono text-xs tabular-nums text-body">
                {#each formatPorts(c.ports) as port (port)}<div class="whitespace-nowrap">{port}</div>{/each}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if filtered.length > shortList}
      <div class="border-t border-default px-5 py-3">
        <button type="button" onclick={() => (showAll = !showAll)} class={btn('secondary', 'sm')}>
          {showAll ? tr('Show fewer') : tr('Show all {count}', { count: filtered.length })}
        </button>
      </div>
    {/if}
  {/if}
</section>

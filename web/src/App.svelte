<script lang="ts">
  import AdminShell from './components/AdminShell.svelte';
  import { api, setUnauthorizedHandler } from './lib/api';
  import { tr } from './lib/i18n.svelte';
  import { router } from './lib/router.svelte';
  import type { User } from './lib/types';
  import Account from './pages/Account.svelte';
  import Backup from './pages/Backup.svelte';
  import Domains from './pages/Domains.svelte';
  import EnvEditor from './pages/EnvEditor.svelte';
  import Login from './pages/Login.svelte';
  import Logs from './pages/Logs.svelte';
  import Nodes from './pages/Nodes.svelte';
  import Overview from './pages/Overview.svelte';
  import ProjectDetail from './pages/ProjectDetail.svelte';
  import Registries from './pages/Registries.svelte';
  import ProjectForm from './pages/ProjectForm.svelte';
  import Settings from './pages/Settings.svelte';
  import Targets from './pages/Targets.svelte';

  let user = $state<User | null>(null);
  let checkingAuth = $state(true);

  $effect(() => {
    setUnauthorizedHandler(() => {
      user = null;
      router.navigate('/login', true);
    });

    api
      .getMe()
      .then((res) => {
        user = res.user;
        if (router.pathname === '/login') {
          router.navigate('/', true);
        }
      })
      .catch(() => {
        user = null;
      })
      .finally(() => {
        checkingAuth = false;
      });

    return () => setUnauthorizedHandler(null);
  });

  let projectMatch = $derived(router.matchProject());
</script>

{#if checkingAuth}
  <div class="min-h-screen flex items-center justify-center bg-neutral-secondary text-sm text-body">
    {tr('Loading Dockotter...')}
  </div>
{:else if !user || router.pathname === '/login'}
  <Login onLogin={(u) => (user = u)} />
{:else}
  <AdminShell {user} onLogout={() => (user = null)}>
    {#if router.pathname === '/nodes'}
      <Nodes />
    {:else if router.pathname === '/registries'}
      <Registries />
    {:else if router.pathname === '/domains'}
      <Domains />
    {:else if router.pathname === '/backup'}
      <Backup />
    {:else if router.pathname === '/account'}
      <Account {user} />
    {:else if router.pathname === '/projects/new'}
      <ProjectForm />
    {:else if projectMatch}
      {#if projectMatch.subpage === 'logs'}
        <Logs projectId={projectMatch.id} />
      {:else if projectMatch.subpage === 'targets'}
        <Targets projectId={projectMatch.id} />
      {:else if projectMatch.subpage === 'env'}
        <EnvEditor projectId={projectMatch.id} />
      {:else if projectMatch.subpage === 'settings'}
        <Settings projectId={projectMatch.id} />
      {:else}
        <ProjectDetail projectId={projectMatch.id} />
      {/if}
    {:else}
      <Overview />
    {/if}
  </AdminShell>
{/if}

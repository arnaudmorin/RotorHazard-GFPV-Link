<script>
  import EventList from './routes/EventList.svelte';
  import EventPage from './routes/EventPage.svelte';
  import { router } from './lib/router.svelte.js';

  const route = $derived(router.route);
</script>

{#if route.name === 'event'}
  {#key route.slug}
    <EventPage slug={route.slug} view={route.view} pilotId={route.pilotId ?? null} />
  {/key}
{:else if route.name === 'admin'}
  <!-- Loaded on demand: pilots never download the admin. -->
  {#await import('./routes/Admin.svelte') then { default: Admin }}
    <Admin />
  {/await}
{:else}
  <EventList />
{/if}

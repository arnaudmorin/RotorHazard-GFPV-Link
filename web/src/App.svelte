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
{:else}
  <EventList />
{/if}

<script>
  import { onMount } from 'svelte';
  import Header from '../components/Header.svelte';
  import TabBar from '../components/TabBar.svelte';
  import PilotView from '../components/PilotView.svelte';
  import PilotPicker from '../components/PilotPicker.svelte';
  import Live from './Live.svelte';
  import Results from './Results.svelte';
  import Bracket from './Bracket.svelte';
  import { createEventStore } from '../lib/eventStore.svelte.js';
  import { createMe } from '../lib/me.svelte.js';
  import { navigate, eventPath } from '../lib/router.svelte.js';
  import { t } from '../lib/i18n.svelte.js';

  let { slug, view, pilotId = null } = $props();

  // EventPage is keyed by slug in App, so these are created once per event.
  // svelte-ignore state_referenced_locally
  const store = createEventStore(slug);
  // svelte-ignore state_referenced_locally
  const meStore = createMe(slug);
  onMount(() => {
    store.start();
    return () => store.stop();
  });

  const m = $derived(store.model);
  const me = $derived(meStore.resolve(m) ?? meStore.id);
  const hasBracket = $derived(!!m?.classes.some((c) => c.kind === 'bracket'));
  const subtitle = $derived.by(() => {
    if (!m) return '';
    const cur = m.heatById.get(m.live.current_heat_id);
    return cur ? (m.classById.get(cur.class_id)?.name ?? '') : '';
  });

  let picking = $state(false);

  $effect(() => {
    if (m) document.title = `${m.event.name} · GFPV Link`;
  });
</script>

<Header title={m?.event.name ?? ''} {subtitle} {store} wide={view === 'bracket'} />

<main class:wide={view === 'bracket'}>
  {#if store.error === 'notfound'}
    <div class="card message">
      <p>{t('event.notfound')}</p>
      <a href="/">{t('event.allEvents')}</a>
    </div>
  {:else if !m}
    {#if store.error}
      <div class="card message">
        <p>{t('sync.offline')}</p>
        <button type="button" class="plain retry" onclick={() => store.refresh()}>{t('event.retry')}</button>
      </div>
    {:else}
      <div class="skeleton" aria-busy="true" aria-label={t('sync.loading')}>
        <div></div>
        <div></div>
        <div></div>
      </div>
    {/if}
  {:else if view === 'live'}
    <Live {m} {slug} {me} />
  {:else if view === 'me'}
    {#if me == null || picking}
      <PilotPicker {m} onpick={(p) => { meStore.set(p); picking = false; }} />
    {:else}
      <PilotView {m} {slug} pilotId={me} {me} isMe onchange={() => (picking = true)} />
    {/if}
  {:else if view === 'pilot'}
    <PilotView
      {m}
      {slug}
      {pilotId}
      {me}
      isMe={pilotId === me}
      onclaim={pilotId === me ? null : () => { meStore.set(m.pilotById.get(pilotId)); navigate(eventPath(slug, 'me')); }}
    />
  {:else if view === 'bracket'}
    <Bracket {m} {slug} {me} />
  {:else}
    <Results {m} {slug} {me} />
  {/if}
</main>

<TabBar {slug} active={view} {hasBracket} />

<style>
  main {
    max-width: var(--content-max);
    margin: 0 auto;
    padding: 16px var(--gutter) calc(var(--nav-h) + 32px + env(safe-area-inset-bottom));
    display: flex;
    flex-direction: column;
    gap: 18px;
  }
  main.wide {
    max-width: 1440px;
  }
  .message {
    padding: 24px 16px;
    text-align: center;
    color: var(--muted);
  }
  .message p {
    margin: 0 0 12px;
  }
  .retry {
    min-height: var(--tap);
    padding: 0 18px;
    border: 1px solid var(--track);
    border-radius: var(--radius);
    color: var(--text);
  }
  .skeleton {
    display: flex;
    flex-direction: column;
    gap: 18px;
  }
  .skeleton div {
    height: 120px;
    border-radius: var(--radius);
    background: var(--surface);
    animation: pulse 1.4s ease-in-out infinite;
  }
  .skeleton div:first-child {
    height: 280px;
  }
</style>

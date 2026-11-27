<script>
  import { onMount } from 'svelte';
  import Header from '../components/Header.svelte';
  import { eventPath } from '../lib/router.svelte.js';
  import { i18n, t } from '../lib/i18n.svelte.js';

  let events = $state(null);
  let failed = $state(false);

  onMount(async () => {
    document.title = 'GFPV Link';
    try {
      const res = await fetch('/api/v2/events', { cache: 'no-store' });
      if (!res.ok) throw new Error(String(res.status));
      events = (await res.json()).events;
    } catch {
      failed = true;
    }
  });

  const fmtDate = (d) => (d ? new Date(`${d}T12:00:00`).toLocaleDateString(i18n.lang, { weekday: 'short', day: 'numeric', month: 'long', year: 'numeric' }) : '');
</script>

<Header />

<main>
  <h1 class="display">{t('home.title')}</h1>

  {#if failed}
    <p class="card empty">{t('home.error')}</p>
  {:else if events === null}
    <p class="muted">{t('sync.loading')}</p>
  {:else if !events.length}
    <p class="card empty">{t('home.empty')}</p>
  {:else}
    <div class="list">
      {#each events as ev (ev.slug)}
        <a class="card ev" class:live={ev.status === 'live'} href={eventPath(ev.slug)}>
          <span class="display name">{ev.name}</span>
          <span class="meta">
            <span class="muted">{fmtDate(ev.date)}</span>
            <span class="status display">{t(`home.${ev.status}`)}</span>
          </span>
        </a>
      {/each}
    </div>
  {/if}

  <div class="lang" role="group" aria-label="Language">
    {#each ['en', 'fr'] as l (l)}
      <button type="button" class="plain" aria-pressed={i18n.lang === l} onclick={() => (i18n.lang = l)}>{l.toUpperCase()}</button>
    {/each}
  </div>
</main>

<style>
  main {
    max-width: var(--content-max);
    margin: 0 auto;
    padding: 20px var(--gutter) 40px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  h1 {
    font-size: 36px;
    font-weight: 800;
  }
  .empty {
    padding: 20px 16px;
    margin: 0;
    color: var(--muted);
    text-align: center;
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .ev {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 14px;
    color: var(--text);
    text-decoration: none;
    border-left: 3px solid var(--track);
  }
  .ev:hover {
    background: var(--surface-2);
    color: var(--text);
  }
  .ev.live {
    border-left-color: var(--live);
  }
  .name {
    font-size: 24px;
    font-weight: 800;
  }
  .meta {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    font-size: 13px;
  }
  .status {
    font-size: 13px;
    letter-spacing: 0.12em;
    color: var(--muted);
  }
  .live .status {
    color: var(--live);
  }
  .lang {
    display: flex;
    gap: 4px;
    align-self: center;
    margin-top: 16px;
  }
  .lang button {
    min-width: var(--tap);
    min-height: 36px;
    text-align: center;
    border-radius: var(--radius-sm);
    font-size: 12px;
    font-weight: 700;
    color: var(--faint);
  }
  .lang button[aria-pressed='true'] {
    color: var(--text);
    background: var(--surface-2);
  }
</style>

<script>
  import EntryRow from '../components/EntryRow.svelte';
  import Tag from '../components/Tag.svelte';
  import { runningOrder, entries, isFinished, lastRace } from '../lib/model.js';
  import { heatTag, seedLabel, pilotName } from '../lib/labels.js';
  import { t } from '../lib/i18n.svelte.js';

  let { m, slug, me } = $props();

  const order = $derived(runningOrder(m));
  const cur = $derived(order.current);
  const finished = $derived(cur ? isFinished(m, cur) : false);
  const next = $derived(order.upcoming[0] ?? null);
  const deck = $derived(order.upcoming.slice(1, 7));
  const state = $derived(finished && m.live.state === 'idle' ? 'done' : m.live.state);
  const curResults = $derived(finished ? [...lastRace(m, cur.id).results].sort((a, b) => (a.position ?? 99) - (b.position ?? 99)) : []);

  // Progress strip: staging → racing → done.
  const steps = $derived({ idle: 0, staging: 1, racing: 2, done: 3 }[state] ?? 0);
  const heroLabel = $derived(
    state === 'racing' ? t('live.now') : state === 'staging' ? t('state.staging') : finished ? t('live.finished') : t('live.current'),
  );

  let open = $state(null);

  function short(heat) {
    return entries(m, heat)
      .map((e) => (e.pilotId != null ? (e.pilotId === me ? '★ ' : '') + pilotName(m, e.pilotId) : seedLabel(m, e.seed)))
      .join(' · ');
  }
  const hasMe = (heat) => me != null && entries(m, heat).some((e) => e.pilotId === me);
</script>

{#if !m.heats.length}
  <p class="empty card">{t('live.empty')}</p>
{:else}
  {#if cur}
    <section class="hero state-{state}" aria-label={heroLabel}>
      <div class="top">
        <div class="pills">
          {#if state === 'racing'}
            <span class="pill live display"><span class="dot pulse"></span>LIVE</span>
          {:else if state === 'staging'}
            <span class="pill staging display">{t('state.staging')}</span>
          {/if}
          <span class="eyebrow">{heroLabel}</span>
        </div>
        <Tag tag={heatTag(m, cur)} />
      </div>
      <div class="title">
        <h1 class="display">{cur.name}</h1>
        <span class="state display">{t(`state.${state}`)}</span>
      </div>
      <div class="strip" aria-hidden="true">
        {#each [1, 2, 3] as i (i)}<span class:on={i <= steps}></span>{/each}
      </div>
      <div class="rows">
        {#if finished}
          {#each curResults as result (result.pilot_id)}
            <EntryRow {m} {slug} heat={cur} {result} {me} size="lg" />
          {/each}
        {:else}
          {#each entries(m, cur) as entry (entry.node)}
            <EntryRow {m} {slug} heat={cur} {entry} {me} size="lg" showMhz />
          {/each}
        {/if}
      </div>
    </section>
  {:else}
    <p class="empty card">{t('live.waiting')}</p>
  {/if}

  {#if next}
    <section class="card next" aria-label={t('live.next')}>
      <div class="head">
        <div>
          <span class="eyebrow next-label">{t('live.next')}</span>
          <h2 class="display">{next.name}</h2>
        </div>
        <Tag tag={heatTag(m, next)} />
      </div>
      {#each entries(m, next) as entry (entry.node)}
        <EntryRow {m} {slug} heat={next} {entry} {me} showMhz />
      {/each}
    </section>
  {:else if cur}
    <p class="empty card">{t('live.noNext')}</p>
  {/if}

  {#if deck.length}
    <section class="deck" aria-label={t('live.deck')}>
      <h3 class="eyebrow">{t('live.deck')}</h3>
      {#each deck as heat (heat.id)}
        {@const tag = heatTag(m, heat)}
        <div class="card deck-item" class:mine={hasMe(heat)}>
          <button type="button" class="plain deck-head" aria-expanded={open === heat.id} onclick={() => (open = open === heat.id ? null : heat.id)}>
            <span class="display deck-name">{heat.name}</span>
            <span class="deck-pilots">{short(heat)}</span>
            {#if tag}<span class="display deck-tag" style:color={tag.tone}>{tag.text}</span>{/if}
          </button>
          {#if open === heat.id}
            {#each entries(m, heat) as entry (entry.node)}
              <EntryRow {m} {slug} {heat} {entry} {me} showMhz />
            {/each}
          {/if}
        </div>
      {/each}
    </section>
  {/if}
{/if}

<style>
  .empty {
    padding: 20px 16px;
    color: var(--muted);
    text-align: center;
    margin: 0;
  }
  .hero {
    background: linear-gradient(180deg, var(--hero-from) 0%, var(--surface) 100%);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    overflow: hidden;
  }
  .hero.state-racing {
    border-color: var(--live);
  }
  .hero.state-staging {
    border-color: var(--staging);
  }
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 12px 14px 0;
  }
  .pills {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .pill {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 8px 2px;
    border-radius: 2px;
    color: var(--on-chip);
    font-weight: 800;
    font-size: 13px;
    letter-spacing: 0.12em;
  }
  .pill.live {
    background: var(--brand);
    color: var(--on-brand);
  }
  .pill.live .dot {
    background: var(--on-brand);
  }
  .pill.staging {
    background: var(--staging);
  }
  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--on-chip);
  }
  .title {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    padding: 6px 14px 12px;
  }
  h1 {
    font-size: clamp(40px, 13vw, 56px);
    font-weight: 800;
    line-height: 1;
    letter-spacing: 0.02em;
  }
  .state {
    font-size: 14px;
    letter-spacing: 0.12em;
    color: var(--muted);
    white-space: nowrap;
  }
  .state-racing .state {
    color: var(--live);
  }
  .state-staging .state {
    color: var(--staging);
  }
  .strip {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 2px;
    padding: 0 14px 12px;
  }
  .strip span {
    height: 3px;
    background: var(--track);
  }
  .strip span.on {
    background: var(--muted);
  }
  .state-racing .strip span.on {
    background: var(--live);
  }
  .state-staging .strip span.on {
    background: var(--staging);
  }
  .state-done .strip span.on {
    background: var(--next);
  }
  .rows {
    border-top: 1px solid var(--line);
  }
  .rows :global(.row:first-child) {
    border-top: 0;
  }

  .next {
    border-top: 2px solid var(--next);
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 12px 14px 8px;
  }
  .head > div {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .next-label {
    color: var(--next);
  }
  h2 {
    font-size: 32px;
    font-weight: 800;
    line-height: 1;
  }

  .deck {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .deck-item.mine {
    border-color: var(--accent);
  }
  .deck-head {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 52px;
    padding: 10px 14px;
  }
  .deck-name {
    font-size: 20px;
    font-weight: 800;
    min-width: 74px;
  }
  .deck-pilots {
    flex: 1;
    min-width: 0;
    font-size: 12px;
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .deck-tag {
    font-size: 11px;
    letter-spacing: 0.1em;
    white-space: nowrap;
  }
</style>

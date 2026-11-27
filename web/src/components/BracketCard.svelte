<script>
  // One bracket race. Before it runs: frequencies and pilots (or "Race 8 · 4th" while
  // undecided). After: finishing order with ADV / TO LOWER / OUT.
  import FreqChip from './FreqChip.svelte';
  import { entries, lastRace, outcome, feeds } from '../lib/model.js';
  import { seedLabel, outcomeLabel, outcomeColor, pilotName } from '../lib/labels.js';
  import { podiumColor } from '../lib/format.js';
  import { eventPath } from '../lib/router.svelte.js';
  import { t, ordinal } from '../lib/i18n.svelte.js';

  let {
    m,
    slug,
    heat,
    me,
    status,
    compact = false,
    big = false,
    roundLabel = '',
    dim = false,
    related = false,
    onjump = null,
    onhover = null,
  } = $props();

  const side = $derived(m.bracket.get(heat.id)?.side ?? 'upper');
  const done = $derived(status === 'done');
  const rows = $derived.by(() => {
    if (done) {
      return [...lastRace(m, heat.id).results]
        .sort((a, b) => (a.position ?? 99) - (b.position ?? 99))
        .map((r) => ({ key: `p${r.pilot_id}`, pilotId: r.pilot_id, position: r.position, o: outcome(m, heat, r.position) }));
    }
    return entries(m, heat).map((e) => ({ key: `n${e.node}`, ...e }));
  });
  const mine = $derived(me != null && rows.some((r) => r.pilotId === me));
  const out = $derived(feeds(m, heat));
  const tagText = $derived(status === 'live' ? (m.live.state === 'racing' ? t('tag.live') : t('tag.now')) : t(`tag.${status}`));
</script>

<article
  id="heat-{heat.id}"
  class="card bc side-{side} st-{status}"
  class:compact
  class:big
  class:mine={mine && !done}
  class:dim
  class:related
  onmouseenter={() => onhover?.(heat.id)}
  onmouseleave={() => onhover?.(null)}
  onfocusin={() => onhover?.(heat.id)}
  onfocusout={() => onhover?.(null)}
>
  <header>
    <div class="name-line">
      <span class="display name">{heat.name}</span>
      {#if roundLabel}<span class="round">{roundLabel}</span>{/if}
    </div>
    <span class="display st">{tagText}</span>
  </header>

  {#each rows as r (r.key)}
    {@const isMe = r.pilotId != null && r.pilotId === me}
    <svelte:element
      this={r.pilotId != null ? 'a' : 'div'}
      href={r.pilotId != null ? eventPath(slug, 'pilot', r.pilotId) : undefined}
      class="slot"
      class:me={isMe}
      class:out={r.o === 'out'}
    >
      {#if done}
        <span class="display pos" style:color={podiumColor(r.position) === 'var(--track)' ? 'var(--faint)' : podiumColor(r.position)}>{r.position ?? '–'}</span>
      {:else}
        <FreqChip freq={r.freq} size="sm" />
      {/if}
      {#if r.pilotId != null}
        <span class="display who">{isMe ? '★ ' : ''}{pilotName(m, r.pilotId)}</span>
      {:else}
        <span class="tbd">{seedLabel(m, r.seed)}</span>
      {/if}
      {#if done && r.o}
        <span class="display badge" style:color={outcomeColor(r.o, r.position)}>{outcomeLabel(r.o, r.position)}</span>
      {:else if !compact && r.pilotId != null && r.seed}
        <span class="from">{seedLabel(m, r.seed)}</span>
      {/if}
    </svelte:element>
  {/each}

  {#if !compact || big}
    <footer>
      {#if side === 'final'}
        {t('bracket.podium')}
      {:else if out.length}
        →
        {#each out as f, i (f.heat.id)}
          {#if i}<span class="sep"> · </span>{/if}
          {#if onjump}
            <button type="button" class="plain jump" onclick={() => onjump(f.heat.id)}>{f.heat.name}</button>
          {:else}
            <span>{f.heat.name}</span>
          {/if}
          ({f.ranks.map(ordinal).join(', ')})
        {/each}
      {/if}
    </footer>
  {/if}
</article>

<style>
  .bc {
    border-top: 2px solid var(--upper);
    transition: opacity 0.15s ease, border-color 0.15s ease;
    scroll-margin-top: 140px;
  }
  .side-lower {
    border-top-color: var(--lower);
  }
  .side-final {
    border-color: var(--final);
    border-top: 3px solid var(--final);
  }
  .st-done {
    opacity: 0.82;
  }
  .mine {
    border-color: var(--accent);
  }
  .st-next {
    border-color: var(--accent);
  }
  .st-live {
    border-color: var(--live);
    border-top-color: var(--live);
  }
  .dim {
    opacity: 0.3;
  }
  .related {
    border-color: var(--text);
    opacity: 1;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 8px 12px 6px;
  }
  .name-line {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
  }
  .name {
    font-size: 20px;
    font-weight: 800;
    white-space: nowrap;
  }
  .big .name {
    font-size: 26px;
  }
  .round {
    font-size: 11px;
    color: var(--faint);
    letter-spacing: 0.06em;
    text-transform: uppercase;
    white-space: nowrap;
  }
  .st {
    flex-shrink: 0;
    font-size: 11px;
    font-weight: 800;
    letter-spacing: 0.12em;
    padding: 2px 7px 1px;
    border-radius: 2px;
    border: 1px solid var(--track);
    color: var(--muted);
  }
  .st-done .st {
    color: var(--faint);
  }
  .st-live .st {
    background: var(--live);
    border-color: var(--live);
    color: var(--on-chip);
  }
  .st-next .st {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--on-chip);
  }
  .slot {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 40px;
    padding: 0 12px;
    border-top: 1px solid var(--line-soft);
    color: var(--text);
    text-decoration: none;
  }
  a.slot:hover {
    background: var(--surface-2);
    color: var(--text);
  }
  .slot.me {
    background: var(--accent-tint);
  }
  .pos {
    min-width: 40px;
    text-align: center;
    font-size: 20px;
    font-weight: 800;
  }
  .who {
    flex: 1;
    min-width: 0;
    font-size: 18px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .me .who {
    color: var(--accent);
  }
  .out .who {
    color: var(--faint);
    text-decoration: line-through;
  }
  .tbd {
    flex: 1;
    min-width: 0;
    font-size: 13px;
    font-style: italic;
    color: var(--faint);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .badge {
    font-size: 12px;
    letter-spacing: 0.08em;
    white-space: nowrap;
  }
  .from {
    font-size: 11px;
    color: var(--faint);
    white-space: nowrap;
  }
  footer {
    padding: 6px 12px 8px;
    border-top: 1px solid var(--line-soft);
    font-size: 11px;
    color: var(--faint);
  }
  .jump {
    color: var(--muted);
    text-decoration: underline;
    text-underline-offset: 2px;
    min-height: 24px;
  }
  .jump:hover {
    color: var(--text);
  }

  /* Desktop columns */
  .compact header {
    padding: 6px 10px 5px;
  }
  .compact .name {
    font-size: 17px;
  }
  .compact.big .name {
    font-size: 26px;
  }
  .compact .slot {
    min-height: 30px;
    gap: 8px;
    padding: 0 10px;
  }
  .compact .who {
    font-size: 16px;
  }
  .compact .pos {
    min-width: 28px;
    font-size: 17px;
  }
  .compact .badge {
    font-size: 11px;
  }
  .compact.big .slot {
    min-height: 40px;
  }
</style>

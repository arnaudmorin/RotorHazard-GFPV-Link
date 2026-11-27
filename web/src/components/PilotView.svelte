<script>
  // A pilot's day: next heat with frequency and countdown, stats, and every result.
  // Used by the Me tab (isMe) and by /e/<slug>/pilot/<id>.
  import EntryRow from './EntryRow.svelte';
  import FreqChip from './FreqChip.svelte';
  import Tag from './Tag.svelte';
  import { nextHeatFor, entries, pilotResults, bestLap, rankingFor, bracketStatus, outcome } from '../lib/model.js';
  import { heatTag, outcomeLabel, outcomeColor } from '../lib/labels.js';
  import { ms, podiumColor } from '../lib/format.js';
  import { t } from '../lib/i18n.svelte.js';

  let { m, slug, pilotId, me, isMe = false, onchange = null, onclaim = null } = $props();

  const pilot = $derived(m.pilotById.get(pilotId));
  const next = $derived(nextHeatFor(m, pilotId));
  const results = $derived(pilotResults(m, pilotId));
  const rank = $derived(rankingFor(m, pilotId));
  const best = $derived(bestLap(m, pilotId));
  const isCurrentLive = $derived(next && next.ahead === 0);

  const status = $derived.by(() => {
    const parts = [];
    if (rank?.cls.kind === 'qualifier') parts.push(t('status.seed', { n: rank.row.position }));
    for (const c of m.classes) {
      if (c.kind !== 'bracket') continue;
      const s = bracketStatus(m, pilotId, c.id);
      if (!s) continue;
      if (s.status === 'out') parts.push(t('status.out'));
      else if (s.status === 'podium') parts.push(t('status.podium', { n: s.position }));
      else if (s.side) parts.push(t(`status.${s.side}`));
    }
    return parts.join(' · ');
  });

  const stats = $derived([
    { label: t('stat.rank'), value: rank ? `P${rank.row.position}` : '—' },
    { label: t('stat.bestLap'), value: ms(best) },
    rank?.row.metric && rank.cls.ranking_label
      ? { label: rank.cls.ranking_label, value: rank.row.metric }
      : { label: t('stat.races'), value: String(results.length) },
  ]);

  function raceTitle({ heat, race }) {
    const tag = heatTag(m, heat);
    if (m.bracket.has(heat.id)) return `${heat.name} · ${tag.text}`;
    return `${heat.name} · ${t('race.round', { n: race.round })}`;
  }
</script>

{#if !pilot}
  <p class="card empty">{t('pilot.unknown')}</p>
{:else}
  <section class="who">
    <div class="id">
      {#if isMe}<span class="eyebrow accent">{t('me.you')}</span>{/if}
      <h1 class="display" class:mine={pilotId === me}>{pilot.callsign}</h1>
      {#if pilot.name || status}
        <span class="muted small">{[pilot.name, status].filter(Boolean).join(' · ')}</span>
      {/if}
    </div>
    {#if onchange}
      <button type="button" class="plain btn" onclick={onchange}>{t('me.change')}</button>
    {:else if onclaim}
      <button type="button" class="plain btn" onclick={onclaim}>{t('me.isMe')}</button>
    {/if}
  </section>

  {#if next}
    {@const tag = heatTag(m, next.heat)}
    <section class="card nextcard" class:live={isCurrentLive && m.live.state === 'racing'}>
      <div class="head">
        <span class="eyebrow accent">{isMe ? t('me.nextRace') : t('pilot.nextRace')}</span>
        <Tag {tag} />
      </div>
      <div class="big">
        <h2 class="display">{next.heat.name}</h2>
        <FreqChip freq={next.entry.freq} size="lg" />
      </div>
      <div class="countdown">
        <div class="line">
          <span class="display count">
            {t(`${isMe ? 'me' : 'pilot'}.${next.ahead === 0 ? 'upNow' : next.ahead === 1 ? 'aheadOne' : 'ahead'}`, { n: next.ahead })}
          </span>
          {#if isMe && next.ahead > 0 && next.ahead <= 2}<span class="muted small">{t('me.getReady')}</span>{/if}
        </div>
        {#if next.ahead > 0}
          {@const shown = next.before.slice(0, 3)}
          <div class="steps" style:grid-template-columns="repeat({shown.length + 1}, minmax(0, 1fr))">
            {#each shown as h, i (h.id)}
              <div class="step">
                <span class="bar" class:now={i === 0 && m.live.state === 'racing'} class:pulse={i === 0 && m.live.state === 'racing'}></span>
                <span class="small muted">{h.name}{i === 0 && m.live.state === 'racing' ? ` · ${t('me.live')}` : ''}</span>
              </div>
            {/each}
            <div class="step">
              <span class="bar you"></span>
              <span class="small you-label">{next.heat.name}{isMe ? ' · ★' : ''}</span>
            </div>
          </div>
        {/if}
      </div>
      <div class="rows">
        {#each entries(m, next.heat) as entry (entry.node)}
          <EntryRow {m} {slug} heat={next.heat} {entry} {me} />
        {/each}
      </div>
    </section>
  {:else}
    <p class="card empty">{t('me.noNext')}</p>
  {/if}

  <section class="stats">
    {#each stats as s (s.label)}
      <div class="card stat">
        <span class="stat-label">{s.label}</span>
        <span class="display stat-value" class:long={s.value.length > 6}>{s.value}</span>
      </div>
    {/each}
  </section>

  <section class="races">
    <h3 class="eyebrow">{isMe ? t('me.races') : t('pilot.races')}</h3>
    {#each results as item (item.race.id)}
      {@const o = outcome(m, item.heat, item.result.position)}
      <div class="card race">
        <div class="race-pos display" style:border-right-color={podiumColor(item.result.position)}>
          {item.result.position != null ? `P${item.result.position}` : '–'}
        </div>
        <div class="race-body">
          <div class="race-head">
            <span class="display race-name">{raceTitle(item)}</span>
            {#if o && o !== 'podium'}<span class="display badge" style:color={outcomeColor(o)}>{outcomeLabel(o)}</span>{/if}
          </div>
          <span class="small muted">
            {t('race.laps')} {item.result.laps.map(ms).join(' · ')} · {t('race.total')} {ms(item.result.total_ms)}
          </span>
        </div>
      </div>
    {:else}
      <p class="card empty">{t('races.none')}</p>
    {/each}
  </section>
{/if}

<style>
  .empty {
    padding: 20px 16px;
    margin: 0;
    color: var(--muted);
    text-align: center;
  }
  .small {
    font-size: 12px;
  }
  .accent {
    color: var(--accent);
  }
  .who {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px;
  }
  .id {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  h1 {
    font-size: clamp(40px, 14vw, 56px);
    font-weight: 800;
    line-height: 0.95;
    letter-spacing: 0.02em;
    overflow-wrap: anywhere;
  }
  h1.mine {
    color: var(--text);
  }
  .btn {
    flex-shrink: 0;
    min-height: var(--tap);
    padding: 0 14px;
    display: inline-flex;
    align-items: center;
    border: 1px solid var(--track);
    border-radius: var(--radius);
    font-size: 13px;
    font-weight: 600;
  }
  .btn:hover {
    border-color: var(--muted);
  }

  .nextcard {
    border-color: var(--accent);
  }
  .nextcard.live {
    border-color: var(--live);
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 12px 14px 4px;
  }
  .big {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 0 14px 12px;
  }
  h2 {
    font-size: 46px;
    font-weight: 800;
    line-height: 1;
  }
  .countdown {
    padding: 12px 14px;
    border-top: 1px solid var(--line-soft);
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .line {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .count {
    font-size: 22px;
  }
  .steps {
    display: grid;
    gap: 4px;
  }
  .step {
    display: flex;
    flex-direction: column;
    gap: 5px;
    min-width: 0;
  }
  .step span:last-child {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .bar {
    height: 4px;
    background: var(--track);
  }
  .bar.now {
    background: var(--live);
  }
  .bar.you {
    background: var(--accent);
  }
  .you-label {
    color: var(--accent);
    font-weight: 700;
  }
  .rows {
    border-top: 1px solid var(--line-soft);
  }
  .rows :global(.row:first-child) {
    border-top: 0;
  }

  .stats {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
  }
  .stat {
    padding: 10px 10px 9px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .stat-label {
    font-size: 11px;
    color: var(--muted);
    letter-spacing: 0.06em;
    text-transform: uppercase;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .stat-value {
    font-size: 26px;
    font-weight: 800;
    line-height: 1;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .stat-value.long {
    font-size: clamp(17px, 5.4vw, 24px);
  }

  .races {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .race {
    display: flex;
  }
  .race-pos {
    width: 56px;
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    background: var(--surface-2);
    border-right: 3px solid;
    font-size: 26px;
    font-weight: 800;
  }
  .race-body {
    flex: 1;
    min-width: 0;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .race-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .race-name {
    font-size: 18px;
  }
  .badge {
    font-size: 11px;
    letter-spacing: 0.1em;
    white-space: nowrap;
  }
</style>

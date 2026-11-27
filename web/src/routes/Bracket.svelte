<script>
  // Bracket view. Phone: Upper / Lower / Final tabs, one section per round.
  // Wide screen: upper and lower rows of round columns, the final on the right.
  // Focus: only the race running now, the next one and your race.
  import { tick } from 'svelte';
  import BracketCard from '../components/BracketCard.svelte';
  import { bracketLayout, heatStatus, runningOrder, nextHeatFor, feeders, feeds, isFinished } from '../lib/model.js';
  import { formatLabel } from '../lib/labels.js';
  import { wideScreen } from '../lib/media.svelte.js';
  import { load, save } from '../lib/storage.js';
  import { t } from '../lib/i18n.svelte.js';

  let { m, slug, me } = $props();

  const brackets = $derived(m.classes.filter((c) => c.kind === 'bracket'));
  const curHeat = $derived(m.heatById.get(m.live.current_heat_id));
  let picked = $state(null);
  const classId = $derived.by(() => {
    if (picked != null && brackets.some((c) => c.id === picked)) return picked;
    if (curHeat && brackets.some((c) => c.id === curHeat.class_id)) return curHeat.class_id;
    return brackets[brackets.length - 1]?.id ?? null;
  });
  const cls = $derived(m.classById.get(classId));
  const layout = $derived(classId != null ? bracketLayout(m, classId) : null);
  const order = $derived(runningOrder(m));
  const status = (heat) => heatStatus(m, heat, order);

  let focus = $state(load('gfpv.bracketFocus', false));
  function toggleFocus() {
    focus = !focus;
    save('gfpv.bracketFocus', focus);
  }

  // Phone tabs: default to the side of the race running now.
  const sides = $derived(['upper', 'lower', 'final'].filter((s) => (s === 'final' ? layout?.final.length : layout?.[s].length)));
  let pickedSide = $state(null);
  const side = $derived.by(() => {
    if (pickedSide && sides.includes(pickedSide)) return pickedSide;
    const s = curHeat?.class_id === classId ? m.bracket.get(curHeat.id)?.side : null;
    return s && sides.includes(s) ? s : sides[0];
  });

  const inClass = (h) => h && h.class_id === classId;
  const focusSections = $derived.by(() => {
    const out = [];
    const shown = new Set();
    const add = (title, tone, heat, meta = '') => {
      if (!inClass(heat) || shown.has(heat.id)) return;
      shown.add(heat.id);
      out.push({ title, tone, meta, heat });
    };
    if (order.current && !isFinished(m, order.current)) {
      add(m.live.state === 'racing' ? t('live.now') : t('live.current'), 'var(--live)', order.current);
    }
    add(t('live.next'), 'var(--accent)', order.upcoming[0]);
    if (me != null) {
      const mine = nextHeatFor(m, me);
      if (mine) add(t('bracket.yourRace'), 'var(--accent)', mine.heat, mine.ahead === 1 ? t('me.aheadOne') : t('me.ahead', { n: mine.ahead }));
    }
    return out;
  });

  const roundLabel = (heat) => {
    const b = m.bracket.get(heat.id);
    if (!b) return '';
    return b.side === 'final' ? t('bracket.grandFinal') : `${t(`side.${b.side}`)} · R${b.round}`;
  };

  // Desktop: hovering a race highlights where its pilots come from and go to.
  let hover = $state(null);
  const relatedIds = $derived.by(() => {
    if (hover == null) return null;
    const h = m.heatById.get(hover);
    if (!h) return null;
    return new Set([hover, ...feeders(m, h).map((x) => x.id), ...feeds(m, h).map((f) => f.heat.id)]);
  });

  async function jump(heatId) {
    const b = m.bracket.get(heatId);
    focus = false;
    if (b) pickedSide = b.side;
    await tick();
    const el = document.getElementById(`heat-${heatId}`);
    el?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    el?.focus?.({ preventScroll: true });
  }

  const cols = $derived(layout ? Math.max(layout.upper.length, layout.lower.length) : 0);
</script>

{#if !brackets.length || !layout}
  <p class="card empty">{t('bracket.none')}</p>
{:else}
  <div class="bar">
    <div class="info">
      {#if brackets.length > 1}
        <div class="classes" role="tablist">
          {#each brackets as c (c.id)}
            <button type="button" role="tab" class="plain" aria-selected={c.id === classId} onclick={() => (picked = c.id)}>{c.name}</button>
          {/each}
        </div>
      {:else}
        <h1 class="display">{cls.name}</h1>
      {/if}
      <span class="muted small">
        {[formatLabel(cls.format), t('bracket.progress', { done: layout.done, total: layout.total })].filter(Boolean).join(' · ')}
      </span>
    </div>
    <button type="button" class="plain focus display" aria-pressed={focus} onclick={toggleFocus}>
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="3" /><path d="M3 8V3h5M16 3h5v5M21 16v5h-5M8 21H3v-5" /></svg>
      {t('bracket.focus')}
    </button>
  </div>

  {#if focus}
    <p class="muted small hint">{t('bracket.focusHint')}</p>
    {#if focusSections.length}
      <div class="focus-grid">
        {#each focusSections as sec (sec.heat.id)}
          <section class="sec">
            <div class="sec-head">
              <h2 class="display" style:color={sec.tone}>{sec.title}</h2>
              <span class="rule"></span>
              <span class="meta">{sec.meta}</span>
            </div>
            <BracketCard {m} {slug} heat={sec.heat} {me} status={status(sec.heat)} roundLabel={roundLabel(sec.heat)} onjump={jump} />
          </section>
        {/each}
      </div>
    {:else}
      <p class="card empty">{t('bracket.nothingNow')}</p>
    {/if}
  {:else if wideScreen.matches}
    <div class="scroller">
      <div class="grid" style:grid-template-columns="repeat({cols}, minmax(210px, 1fr)) {layout.final.length ? 'minmax(240px, 1.1fr)' : ''}">
        {#each [['upper', 1], ['lower', 3]] as [s, row] (s)}
          {#if layout[s].length}
            <div class="row-title" style:grid-row={row} style:grid-column="1 / {cols + 1}">
              <span class="skew display" style:background="var(--{s})">{t(`bracket.${s}Title`)}</span>
              <span class="rule"></span>
            </div>
            {#each layout[s] as heats, i (i)}
              <div class="col" style:grid-row={row + 1} style:grid-column={i + 1}>
                <span class="col-title">{t('bracket.round', { n: i + 1 })}</span>
                <div class="col-cards">
                  {#each heats as heat (heat.id)}
                    <BracketCard
                      {m}
                      {slug}
                      {heat}
                      {me}
                      status={status(heat)}
                      compact
                      dim={relatedIds != null && !relatedIds.has(heat.id)}
                      related={relatedIds != null && relatedIds.has(heat.id) && heat.id !== hover}
                      onhover={(id) => (hover = id)}
                    />
                  {/each}
                </div>
              </div>
            {/each}
          {/if}
        {/each}
        {#if layout.final.length}
          <div class="final-col" style:grid-column={cols + 1}>
            <span class="skew display" style:background="var(--final)">{t('bracket.grandFinal')}</span>
            {#each layout.final as heat (heat.id)}
              <BracketCard
                {m}
                {slug}
                {heat}
                {me}
                status={status(heat)}
                compact
                big
                dim={relatedIds != null && !relatedIds.has(heat.id)}
                related={relatedIds != null && relatedIds.has(heat.id) && heat.id !== hover}
                onhover={(id) => (hover = id)}
              />
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {:else}
    <div class="sides" role="tablist" aria-label="Bracket side">
      {#each sides as s (s)}
        <button
          type="button"
          role="tab"
          class="plain display"
          aria-selected={side === s}
          style:--tone="var(--{s})"
          onclick={() => (pickedSide = s)}
        >
          {t(`side.${s}`)}
        </button>
      {/each}
    </div>

    {#each side === 'final' ? [layout.final] : layout[side] as heats, i (i)}
      {@const done = heats.filter((h) => status(h) === 'done').length}
      <section class="sec">
        <div class="sec-head">
          <h2 class="display" style:color="var(--{side})">{side === 'final' ? t('bracket.grandFinal') : t('bracket.round', { n: i + 1 })}</h2>
          <span class="rule"></span>
          <span class="meta">{done === heats.length ? t('bracket.complete') : t('bracket.doneCount', { done, total: heats.length })}</span>
        </div>
        {#each heats as heat (heat.id)}
          <BracketCard {m} {slug} {heat} {me} status={status(heat)} onjump={jump} />
        {/each}
      </section>
    {/each}
  {/if}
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
  .bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .info {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  h1 {
    font-size: 26px;
    font-weight: 800;
  }
  .classes {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .classes button {
    min-height: 36px;
    padding: 0 12px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    font-family: var(--font-display);
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .classes button[aria-selected='true'] {
    border-color: var(--accent);
    color: var(--text);
  }
  .focus {
    flex-shrink: 0;
    min-height: var(--tap);
    padding: 0 14px;
    display: inline-flex;
    align-items: center;
    gap: 8px;
    border: 1px solid var(--track);
    border-radius: var(--radius);
    font-size: 15px;
    letter-spacing: 0.1em;
  }
  .focus[aria-pressed='true'] {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--on-chip);
  }
  .hint {
    margin: -8px 0 0;
  }

  .sides {
    display: grid;
    grid-auto-columns: minmax(0, 1fr);
    grid-auto-flow: column;
    gap: 3px;
    padding: 3px;
    background: var(--surface);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    position: sticky;
    top: calc(61px + env(safe-area-inset-top));
    z-index: 5;
  }
  .sides button {
    min-height: 40px;
    text-align: center;
    border-radius: var(--radius-sm);
    font-size: 15px;
    letter-spacing: 0.1em;
    color: var(--muted);
  }
  .sides button[aria-selected='true'] {
    background: var(--tone);
    color: var(--on-chip);
  }

  .sec {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .sec-head {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .sec-head h2 {
    font-size: 14px;
    letter-spacing: 0.14em;
  }
  .rule {
    flex: 1;
    height: 1px;
    background: var(--line-soft);
  }
  .meta {
    font-size: 11px;
    color: var(--faint);
  }
  .focus-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
    gap: 18px;
  }

  /* Wide screens */
  .scroller {
    overflow-x: auto;
    padding-bottom: 8px;
  }
  .grid {
    display: grid;
    column-gap: 24px;
    row-gap: 10px;
    min-width: max-content;
  }
  .row-title {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .row-title:not(:first-child) {
    margin-top: 18px;
  }
  .skew {
    align-self: flex-start;
    padding: 3px 12px 2px;
    transform: skewX(-12deg);
    color: var(--on-chip);
    font-size: 14px;
    font-weight: 800;
    letter-spacing: 0.16em;
    white-space: nowrap;
  }
  .col {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .col-title {
    font-size: 11px;
    color: var(--faint);
    letter-spacing: 0.1em;
    text-transform: uppercase;
  }
  .col-cards {
    flex: 1;
    display: flex;
    flex-direction: column;
    justify-content: space-around;
    gap: 10px;
  }
  .final-col {
    grid-row: 1 / 5;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 10px;
    padding-left: 12px;
    border-left: 1px dashed var(--track);
  }
</style>

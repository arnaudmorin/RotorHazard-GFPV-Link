<script>
  import EntryRow from '../components/EntryRow.svelte';
  import Tag from '../components/Tag.svelte';
  import { classHeats, races } from '../lib/model.js';
  import { heatTag, pilotName } from '../lib/labels.js';
  import { podiumColor } from '../lib/format.js';
  import { eventPath } from '../lib/router.svelte.js';
  import { t } from '../lib/i18n.svelte.js';

  let { m, slug, me } = $props();

  // Default: the class of the current heat, else the first class with a ranking.
  const defaultClass = $derived(
    m.heatById.get(m.live.current_heat_id)?.class_id ?? m.classes.find((c) => c.ranking?.length)?.id ?? m.classes[0]?.id ?? null,
  );
  let picked = $state(null);
  const classId = $derived(picked != null && m.classById.has(picked) ? picked : defaultClass);
  const cls = $derived(m.classById.get(classId));

  const raced = $derived(
    classId == null
      ? []
      : classHeats(m, classId)
          .flatMap((heat) => races(m, heat.id).map((race) => ({ heat, race })))
          .sort((a, b) => (b.race.started_at ?? 0) - (a.race.started_at ?? 0) || b.race.id - a.race.id),
  );
  const sorted = (race) => [...race.results].sort((a, b) => (a.position ?? 99) - (b.position ?? 99));
</script>

{#if !m.classes.length}
  <p class="card empty">{t('results.noClasses')}</p>
{:else}
  {#if m.classes.length > 1}
    <div class="switch" role="tablist">
      {#each m.classes as c (c.id)}
        <button type="button" role="tab" class="plain" aria-selected={c.id === classId} onclick={() => (picked = c.id)}>{c.name}</button>
      {/each}
    </div>
  {/if}

  {#if cls?.ranking?.length || cls?.kind !== 'bracket'}
  <section class="card ranking">
    <div class="head">
      <h2 class="eyebrow">{t('results.ranking')}</h2>
      {#if cls?.ranking_label}<span class="muted small">{cls.ranking_label}</span>{/if}
    </div>
    {#each cls?.ranking ?? [] as row (row.pilot_id)}
      <a class="rank" class:me={row.pilot_id === me} href={eventPath(slug, 'pilot', row.pilot_id)}>
        <span class="pos display" style:border-color={podiumColor(row.position)}>{row.position}</span>
        <span class="name display">{row.pilot_id === me ? '★ ' : ''}{pilotName(m, row.pilot_id)}</span>
        <span class="metric">{row.metric ?? ''}</span>
      </a>
    {:else}
      <p class="muted pad">{t('results.noRanking')}</p>
    {/each}
  </section>
  {/if}

  {#if raced.length}
    <section class="races">
      <h3 class="eyebrow">{t('results.races')}</h3>
      {#each raced as { heat, race } (race.id)}
        <div class="card">
          <div class="race-head">
            <span class="display race-name">{heat.name}</span>
            {#if m.bracket.has(heat.id)}
              <Tag tag={heatTag(m, heat)} />
            {:else}
              <span class="muted small">{t('race.round', { n: race.round })}</span>
            {/if}
          </div>
          {#each sorted(race) as result (result.pilot_id)}
            <EntryRow {m} {slug} {heat} {result} {me} />
          {/each}
        </div>
      {/each}
    </section>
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
  .pad {
    padding: 12px 14px;
    margin: 0;
  }
  .switch {
    display: flex;
    gap: 4px;
    padding: 4px;
    background: var(--surface);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    overflow-x: auto;
    scrollbar-width: none;
  }
  .switch button {
    flex: 1 0 auto;
    min-height: 40px;
    padding: 0 14px;
    text-align: center;
    border-radius: var(--radius-sm);
    font-family: var(--font-display);
    font-weight: 700;
    font-size: 15px;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--muted);
    white-space: nowrap;
  }
  .switch button[aria-selected='true'] {
    background: var(--brand);
    color: var(--on-brand);
  }
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    padding: 12px 14px 8px;
  }
  .rank {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: var(--tap);
    padding: 8px 14px;
    border-top: 1px solid var(--line-soft);
    color: var(--text);
    text-decoration: none;
  }
  .rank:hover {
    background: var(--surface-2);
    color: var(--text);
  }
  .rank.me {
    background: var(--accent-tint);
  }
  .rank.me .name {
    color: var(--accent);
  }
  .pos {
    width: 46px;
    padding-left: 4px;
    flex-shrink: 0;
    text-align: center;
    font-size: 24px;
    font-weight: 800;
    border-left: 3px solid;
  }
  .name {
    flex: 1;
    min-width: 0;
    font-size: 19px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .metric {
    font-size: 13px;
    color: var(--muted);
    text-align: right;
  }
  .races {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .race-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 10px 14px 8px;
  }
  .race-name {
    font-size: 20px;
    font-weight: 800;
  }
</style>

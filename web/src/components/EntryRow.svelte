<script>
  // One pilot line in a heat: frequency chip (or finishing position), callsign,
  // where the pilot comes from, and MHz / outcome on the right. Links to the pilot page.
  import FreqChip from './FreqChip.svelte';
  import { ms, podiumColor } from '../lib/format.js';
  import { seedLabel, outcomeLabel, outcomeColor, pilotName } from '../lib/labels.js';
  import { outcome } from '../lib/model.js';
  import { t } from '../lib/i18n.svelte.js';
  import { eventPath } from '../lib/router.svelte.js';

  let { m, slug, heat, entry = null, result = null, me = null, size = 'md', showMhz = false } = $props();

  const pilotId = $derived(result ? result.pilot_id : entry?.pilotId ?? null);
  const isMe = $derived(pilotId != null && pilotId === me);
  const o = $derived(result ? outcome(m, heat, result.position) : null);
  const from = $derived(entry?.seed ? seedLabel(m, entry.seed) : '');
</script>

<svelte:element
  this={pilotId != null ? 'a' : 'div'}
  href={pilotId != null ? eventPath(slug, 'pilot', pilotId) : undefined}
  class="row {size}"
  class:me={isMe}
  class:out={o === 'out'}
>
  {#if result}
    <span class="pos display" style:border-color={podiumColor(result.position)}>{result.position ?? '–'}</span>
  {:else}
    <FreqChip freq={entry?.freq} size={size === 'lg' ? 'md' : 'sm'} />
  {/if}

  <span class="who">
    {#if pilotId != null}
      <span class="name display">{isMe ? '★ ' : ''}{pilotName(m, pilotId)}</span>
      {#if result}
        <span class="sub">{t('race.lapCount', { n: result.laps.length })} · {ms(result.total_ms)} · {t('race.best')} {ms(result.best_lap_ms)}</span>
      {:else if from}
        <span class="sub">{from}{#if entry.tentative}<span class="tent" title={t('race.tentative')}> *</span>{/if}</span>
      {/if}
    {:else}
      <span class="tbd">{from || t('tbd')}</span>
    {/if}
  </span>

  {#if o}
    <span class="badge display" style:color={outcomeColor(o, result.position)}>{outcomeLabel(o, result.position)}</span>
  {:else if showMhz && entry?.freq}
    <span class="mhz">{entry.freq.mhz} MHz</span>
  {/if}
</svelte:element>

<style>
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: var(--tap);
    padding: 9px 14px;
    border-top: 1px solid var(--line-soft);
    color: var(--text);
    text-decoration: none;
  }
  a.row:hover {
    background: var(--surface-2);
    color: var(--text);
  }
  .row.lg {
    padding: 12px 14px;
  }
  .row.me {
    background: var(--accent-tint);
  }
  .who {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }
  .name {
    font-size: 19px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .lg .name {
    font-size: 22px;
  }
  .me .name {
    color: var(--accent);
  }
  .out .name {
    color: var(--faint);
    text-decoration: line-through;
  }
  .sub,
  .mhz {
    font-size: 12px;
    color: var(--muted);
  }
  .tent {
    color: var(--accent);
  }
  .tbd {
    font-size: 13px;
    font-style: italic;
    color: var(--faint);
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
  .badge {
    font-size: 12px;
    letter-spacing: 0.1em;
    white-space: nowrap;
  }
</style>

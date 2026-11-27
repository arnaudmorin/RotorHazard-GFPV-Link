<script>
  import { chipColor } from '../lib/format.js';

  /** size: sm | md | lg (lg also shows the MHz) */
  let { freq, size = 'md' } = $props();
</script>

<span class="chip {size}" style:background={chipColor(freq)} title={freq ? `${freq.label} · ${freq.mhz} MHz` : undefined}>
  <span class="label">{freq?.label ?? '—'}</span>
  {#if size === 'lg' && freq}<span class="mhz">{freq.mhz} MHz</span>{/if}
</span>

<style>
  .chip {
    display: inline-flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    color: var(--on-chip);
    border-radius: var(--radius-sm);
    font-family: var(--font-display);
    font-weight: 700;
    letter-spacing: 0.04em;
    line-height: 1;
  }
  .sm {
    min-width: 40px;
    padding: 3px 5px 2px;
    font-size: 13px;
  }
  .md {
    min-width: 50px;
    padding: 4px 6px 3px;
    font-size: 15px;
  }
  .lg {
    min-width: 78px;
    padding: 6px 12px 5px;
    border-radius: var(--radius);
    font-weight: 800;
    font-size: 30px;
  }
  .mhz {
    font-family: var(--font-body);
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0;
    margin-top: 2px;
  }
</style>

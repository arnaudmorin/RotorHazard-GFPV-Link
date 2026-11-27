<script>
  import { clock } from '../lib/clock.svelte.js';
  import { age } from '../lib/format.js';
  import { t } from '../lib/i18n.svelte.js';

  /** store: an event store (lastOk, error, loading, refresh) */
  let { store } = $props();
  const offline = $derived(store.error === 'network');
  const stale = $derived(!offline && store.lastOk && clock.now - store.lastOk > 90000);
</script>

<button type="button" class="plain sync" class:bad={offline || stale} onclick={() => store.refresh()}>
  <span class="dot" class:pulse={offline}></span>
  {#if offline}
    {t('sync.offline')}
  {:else if store.lastOk}
    {t('sync.updated', { age: age(clock.now - store.lastOk) })}
  {:else}
    {t('sync.loading')}
  {/if}
</button>

<style>
  .sync {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: var(--tap);
    font-size: 11px;
    color: var(--muted);
    white-space: nowrap;
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--muted);
  }
  .bad {
    color: var(--staging);
  }
  .bad .dot {
    background: var(--staging);
  }
</style>

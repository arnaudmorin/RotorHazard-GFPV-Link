<script>
  // "Who are you?" — searchable callsign list.
  import { activePilots } from '../lib/model.js';
  import { t } from '../lib/i18n.svelte.js';

  let { m, onpick } = $props();
  let q = $state('');

  const pilots = $derived(activePilots(m));
  const shown = $derived.by(() => {
    const needle = q.trim().toLocaleLowerCase();
    if (!needle) return pilots;
    return pilots.filter((p) => p.callsign.toLocaleLowerCase().includes(needle) || p.name?.toLocaleLowerCase().includes(needle));
  });
</script>

<section class="picker">
  <h1 class="display">{t('me.who')}</h1>
  <p class="muted">{t('me.whoHint')}</p>
  {#if pilots.length}
    <input type="search" bind:value={q} placeholder={t('me.search')} aria-label={t('me.search')} autocomplete="off" autocapitalize="off" spellcheck="false" />
    <div class="list">
      {#each shown as p (p.id)}
        <button type="button" class="plain pilot" onclick={() => onpick(p)}>
          <span class="display">{p.callsign}</span>
          {#if p.name}<span class="muted small">{p.name}</span>{/if}
        </button>
      {:else}
        <p class="muted">{t('me.noMatch', { q })}</p>
      {/each}
    </div>
  {:else}
    <p class="card empty">{t('me.noPilots')}</p>
  {/if}
</section>

<style>
  .picker {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  h1 {
    font-size: 40px;
    font-weight: 800;
  }
  p {
    margin: 0;
  }
  input {
    width: 100%;
    min-height: 48px;
    padding: 0 14px;
    background: var(--surface);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    color: var(--text);
    font: inherit;
    font-size: 16px; /* no iOS zoom */
  }
  input:focus {
    outline: none;
    border-color: var(--accent);
  }
  .list {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 8px;
  }
  .pilot {
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 2px;
    min-height: 56px;
    padding: 8px 14px;
    background: var(--surface);
    border: 1px solid var(--line);
    border-radius: var(--radius);
  }
  .pilot:hover {
    border-color: var(--accent);
  }
  .pilot .display {
    font-size: 20px;
  }
  .small {
    font-size: 12px;
  }
  .empty {
    padding: 20px 16px;
    text-align: center;
  }
</style>

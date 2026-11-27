<script>
  import { eventPath } from '../lib/router.svelte.js';
  import { t } from '../lib/i18n.svelte.js';

  let { slug, active, hasBracket } = $props();

  const icons = {
    live: '<circle cx="12" cy="12" r="2"/><path d="M16.2 7.8a6 6 0 0 1 0 8.4M7.8 16.2a6 6 0 0 1 0-8.4M19.1 4.9a10 10 0 0 1 0 14.2M4.9 19.1a10 10 0 0 1 0-14.2"/>',
    me: '<circle cx="12" cy="8" r="4"/><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6"/>',
    bracket: '<path d="M3 4h5v5H3zM3 15h5v5H3zM8 6.5h3v11H8M11 12h3M14 9.5h7v5h-7z"/>',
    results: '<path d="M8 21h8M12 17v4M7 4h10v5a5 5 0 0 1-10 0zM7 6H4a3 3 0 0 0 3 4M17 6h3a3 3 0 0 1-3 4"/>',
  };
  const tabs = $derived(['live', 'me', ...(hasBracket ? ['bracket'] : []), 'results']);
</script>

<nav aria-label="Sections">
  <div class="inner" style:grid-template-columns="repeat({tabs.length}, minmax(0, 1fr))">
    {#each tabs as tab (tab)}
      <a href={eventPath(slug, tab)} class:on={active === tab} aria-current={active === tab ? 'page' : undefined}>
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">{@html icons[tab]}</svg>
        {t(`nav.${tab}`)}
      </a>
    {/each}
  </div>
</nav>

<style>
  nav {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 10;
    background: var(--bg-nav);
    border-top: 1px solid var(--line-soft);
    padding: 6px 4px calc(8px + env(safe-area-inset-bottom));
  }
  .inner {
    max-width: var(--content-max);
    margin: 0 auto;
    display: grid;
  }
  a {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    min-height: 48px;
    color: var(--faint);
    text-decoration: none;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.04em;
  }
  a:hover {
    color: var(--text);
  }
  a.on {
    color: var(--accent);
  }
</style>

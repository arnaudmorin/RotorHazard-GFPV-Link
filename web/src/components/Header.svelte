<script>
  import Logo from './Logo.svelte';
  import SyncBadge from './SyncBadge.svelte';

  let { title = '', subtitle = '', store = null, wide = false } = $props();
</script>

<header>
  <div class="inner" class:wide>
    <div class="id">
      <Logo />
      {#if title}<div class="title">{title}{#if subtitle}<span class="muted"> · {subtitle}</span>{/if}</div>{/if}
    </div>
    {#if store}<SyncBadge {store} />{/if}
  </div>
</header>

<style>
  header {
    position: sticky;
    top: 0;
    z-index: 10;
    background: color-mix(in srgb, var(--bg) 92%, transparent);
    backdrop-filter: blur(8px);
    border-bottom: 1px solid var(--line-soft);
    padding-top: env(safe-area-inset-top);
  }
  .inner {
    max-width: var(--content-max);
    margin: 0 auto;
    padding: 8px var(--gutter);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .inner.wide {
    max-width: 1440px;
  }
  .id {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .title {
    font-size: 12px;
    color: var(--text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>

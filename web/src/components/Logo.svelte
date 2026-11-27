<!-- GFPV mark (red ring "G", as in the gfpv.fr logo) + wordmark. -->
<a href="/" class="logo" aria-label="GFPV Link">
  <svg class="g" viewBox="0 0 24 24" aria-hidden="true">
    <path d="M19.3 6.1A9 9 0 1 0 21 12h-8" fill="none" stroke="var(--brand)" stroke-width="3.4" stroke-linecap="square" />
  </svg>
  <span class="display word">FPV</span>
  <span class="display link">Link</span>
</a>

<style>
  .logo {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    color: var(--text);
    text-decoration: none;
    line-height: 1;
  }
  .g {
    width: 21px;
    height: 21px;
    flex-shrink: 0;
  }
  .word {
    font-weight: 800;
    font-style: italic;
    font-size: 21px;
    letter-spacing: 0.02em;
  }
  .link {
    margin-left: 6px;
    padding: 2px 6px 1px;
    background: var(--brand);
    color: var(--on-brand);
    font-weight: 800;
    font-style: italic;
    font-size: 13px;
    letter-spacing: 0.14em;
    transform: skewX(-12deg);
  }
</style>

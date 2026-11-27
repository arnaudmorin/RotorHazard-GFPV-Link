<script>
  /** tag: { text, tone } from labels.heatTag */
  let { tag } = $props();
</script>

{#if tag}
  <span class="tag" style:background={tag.tone}>{tag.text}</span>
{/if}

<style>
  .tag {
    display: inline-block;
    flex-shrink: 0;
    padding: 3px 10px 2px;
    transform: skewX(-12deg);
    color: var(--on-chip);
    font-family: var(--font-display);
    font-weight: 700;
    font-size: 12px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    white-space: nowrap;
  }
</style>

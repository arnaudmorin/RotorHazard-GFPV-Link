<script>
  // QR code as an inline SVG. The encoder is loaded on demand so pilots never download it.
  let { text, size = 240 } = $props();
  let path = $state('');
  let count = $state(0);

  $effect(() => {
    const value = text;
    import('qrcode-generator').then(({ default: qrcode }) => {
      const qr = qrcode(0, 'M');
      qr.addData(value);
      qr.make();
      const n = qr.getModuleCount();
      let d = '';
      for (let r = 0; r < n; r++) {
        for (let c = 0; c < n; c++) if (qr.isDark(r, c)) d += `M${c} ${r}h1v1h-1z`;
      }
      count = n;
      path = d;
    });
  });
</script>

{#if path}
  <svg class="qr" width={size} height={size} viewBox="-4 -4 {count + 8} {count + 8}" role="img" aria-label={text} shape-rendering="crispEdges">
    <rect x="-4" y="-4" width={count + 8} height={count + 8} fill="#fff" />
    <path d={path} fill="#0b0d12" />
  </svg>
{:else}
  <div class="qr placeholder" style:width="{size}px" style:height="{size}px"></div>
{/if}

<style>
  .qr {
    display: block;
    border-radius: var(--radius);
  }
  .placeholder {
    background: var(--surface-2);
  }
</style>

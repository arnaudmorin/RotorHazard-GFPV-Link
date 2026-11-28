import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// The production build goes to server/internal/site/dist/app/, embedded in the Go server,
// which serves it under /app/ and answers every page URL (/e/<slug>/…) with its index.html.
// In dev, /api is proxied to a running server (VITE_API_PROXY, default http://127.0.0.1:8080).
export default defineConfig(({ command }) => ({
  base: command === 'build' ? '/app/' : '/',
  plugins: [svelte()],
  build: {
    outDir: '../server/internal/site/dist/app',
    emptyOutDir: true,
    target: 'es2020',
  },
  server: {
    host: true,
    proxy: { '/api': { target: process.env.VITE_API_PROXY || 'http://127.0.0.1:8080', changeOrigin: true } },
  },
  test: { include: ['src/**/*.test.js'] },
}));

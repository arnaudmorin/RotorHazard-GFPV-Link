import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// The production build goes to server/public/app/ and Apache serves it under /app/.
// Pretty URLs (/e/<slug>/…) fall back to app/index.html through server/public/.htaccess.
// In dev, /api is proxied to a running server (VITE_API_PROXY, default http://127.0.0.1:8098).
export default defineConfig(({ command }) => ({
  base: command === 'build' ? '/app/' : '/',
  plugins: [svelte()],
  build: {
    outDir: '../server/public/app',
    emptyOutDir: true,
    target: 'es2020',
  },
  server: {
    host: true,
    proxy: { '/api': { target: process.env.VITE_API_PROXY || 'http://127.0.0.1:8098', changeOrigin: true } },
  },
  test: { include: ['src/**/*.test.js'] },
}));

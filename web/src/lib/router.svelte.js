// Minimal history router: /, /admin, /e/<slug>, /e/<slug>/<tab>, /e/<slug>/pilot/<id>.

const TABS = new Set(['live', 'me', 'bracket', 'results']);

export function parse(pathname) {
  const parts = pathname.split('/').filter(Boolean).map(decodeURIComponent);
  if (parts[0] === 'admin') return { name: 'admin' };
  if (parts[0] !== 'e' || !parts[1]) return { name: 'home' };
  const slug = parts[1];
  if (parts[2] === 'pilot' && /^\d+$/.test(parts[3] || '')) return { name: 'event', slug, view: 'pilot', pilotId: Number(parts[3]) };
  const tab = TABS.has(parts[2]) ? parts[2] : 'live';
  return { name: 'event', slug, view: tab };
}

export function eventPath(slug, view = 'live', pilotId = null) {
  const base = `/e/${encodeURIComponent(slug)}`;
  if (view === 'pilot') return `${base}/pilot/${pilotId}`;
  return view === 'live' ? base : `${base}/${view}`;
}

let route = $state(parse(location.pathname));

export const router = {
  get route() {
    return route;
  },
};

export function navigate(path, { replace = false } = {}) {
  if (path === location.pathname) return;
  history[replace ? 'replaceState' : 'pushState']({}, '', path);
  route = parse(location.pathname);
  window.scrollTo(0, 0);
}

addEventListener('popstate', () => {
  route = parse(location.pathname);
});

// Same-origin <a href="/…"> links navigate without a reload.
addEventListener('click', (e) => {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = e.target.closest?.('a[href]');
  if (!a || a.target || a.hasAttribute('download') || a.origin !== location.origin) return;
  if (a.pathname.startsWith('/api/') || a.pathname.startsWith('/app/')) return;
  e.preventDefault();
  navigate(a.pathname);
});

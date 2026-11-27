// Polls one event. Uses If-None-Match so unchanged polls are a bodiless 304.
// Faster while a race is staging/running, slower when idle, paused while the tab is hidden.
import { buildModel } from './model.js';

const FAST = 4000;
const NORMAL = 10000;
const SLOW = 60000;
const ERROR_STEPS = [5000, 10000, 30000];

export function createEventStore(slug) {
  let model = $state.raw(null);
  let error = $state(null); // null | 'notfound' | 'network'
  let lastOk = $state(0);
  let loading = $state(true);

  let etag = null;
  let timer = null;
  let failures = 0;
  let stopped = false;
  let inflight = null;

  function interval() {
    if (failures) return ERROR_STEPS[Math.min(failures, ERROR_STEPS.length) - 1];
    if (!model) return NORMAL;
    if (model.event.status && model.event.status !== 'live') return SLOW;
    return model.live.state === 'staging' || model.live.state === 'racing' ? FAST : NORMAL;
  }

  function schedule() {
    clearTimeout(timer);
    if (!stopped && !document.hidden) timer = setTimeout(refresh, interval());
  }

  async function refresh() {
    if (inflight) return inflight;
    clearTimeout(timer);
    inflight = (async () => {
      try {
        const res = await fetch(`/api/v2/events/${encodeURIComponent(slug)}`, {
          cache: 'no-store',
          headers: etag ? { 'If-None-Match': etag } : {},
        });
        if (res.status === 404) {
          error = 'notfound';
          failures = 0;
          return;
        }
        if (res.status !== 200 && res.status !== 304) throw new Error(`HTTP ${res.status}`);
        if (res.status === 200) {
          const data = await res.json();
          etag = res.headers.get('ETag');
          model = buildModel(data);
        }
        error = null;
        failures = 0;
        lastOk = Date.now();
      } catch {
        failures++;
        error = 'network';
      } finally {
        loading = false;
        inflight = null;
        schedule();
      }
    })();
    return inflight;
  }

  function onVisibility() {
    if (document.hidden) clearTimeout(timer);
    else refresh();
  }

  return {
    get model() {
      return model;
    },
    get error() {
      return error;
    },
    get lastOk() {
      return lastOk;
    },
    get loading() {
      return loading;
    },
    refresh,
    start() {
      stopped = false;
      document.addEventListener('visibilitychange', onVisibility);
      addEventListener('online', refresh);
      refresh();
    },
    stop() {
      stopped = true;
      clearTimeout(timer);
      document.removeEventListener('visibilitychange', onVisibility);
      removeEventListener('online', refresh);
    },
  };
}

<script>
  // Race day admin: create events, hand the Event ID + push token to RotorHazard,
  // lock / archive, rename, rotate tokens, and show the pilot link as a QR code.
  // Access: Apache basic auth (if set up) or the admin password from config.php.
  import { onMount } from 'svelte';
  import Logo from '../components/Logo.svelte';
  import QrCode from '../components/QrCode.svelte';
  import { adminFetch, basicAuth, savedAuth, saveAuth, AdminError } from '../lib/adminApi.js';
  import { eventPath } from '../lib/router.svelte.js';
  import { clock } from '../lib/clock.svelte.js';
  import { age } from '../lib/format.js';
  import { i18n, t } from '../lib/i18n.svelte.js';

  let phase = $state('loading'); // loading | login | disabled | ready
  let auth = $state(null);
  let events = $state([]);
  let error = $state('');
  let busy = $state(false);

  let password = $state('');
  let loginError = $state('');

  const today = new Date().toISOString().slice(0, 10);
  let newName = $state('');
  let newDate = $state(today);

  let secret = $state(null); // { slug, name, token }
  let qrFor = $state(null);
  let editing = $state(null); // { slug, name, date }
  let confirmToken = $state(null);
  let copied = $state('');

  const statuses = ['live', 'locked', 'archived'];
  const publicUrl = (slug) => `${location.origin}${eventPath(slug)}`;
  const since = (ts) => (ts ? age(clock.now - Date.parse(`${ts.replace(' ', 'T')}Z`)) : '');

  async function call(method, path, body) {
    error = '';
    try {
      return await adminFetch(auth, method, path, body);
    } catch (e) {
      if (e instanceof AdminError && e.status === 401) {
        saveAuth(null);
        auth = null;
        phase = 'login';
      } else {
        error = t('admin.error', { msg: e.message });
      }
      throw e;
    }
  }

  async function load() {
    events = (await call('GET', '/events')).events;
  }

  onMount(async () => {
    document.title = 'Admin · GFPV Link';
    // Apache basic auth needs no header; otherwise reuse this tab's saved password.
    const candidate = savedAuth();
    try {
      events = (await adminFetch(candidate, 'GET', '/events')).events;
      auth = candidate;
      phase = 'ready';
    } catch (e) {
      phase = e instanceof AdminError && e.code === 'admin_disabled' ? 'disabled' : 'login';
    }
  });

  async function signIn(e) {
    e.preventDefault();
    loginError = '';
    busy = true;
    const candidate = basicAuth(password);
    try {
      events = (await adminFetch(candidate, 'GET', '/events')).events;
      auth = candidate;
      saveAuth(candidate);
      password = '';
      phase = 'ready';
    } catch (err) {
      loginError = err instanceof AdminError && err.status === 401 ? t('admin.wrong') : t('admin.error', { msg: err.message });
    } finally {
      busy = false;
    }
  }

  function signOut() {
    saveAuth(null);
    auth = null;
    phase = 'login';
  }

  async function create(e) {
    e.preventDefault();
    busy = true;
    try {
      const made = await call('POST', '/events', { name: newName, date: newDate || null });
      secret = { slug: made.slug, name: newName.trim(), token: made.token };
      newName = '';
      await load();
    } catch {
      /* error shown */
    } finally {
      busy = false;
    }
  }

  async function setStatus(ev, status) {
    if (ev.status === status) return;
    try {
      const row = await call('PATCH', `/events/${ev.slug}`, { status });
      events = events.map((x) => (x.slug === ev.slug ? row : x));
    } catch {
      /* error shown */
    }
  }

  async function saveEdit(e) {
    e.preventDefault();
    try {
      const row = await call('PATCH', `/events/${editing.slug}`, { name: editing.name, date: editing.date || null });
      events = events.map((x) => (x.slug === row.slug ? row : x));
      editing = null;
    } catch {
      /* error shown */
    }
  }

  async function rotate(ev) {
    try {
      const r = await call('POST', `/events/${ev.slug}/token`);
      confirmToken = null;
      secret = { slug: ev.slug, name: ev.name, token: r.token };
    } catch {
      /* error shown */
    }
  }

  async function copy(text, key) {
    try {
      await navigator.clipboard.writeText(text);
      copied = key;
      setTimeout(() => copied === key && (copied = ''), 1500);
    } catch {
      /* clipboard blocked: the value is selectable on screen */
    }
  }
</script>

<header>
  <div class="inner">
    <div class="id">
      <Logo />
      <span class="muted small">{t('admin.title')}</span>
    </div>
    <div class="tools">
      <button type="button" class="plain lang" onclick={() => (i18n.lang = i18n.lang === 'fr' ? 'en' : 'fr')}>{i18n.lang === 'fr' ? 'EN' : 'FR'}</button>
      {#if phase === 'ready' && auth}
        <button type="button" class="plain btn" onclick={signOut}>{t('admin.signOut')}</button>
      {/if}
    </div>
  </div>
</header>

<main>
  {#if phase === 'loading'}
    <p class="muted">{t('sync.loading')}</p>
  {:else if phase === 'disabled'}
    <p class="card note">{t('admin.disabled')}</p>
  {:else if phase === 'login'}
    <form class="card login" onsubmit={signIn}>
      <label for="pw" class="eyebrow">{t('admin.password')}</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="pw" type="password" bind:value={password} autocomplete="current-password" required autofocus />
      {#if loginError}<p class="bad">{loginError}</p>{/if}
      <button type="submit" class="plain btn primary" disabled={busy}>{t('admin.signIn')}</button>
    </form>
  {:else}
    {#if error}<p class="card bad note">{error}</p>{/if}

    {#if secret}
      <section class="card secret" aria-live="polite">
        <h2 class="display">{t('admin.secretTitle', { name: secret.name })}</h2>
        <p class="muted small">{t('admin.secretHint')}</p>
        {#each [['eventId', secret.slug], ['token', secret.token], ['publicLink', publicUrl(secret.slug)]] as [key, value] (key)}
          <div class="kv">
            <span class="eyebrow">{t(`admin.${key}`)}</span>
            <code>{value}</code>
            <button type="button" class="plain btn small-btn" onclick={() => copy(value, key)}>{copied === key ? t('admin.copied') : t('admin.copy')}</button>
          </div>
        {/each}
        <button type="button" class="plain btn primary" onclick={() => (secret = null)}>{t('admin.close')}</button>
      </section>
    {/if}

    <form class="card create" onsubmit={create}>
      <h2 class="eyebrow">{t('admin.new')}</h2>
      <div class="fields">
        <label class="grow">
          <span class="small muted">{t('admin.name')}</span>
          <input type="text" bind:value={newName} maxlength="120" required placeholder="GFPV Cup — Manche 4" />
        </label>
        <label>
          <span class="small muted">{t('admin.date')}</span>
          <input type="date" bind:value={newDate} />
        </label>
        <button type="submit" class="plain btn primary" disabled={busy || !newName.trim()}>{t('admin.create')}</button>
      </div>
    </form>

    <section class="list">
      <h2 class="eyebrow">{t('admin.events')}</h2>
      <p class="muted small hint">{t('admin.statusHint')}</p>
      {#each events as ev (ev.slug)}
        <article class="card ev status-{ev.status}">
          {#if editing?.slug === ev.slug}
            <form class="fields" onsubmit={saveEdit}>
              <label class="grow">
                <span class="small muted">{t('admin.name')}</span>
                <input type="text" bind:value={editing.name} maxlength="120" required />
              </label>
              <label>
                <span class="small muted">{t('admin.date')}</span>
                <input type="date" bind:value={editing.date} />
              </label>
              <button type="submit" class="plain btn primary">{t('admin.save')}</button>
              <button type="button" class="plain btn" onclick={() => (editing = null)}>{t('admin.cancel')}</button>
            </form>
          {:else}
            <div class="ev-head">
              <div class="ev-id">
                <span class="display name">{ev.name}</span>
                <span class="muted small">{ev.date ?? '—'} · <code>{ev.slug}</code></span>
              </div>
              <div class="status" role="group" aria-label="Status">
                {#each statuses as s (s)}
                  <button type="button" class="plain" aria-pressed={ev.status === s} onclick={() => setStatus(ev, s)}>{t(`admin.status.${s}`)}</button>
                {/each}
              </div>
            </div>
            <p class="small muted meta">
              {#if ev.plugin_version}
                {t('admin.counts', ev.counts)} · {t('admin.plugin', { v: ev.plugin_version })} · {t('admin.updated', { age: since(ev.updated_at) })}
              {:else}
                {t('admin.never')}
              {/if}
            </p>
            <div class="actions">
              <a class="btn" href={eventPath(ev.slug)}>{t('admin.open')}</a>
              <button type="button" class="plain btn" onclick={() => copy(publicUrl(ev.slug), `link-${ev.slug}`)}>{copied === `link-${ev.slug}` ? t('admin.copied') : t('admin.publicLink')}</button>
              <button type="button" class="plain btn" aria-expanded={qrFor === ev.slug} onclick={() => (qrFor = qrFor === ev.slug ? null : ev.slug)}>{t('admin.qr')}</button>
              <button type="button" class="plain btn" onclick={() => (editing = { slug: ev.slug, name: ev.name, date: ev.date ?? '' })}>{t('admin.edit')}</button>
              {#if confirmToken === ev.slug}
                <span class="confirm">
                  <span class="small">{t('admin.confirmToken')}</span>
                  <button type="button" class="plain btn danger" onclick={() => rotate(ev)}>{t('admin.confirm')}</button>
                  <button type="button" class="plain btn" onclick={() => (confirmToken = null)}>{t('admin.cancel')}</button>
                </span>
              {:else}
                <button type="button" class="plain btn" onclick={() => (confirmToken = ev.slug)}>{t('admin.newToken')}</button>
              {/if}
            </div>
            {#if qrFor === ev.slug}
              <div class="qr-box">
                <QrCode text={publicUrl(ev.slug)} size={260} />
                <div>
                  <p class="display qr-name">{ev.name}</p>
                  <p class="small muted">{t('admin.qrHint')}</p>
                  <code>{publicUrl(ev.slug)}</code>
                </div>
              </div>
            {/if}
          {/if}
        </article>
      {:else}
        <p class="card note">{t('admin.none')}</p>
      {/each}
    </section>
  {/if}
</main>

<style>
  header {
    border-bottom: 1px solid var(--line-soft);
    padding-top: env(safe-area-inset-top);
  }
  .inner,
  main {
    max-width: 880px;
    margin: 0 auto;
  }
  .inner {
    padding: 8px var(--gutter);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .id {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .tools {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  main {
    padding: 20px var(--gutter) 48px;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }
  .small {
    font-size: 12px;
  }
  .note {
    padding: 16px;
    margin: 0;
    color: var(--muted);
  }
  .bad {
    color: var(--live);
  }
  code {
    font-family: ui-monospace, 'SFMono-Regular', Menlo, Consolas, monospace;
    font-size: 13px;
    color: var(--text);
    overflow-wrap: anywhere;
  }

  .btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: var(--tap);
    padding: 0 14px;
    border: 1px solid var(--track);
    border-radius: var(--radius);
    font-size: 13px;
    font-weight: 600;
    color: var(--text);
    text-decoration: none;
    white-space: nowrap;
  }
  .btn:hover {
    border-color: var(--muted);
    color: var(--text);
  }
  .btn.primary {
    background: var(--brand);
    border-color: var(--brand);
    color: var(--on-brand);
    font-family: var(--font-display);
    font-size: 16px;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
  }
  .btn.danger {
    border-color: var(--live);
    color: var(--live);
  }
  .btn[disabled] {
    opacity: 0.5;
    cursor: default;
  }
  .small-btn {
    min-height: 36px;
  }
  .lang {
    min-width: var(--tap);
    min-height: var(--tap);
    text-align: center;
    font-size: 12px;
    font-weight: 700;
    color: var(--faint);
  }

  input {
    width: 100%;
    min-height: 46px;
    padding: 0 12px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    color: var(--text);
    font: inherit;
    font-size: 16px;
    color-scheme: dark;
  }
  input:focus {
    outline: none;
    border-color: var(--accent);
  }

  .login {
    max-width: 380px;
    width: 100%;
    margin: 40px auto 0;
    padding: 20px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .login p {
    margin: 0;
  }

  .create,
  .secret {
    padding: 14px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .secret {
    border-color: var(--accent);
  }
  .secret h2 {
    font-size: 24px;
    font-weight: 800;
  }
  .secret p {
    margin: 0;
  }
  .secret > .btn {
    align-self: flex-start;
  }
  .kv {
    display: grid;
    grid-template-columns: 120px 1fr auto;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    background: var(--bg);
    border-radius: var(--radius);
  }
  .fields {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 10px;
  }
  .fields label {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .fields .grow {
    flex: 1 1 240px;
  }

  .list {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .hint {
    margin: -4px 0 0;
  }
  .ev {
    padding: 14px;
    display: flex;
    flex-direction: column;
    gap: 10px;
    border-left: 3px solid var(--track);
  }
  .ev.status-live {
    border-left-color: var(--live);
  }
  .ev.status-archived {
    opacity: 0.75;
  }
  .ev-head {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 10px;
  }
  .ev-id {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .name {
    font-size: 24px;
    font-weight: 800;
  }
  .meta {
    margin: 0;
  }
  .status {
    display: flex;
    gap: 3px;
    padding: 3px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius);
  }
  .status button {
    min-height: 36px;
    padding: 0 10px;
    border-radius: var(--radius-sm);
    font-family: var(--font-display);
    font-weight: 700;
    font-size: 14px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .status button[aria-pressed='true'] {
    background: var(--surface-2);
    color: var(--text);
  }
  .status-live .status button[aria-pressed='true'] {
    background: var(--brand);
    color: var(--on-brand);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .confirm {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .qr-box {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 16px;
    padding: 12px;
    background: var(--bg);
    border-radius: var(--radius);
  }
  .qr-box p {
    margin: 0 0 6px;
  }
  .qr-name {
    font-size: 26px;
    font-weight: 800;
  }

  @media (max-width: 520px) {
    .kv {
      grid-template-columns: 1fr auto;
    }
    .kv .eyebrow {
      grid-column: 1 / -1;
    }
  }
</style>

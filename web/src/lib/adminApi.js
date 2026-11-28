// Admin API client. Credentials live in sessionStorage (gone when the tab closes).
const KEY = 'gfpv.admin';

export class AdminError extends Error {
  constructor(status, code, message) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export function basicAuth(password) {
  // btoa needs Latin-1: encode UTF-8 first.
  const bytes = new TextEncoder().encode(`admin:${password}`);
  return `Basic ${btoa(String.fromCharCode(...bytes))}`;
}

export function savedAuth() {
  try {
    return sessionStorage.getItem(KEY);
  } catch {
    return null;
  }
}

export function saveAuth(value) {
  try {
    if (value) sessionStorage.setItem(KEY, value);
    else sessionStorage.removeItem(KEY);
  } catch {
    /* private mode: stays signed in for this page only */
  }
}

/** auth: an Authorization header value (HTTP Basic with the admin password), or null. */
export async function adminFetch(auth, method, path, body) {
  const headers = { Accept: 'application/json' };
  if (auth) headers.Authorization = auth;
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const res = await fetch(`/api/v2/admin${path}`, {
    method,
    headers,
    cache: 'no-store',
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new AdminError(res.status, data.error ?? 'http', data.message ?? `HTTP ${res.status}`);
  return data;
}

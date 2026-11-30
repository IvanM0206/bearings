// The per-run token of `bearings serve`. It arrives once, in the URL fragment
// (`/#token=T`, set by the server's /auth redirect). A fragment is never sent
// to a server or in a Referer. The token is kept in sessionStorage, which is
// scoped to this exact origin (port included), and sent as a bearer token. It
// is never put in a cookie.

const KEY = 'bearings.token';
const PREFIX = '#token=';

let memory: string | undefined;

/** Reads the token from the address if present, stores it and removes it from the address bar and history. */
export function bootstrapSession(): void {
  const hash = window.location.hash;
  if (!hash.startsWith(PREFIX)) return;
  const raw = hash.slice(PREFIX.length);
  let token = '';
  try {
    token = decodeURIComponent(raw);
  } catch {
    token = raw;
  }
  // Drop the token from the address even when it is unusable.
  window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search + '#/');
  if (!token) return;
  memory = token;
  try {
    sessionStorage.setItem(KEY, token);
  } catch {
    // Storage blocked: the in-memory copy keeps this page working.
  }
}

/** The token of this tab, or undefined when the page was not opened from the printed address. */
export function getToken(): string | undefined {
  if (memory) return memory;
  try {
    return sessionStorage.getItem(KEY) ?? undefined;
  } catch {
    return undefined;
  }
}

/** For tests. */
export function resetSession(): void {
  memory = undefined;
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    // ignore
  }
}

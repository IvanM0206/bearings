import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from './client';
import { bootstrapSession, getToken, resetSession } from './session';

function respond(): Response {
  return new Response(JSON.stringify({ name: 'N', language: 'en', format: 1, read_only: false }), {
    status: 200,
    headers: { 'Content-Type': 'application/json' },
  });
}

beforeEach(() => {
  resetSession();
  sessionStorage.clear();
  window.history.replaceState(null, '', '/');
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('bootstrapSession', () => {
  it('takes the token from the hash, stores it and clears the address', () => {
    window.history.replaceState(null, '', '/#token=abc-DEF_123');
    const replace = vi.spyOn(window.history, 'replaceState');
    bootstrapSession();
    expect(getToken()).toBe('abc-DEF_123');
    expect(sessionStorage.getItem('bearings.token')).toBe('abc-DEF_123');
    expect(replace).toHaveBeenCalledTimes(1);
    expect(window.location.hash).toBe('#/');
    expect(window.location.href).not.toContain('abc-DEF_123');
  });

  it('sends the token as a bearer header and never uses credentials', async () => {
    window.history.replaceState(null, '', '/#token=tok123');
    bootstrapSession();
    const spy = vi.fn<typeof fetch>(() => Promise.resolve(respond()));
    vi.stubGlobal('fetch', spy);
    await api.info();
    const init = spy.mock.calls[0]?.[1];
    expect((init?.headers as Record<string, string>).Authorization).toBe('Bearer tok123');
    expect(init?.credentials).toBe('omit');
  });

  it('keeps a token stored by an earlier load of the same tab', () => {
    sessionStorage.setItem('bearings.token', 'kept');
    bootstrapSession();
    expect(getToken()).toBe('kept');
  });

  it('does nothing when the hash is a normal route', () => {
    window.history.replaceState(null, '', '/#/journal');
    bootstrapSession();
    expect(getToken()).toBeUndefined();
    expect(window.location.hash).toBe('#/journal');
  });

  it('removes an empty token from the address and stays signed out', () => {
    window.history.replaceState(null, '', '/#token=');
    bootstrapSession();
    expect(getToken()).toBeUndefined();
    expect(window.location.hash).toBe('#/');
  });

  it('shows the reopen message path when there is no token', async () => {
    const spy = vi.fn<typeof fetch>(() => Promise.resolve(respond()));
    vi.stubGlobal('fetch', spy);
    await expect(api.info()).rejects.toMatchObject({ kind: 'unauthorized' });
    expect(spy).not.toHaveBeenCalled();
  });

  it('still works in memory when storage is blocked', async () => {
    const blocked = () => {
      throw new DOMException('blocked', 'SecurityError');
    };
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked);
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked);
    window.history.replaceState(null, '', '/#token=mem');
    bootstrapSession();
    expect(getToken()).toBe('mem');
    const spy = vi.fn<typeof fetch>(() => Promise.resolve(respond()));
    vi.stubGlobal('fetch', spy);
    await api.info();
    expect((spy.mock.calls[0]?.[1]?.headers as Record<string, string>).Authorization).toBe('Bearer mem');
  });
});

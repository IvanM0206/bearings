import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach, beforeEach, vi } from 'vitest';
import { resetSession } from '../api/session';

window.scrollTo = vi.fn();

// Every test starts signed in; session.test.ts exercises the other cases.
beforeEach(() => {
  resetSession();
  sessionStorage.setItem('bearings.token', 'test-token');
});

afterEach(() => {
  cleanup();
  resetSession();
  window.location.hash = '';
  try {
    localStorage.clear();
  } catch {
    // ignore
  }
});

// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { HostNames } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { HostNotices } from './HostNotices';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const LINE = 'Somebody opened KnightLoader under the name files.example.com. Allow it only if the name is yours.';

let root: Root;
let host: HTMLDivElement;
let names: HostNames;
let sent: { path: string; body: unknown }[];

beforeEach(() => {
  localStorage.clear();
  names = { asks: true, allowed: [], waiting: ['files.example.com'] };
  sent = [];
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  vi.stubGlobal(
    'fetch',
    vi.fn(async (path: string, init?: RequestInit) => {
      if (!path.startsWith('/api/hosts')) return Response.json({});
      if (init?.method === 'POST') {
        sent.push({ path, body: JSON.parse(String(init.body)) });
        names = { ...names, waiting: [] };
      }
      return Response.json(names);
    }),
  );
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const show = () =>
  act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <HostNotices />
        </ToastProvider>
      </I18nProvider>,
    ),
  );

const press = (name: string) =>
  act(async () => [...host.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent)?.includes(name))!.click());

it('allows a refused name with one click', async () => {
  await show();
  expect(host.textContent).toContain(LINE);
  await press('Allow');
  expect(sent).toEqual([{ path: '/api/hosts', body: { host: 'files.example.com' } }]);
  expect(host.textContent).not.toContain(LINE);
  expect(document.body.textContent).toContain('KnightLoader now opens under files.example.com.');
});

it('goes away with its cross and allows nothing', async () => {
  await show();
  await press('Dismiss');
  expect(sent).toEqual([{ path: '/api/hosts/dismiss', body: { host: 'files.example.com' } }]);
  expect(host.textContent).not.toContain(LINE);
});

it('shows up when somebody comes back after trying the name', async () => {
  names = { ...names, waiting: [] };
  await show();
  expect(host.textContent).not.toContain(LINE);
  names = { ...names, waiting: ['files.example.com'] };
  await act(async () => void window.dispatchEvent(new Event('focus')));
  expect(host.textContent).toContain(LINE);
});

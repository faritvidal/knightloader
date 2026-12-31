// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { HostNames } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { HostsCard } from './HostsCard';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let names: HostNames;

beforeEach(() => {
  localStorage.clear();
  names = { asks: true, allowed: ['files.example.com'], waiting: [] };
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  vi.stubGlobal(
    'fetch',
    vi.fn(async (path: string, init?: RequestInit) => {
      if (!path.startsWith('/api/hosts')) return Response.json({});
      if (init?.method === 'POST') {
        const { host } = JSON.parse(String(init.body)) as { host: string };
        if (host.endsWith('.local')) return Response.json({ error: 'no', code: 'hostWorksAnyway' }, { status: 400 });
        names = { ...names, allowed: [...names.allowed, host] };
      }
      if (init?.method === 'DELETE') {
        const gone = decodeURIComponent(path.split('/').pop()!);
        names = { ...names, allowed: names.allowed.filter((h) => h !== gone) };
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
        <HostsCard hue={0} />
      </I18nProvider>,
    ),
  );

const field = () => host.querySelector<HTMLInputElement>('input')!;

async function add(value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field(), value);
    field().dispatchEvent(new Event('input', { bubbles: true }));
  });
  await act(async () => field().form!.requestSubmit());
}

it('adds a name typed by hand', async () => {
  await show();
  await add('sync.example.org');
  expect(host.textContent).toContain('sync.example.org');
  expect(field().value).toBe('');
});

it('says under the field why a name cannot be added', async () => {
  await show();
  await add('tower.local');
  expect(host.querySelector('[role="alert"]')?.textContent).toBe('KnightLoader opens under this name anyway.');
});

it('removes a name on the second press', async () => {
  await show();
  const remove = () => host.querySelector<HTMLButtonElement>('[data-connection="remove"] button')!;
  await act(async () => remove().click());
  expect(host.textContent).toContain('files.example.com');
  await act(async () => remove().click());
  expect(host.textContent).not.toContain('files.example.com');
});

it.each([
  ['stays while names are on the list, though nobody is asked', { asks: false, allowed: ['files.example.com'], waiting: [] }, true],
  ['shows while a name can be refused, though none is allowed', { asks: true, allowed: [], waiting: [] }, true],
  ['stays away with a password and an empty list', { asks: false, allowed: [], waiting: [] }, false],
])('%s', async (_, state, shown) => {
  names = state;
  await show();
  expect(host.textContent!.includes('Allowed domains')).toBe(shown);
});

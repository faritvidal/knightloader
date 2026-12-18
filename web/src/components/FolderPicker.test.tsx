// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { FolderPicker } from './FolderPicker';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let asked: string[];
let made: { parent: string; name: string }[];
let roots: string[];

const shares = {
  path: '/mnt/user',
  tail: '',
  exists: true,
  listed: '/mnt/user',
  parent: '/mnt',
  roots: ['/'],
  entries: [
    { name: 'appdata', path: '/mnt/user/appdata', target: '/mnt/cache/appdata' },
    { name: 'archive', path: '/mnt/user/archive', folders: 1000, more: true },
    { name: '.cache', path: '/mnt/user/.cache', folders: 0 },
    { name: 'locked', path: '/mnt/user/locked', folders: 0, unread: true },
    { name: 'media', path: '/mnt/user/media', folders: 2, hidden: 1 },
  ],
  truncated: false,
};

const appdata = {
  ...shares,
  path: '/mnt/user/appdata',
  exists: false,
  link: { path: '/mnt/user/appdata', target: '/mnt/cache/appdata', missing: '/mnt/cache' },
};

/** Answers every listing with the one for the path asked, as the server would. */
function serve() {
  asked = [];
  made = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      if (init?.method === 'POST') {
        const body = JSON.parse(String(init.body)) as { parent: string; name: string };
        made.push(body);
        return Promise.resolve(new Response(JSON.stringify({ path: `${body.parent}/${body.name}` }), { status: 201 }));
      }
      const path = new URL(url, 'http://kl').searchParams.get('path') ?? '';
      asked.push(path);
      const body = path === '/mnt/user/appdata' ? appdata : shares;
      return Promise.resolve(
        new Response(JSON.stringify({ ...body, roots }), { status: 200, headers: { 'Content-Type': 'application/json' } }),
      );
    }),
  );
}

async function open(value: string, missingHint?: string) {
  await act(async () =>
    root.render(
      <I18nProvider>
        <FolderPicker value={value} missingHint={missingHint} onPick={() => {}} onClose={() => {}} />
      </I18nProvider>,
    ),
  );
}

const text = () => document.body.textContent ?? '';
const button = (label: string) =>
  [...document.querySelectorAll('button')].find((b) => b.textContent?.includes(label));
const named = (label: string) => [...document.querySelectorAll('button')].find((b) => b.textContent === label);
const rows = () => [...document.querySelectorAll('li button')].map((b) => b.textContent);

async function type(field: HTMLInputElement, value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field, value);
    field.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

const search = () => document.querySelector<HTMLInputElement>('input[aria-label="Search folders"]')!;

beforeEach(() => {
  localStorage.clear();
  roots = ['/'];
  serve();
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

it('explains a folder that is a link the server cannot follow', async () => {
  await open('/mnt/user/appdata');
  expect(text()).toContain('a link to /mnt/cache/appdata, which KnightLoader cannot see');
  expect(text()).toContain('Add /mnt/cache as a path');
  expect(text()).not.toContain('does not exist yet');
});

it('explains the link in place of a field’s own hint for a missing folder', async () => {
  await open('/mnt/user/appdata', 'There is no folder here.');
  expect(text()).toContain('KnightLoader cannot see');
  expect(text()).not.toContain('There is no folder here.');
});

it('offers no new folder behind such a link', async () => {
  await open('/mnt/user/appdata');
  expect(button('New folder')?.disabled).toBe(true);
});

it('does not take a folder behind such a link', async () => {
  await open('/mnt/user/appdata');
  expect(button('Use this folder')?.disabled).toBe(true);
});

it('lists a share behind such a link with where it leads, and opens the explanation on a click', async () => {
  await open('/mnt/user');
  const entry = button('appdata');
  expect(entry?.textContent).toContain('/mnt/cache/appdata');
  expect(text()).not.toContain('KnightLoader cannot see');

  await act(async () => entry!.click());
  expect(asked[asked.length - 1]).toBe('/mnt/user/appdata');
  expect(text()).toContain('KnightLoader cannot see');
});

it('picks a root from GlimStone’s selector, where the arrow keys move only the focus', async () => {
  roots = ['/mnt', '/srv'];
  await open('/mnt/user');
  const strip = document.querySelector<HTMLElement>('[data-glim="Selector"]');
  expect(strip?.getAttribute('role')).toBe('radiogroup');
  expect(strip?.getAttribute('aria-label')).toBe('Roots');
  const radios = [...strip!.querySelectorAll<HTMLButtonElement>('[role="radio"]')];
  expect(radios.map((r) => [r.textContent, r.getAttribute('aria-checked')])).toEqual([
    ['/mnt', 'true'],
    ['/srv', 'false'],
  ]);

  radios[0]!.focus();
  await act(async () => radios[0]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true })));
  expect(document.activeElement).toBe(radios[1]);
  expect(asked).not.toContain('/srv');

  await act(async () => radios[1]!.click());
  expect(asked[asked.length - 1]).toBe('/srv');
});

it('opens any folder on the chosen path from its name', async () => {
  await open('/mnt/user');
  expect(named('user')).toBeUndefined();

  await act(async () => named('mnt')!.click());
  expect(asked[asked.length - 1]).toBe('/mnt');

  await act(async () => named('/')!.click());
  expect(asked[asked.length - 1]).toBe('/');
});

it('lists one level up first and a new folder last', async () => {
  await open('/mnt/user');
  const listed = rows();
  expect(listed[0]).toBe('Up one level');
  expect(listed[listed.length - 1]).toBe('New folder');

  await act(async () => button('Up one level')!.click());
  expect(asked[asked.length - 1]).toBe('/mnt');
});

it('narrows the list to the folders whose name holds the search', async () => {
  await open('/mnt/user');
  await type(search(), 'MED');
  expect(button('media')).toBeDefined();
  expect(button('appdata')).toBeUndefined();

  await type(search(), 'films');
  expect(text()).toContain('No folder matches.');
});

it('opens a full path typed into the search on Enter', async () => {
  await open('/mnt/user');
  await type(search(), '/srv/films');
  expect(button('media')).toBeDefined();

  await act(async () => search().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })));
  expect(asked[asked.length - 1]).toBe('/srv/films');
  expect(search().value).toBe('');
});

it('creates a new folder inside the listed one and opens it', async () => {
  await open('/mnt/user');
  await act(async () => button('New folder')!.click());
  await type(document.querySelector<HTMLInputElement>('input[aria-label="Name of the new folder"]')!, 'films');
  await act(async () => button('Create')!.click());

  expect(made).toEqual([{ parent: '/mnt/user', name: 'films' }]);
  expect(asked[asked.length - 1]).toBe('/mnt/user/films');
  expect(named('films')).toBeUndefined();
  expect(text()).toContain('films');
});

it('keeps hidden folders out of the list until the switch shows them, and remembers the switch', async () => {
  await open('/mnt/user');
  expect(button('.cache')).toBeUndefined();

  const toggle = document.querySelector<HTMLButtonElement>('[role="switch"]')!;
  expect(toggle.textContent).toBe('Show hidden folders');
  await act(async () => toggle.click());
  expect(button('.cache')).toBeDefined();

  act(() => root.unmount());
  root = createRoot(host);
  await open('/mnt/user');
  expect(document.querySelector('[role="switch"]')?.getAttribute('aria-checked')).toBe('true');
  expect(button('.cache')).toBeDefined();
});

it('counts the folders inside each row, the hidden ones only while the switch shows them', async () => {
  await open('/mnt/user');
  expect(button('media')?.textContent).toContain('2 folders');
  expect(button('archive')?.textContent).toContain('1000+ folders');
  expect(button('locked')?.textContent).toBe('locked›');

  await act(async () => document.querySelector<HTMLButtonElement>('[role="switch"]')!.click());
  expect(button('media')?.textContent).toContain('3 folders');
  expect(button('.cache')?.textContent).toContain('empty');
});

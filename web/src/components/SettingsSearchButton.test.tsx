// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { Link, MemoryRouter, Navigate, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { setLabelMode } from '../lib/labelModes';
import { ToastProvider } from '../lib/toast';
import { requestSearchFocus } from '../pages/settings/jump';
import { SettingsSearch } from '../pages/settings/SettingsSearch';
import { Sidebar } from './Sidebar';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const reply = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

let root: Root;
let host: HTMLDivElement;
let labels: string;

beforeEach(() => {
  labels = 'both';
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  vi.stubGlobal(
    'WebSocket',
    class {
      close() {}
      send() {}
    },
  );
  Object.defineProperty(document, 'fonts', { configurable: true, value: { ready: Promise.resolve() } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/settings') return reply({ sidebarLabels: labels });
      if (url.startsWith('/api/uistate')) return reply({});
      return reply([]);
    }),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  setLabelMode('sidebar', 'both');
  vi.unstubAllGlobals();
});

/** The settings as pages/Settings.tsx lays them out: the bare address moves on to a page. */
const settings = (
  <div data-settings-content>
    <SettingsSearch pages={[]} />
    <Link to="/settings/network">Network</Link>
    <Routes>
      <Route index element={<Navigate to="/settings/look" replace />} />
      <Route path="*" element={null} />
    </Routes>
  </div>
);

const render = (at: string) =>
  act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter initialEntries={[at]}>
            <Sidebar />
            <Routes>
              <Route path="/settings/*" element={settings} />
              <Route path="*" element={null} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );

const glass = () => host.querySelector<HTMLButtonElement>('button[aria-label="Search all settings"]');
const field = () => host.querySelector<HTMLInputElement>('input[role="combobox"]');
const press = (el: HTMLElement | null) => act(async () => el?.click());

it('opens the settings search with the caret in it', async () => {
  await render('/settings/look');
  expect(field()).toBeNull();
  expect(glass()?.getAttribute('aria-expanded')).toBe('false');
  await press(glass());
  expect(field()).not.toBeNull();
  expect(document.activeElement).toBe(field());
  expect(glass()?.getAttribute('aria-expanded')).toBe('true');
});

it('puts the settings search away on a second press, with what was typed', async () => {
  await render('/settings/look');
  await press(glass());
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(field(), 'proxy');
    field()?.dispatchEvent(new Event('input', { bubbles: true }));
  });
  expect(field()?.value).toBe('proxy');
  await press(glass());
  expect(field()).toBeNull();
  expect(glass()?.getAttribute('aria-expanded')).toBe('false');
  await press(glass());
  expect(field()?.value).toBe('');
});

it('says the search is closed after another settings page put it away', async () => {
  await render('/settings/look');
  await press(glass());
  await press(host.querySelector('a[href="/settings/network"]'));
  expect(field()).toBeNull();
  expect(glass()?.getAttribute('aria-expanded')).toBe('false');
});

it('stands beside the Settings link, not inside it', async () => {
  await render('/settings');
  expect(glass()).not.toBeNull();
  expect(glass()?.closest('a')).toBeNull();
});

it('is there on the settings pages only', async () => {
  await render('/downloads');
  expect(host.querySelector('a[href="/settings"]')).not.toBeNull();
  expect(glass()).toBeNull();
});

it('leaves the narrow rail to the glyphs', async () => {
  labels = 'glyph';
  await render('/settings/look');
  await vi.waitFor(() => expect(host.querySelector('a[aria-label="Settings"]')).not.toBeNull());
  expect(glass()).toBeNull();
});

it('waits with the caret for the page the settings open on', async () => {
  await render('/downloads');
  await act(async () => {
    host.querySelector<HTMLElement>('a[href="/settings"]')?.click();
    requestSearchFocus();
  });
  expect(field()).not.toBeNull();
  expect(document.activeElement).toBe(field());
});

it('takes the caret when it is asked for on an open settings page', async () => {
  await render('/settings/network');
  await act(async () => requestSearchFocus());
  expect(document.activeElement).toBe(field());
});

it('takes the caret on the slash key', async () => {
  await render('/settings/network');
  await act(async () => void document.body.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true })));
  expect(document.activeElement).toBe(field());
});

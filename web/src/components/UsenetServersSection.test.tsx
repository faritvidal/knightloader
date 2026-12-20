// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { USENET_PROVIDERS } from '../lib/usenetProviders';
import { UsenetServerWindows, useUsenetServers } from './UsenetServersSection';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.stubGlobal('matchMedia', () => ({ matches: false }));
  vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})));
  vi.stubGlobal('IntersectionObserver', class {
    observe() {}
    disconnect() {}
  });
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

/** The servers with the window for a new one open. */
function Adding() {
  const data = useUsenetServers();
  return <UsenetServerWindows data={{ ...data, open: { kind: 'add' } }} />;
}

it('picks a new server from a handful of tiles with no search, the first one focused', () => {
  act(() =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <Adding />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  const tiles = [...document.querySelectorAll<HTMLButtonElement>('.glim-provider-pick button')];
  expect(tiles).toHaveLength(USENET_PROVIDERS.length + 1);
  expect(document.querySelector('input[type="search"]')).toBeNull();
  expect(document.activeElement).toBe(tiles[0]);
});

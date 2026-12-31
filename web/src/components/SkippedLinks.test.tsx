// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { SkippedLinks } from './SkippedLinks';

const skipped = [
  { url: 'https://example.org/a.rar', kind: 'duplicate', reason: 'already in the list', at: '2026-10-30T12:00:00Z' },
];

vi.mock('../lib/api', async (original) => ({
  ...(await original<typeof import('../lib/api')>()),
  connectWS: () => () => {},
  fetchSkipped: async () => skipped,
}));

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } })),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function showAt(width: number) {
  vi.stubGlobal('matchMedia', (query: string) => {
    const max = /max-width:\s*([\d.]+)px/.exec(query);
    return { matches: max !== null && width <= Number(max[1]), addEventListener() {}, removeEventListener() {} };
  });
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <SkippedLinks />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  return host.querySelector('section')!;
}

it('stands in the page on a phone, where it would cover the list', async () => {
  const notice = await showAt(390);
  expect(notice.textContent).toContain('example.org/a.rar');
  expect(notice.closest('.fixed')).toBeNull();
});

it('floats on a wide window', async () => {
  const notice = await showAt(1280);
  expect(notice.closest('.fixed')).not.toBeNull();
});

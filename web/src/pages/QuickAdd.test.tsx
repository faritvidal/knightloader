// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { QuickAdd } from './QuickAdd';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let posts: { url: string; body: unknown }[];
let created: unknown;

beforeEach(() => {
  posts = [];
  created = [{ id: 't1', name: 'a.zip', status: 'collected' }];
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      if (init?.method === 'POST') posts.push({ url, body: JSON.parse(String(init.body)) });
      return Promise.resolve(new Response(JSON.stringify(created), { headers: { 'Content-Type': 'application/json' } }));
    }),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

async function open(query: string, frontFor = 1000) {
  await act(async () =>
    root.render(
      <MemoryRouter initialEntries={[`/quickadd${query}`]}>
        <I18nProvider>
          <QuickAdd />
        </I18nProvider>
      </MemoryRouter>,
    ),
  );
  const now = performance.now.bind(performance);
  vi.spyOn(performance, 'now').mockImplementation(() => now() + frontFor);
}

const addButton = () => [...host.querySelectorAll('button')].find((b) => b.textContent === 'Add')!;

describe('QuickAdd', () => {
  it('fills in what a link hands it and adds nothing until Add is pressed', async () => {
    await open('?url=https%3A%2F%2Ffiles.example%2Fa.zip&title=Holiday&to=cellar');
    expect(posts).toEqual([]);
    expect(host.querySelector('textarea')!.value).toBe('https://files.example/a.zip');
    expect(host.innerHTML).toContain('Check what came in, then press Add.');
    expect(host.textContent).toContain('Sending to “cellar”.');
    expect(document.activeElement).toBe(addButton());

    await act(async () => addButton().click());
    expect(posts).toEqual([
      { url: '/api/instances/cellar/links', body: { links: 'https://files.example/a.zip', package: 'Holiday', report: true } },
    ]);
    expect(host.textContent).toContain('Added “a.zip” to the link collector.');
  });

  it('does not say a link was added when a filter rule held it back', async () => {
    created = [{ id: 't1', name: 'a.zip', status: 'collected', skipped: true }];
    await open('?url=https%3A%2F%2Ffiles.example%2Fa.zip');
    await act(async () => addButton().click());
    expect(host.textContent).not.toContain('Added');
    expect(host.textContent).toContain('Nothing was staged: 1 link(s) rejected');
    expect([...host.querySelectorAll('button')].map((b) => b.textContent)).not.toContain('Undo');
  });

  it('says a protected page is being opened rather than that nothing was added', async () => {
    created = { tasks: [], listed: [], opening: ['https://www.keeplinks.org/p16/abc'] };
    await open('?url=https%3A%2F%2Fwww.keeplinks.org%2Fp16%2Fabc');
    await act(async () => addButton().click());
    expect(host.textContent).not.toContain('Nothing was added');
    expect(host.textContent).toContain('Opening 1 protected page');
  });

  it('takes no click or held Enter that began on the page that opened it', async () => {
    await open('?url=https%3A%2F%2Ffiles.example%2Fa.zip', 0);
    await act(async () => addButton().click());
    expect(posts).toEqual([]);
    const held = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, bubbles: true, cancelable: true });
    act(() => void addButton().dispatchEvent(held));
    expect(held.defaultPrevented).toBe(true);
  });

  it('opens on an empty box when nothing was handed over', async () => {
    await open('');
    expect(posts).toEqual([]);
    expect(host.querySelector('textarea')!.value).toBe('');
    expect(addButton().disabled).toBe(true);
  });
});

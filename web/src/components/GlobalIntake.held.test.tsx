// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const clipboard = vi.hoisted(() => {
  const state = { text: '' };
  // WATCH_SUPPORTED is read when the module loads.
  Object.defineProperty(navigator, 'clipboard', { value: { readText: async () => state.text }, configurable: true });
  return state;
});

import { I18nProvider } from '../lib/i18n';
import { GlobalIntake } from './GlobalIntake';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const NAS = 'http://192.168.1.1/film.mkv';
const MAGNET = 'magnet:?xt=urn:btih:abc';
const OTHER = 'http://192.168.1.2/serie.mkv';

let root: Root;
let sent: { url: string; body: Record<string, unknown> }[];
let answer: (body: Record<string, unknown>) => unknown;

beforeEach(async () => {
  vi.useFakeTimers();
  vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  localStorage.clear();
  localStorage.setItem('knightloader.clipboardWatch', 'on');
  clipboard.text = 'before';
  sent = [];
  answer = (body) => ({ tasks: [], listed: [], opening: [], held: body.clipboard ? String(body.links).split('\n') : [] });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url.startsWith('/api/uistate')) return Response.json({ clipboardWatchTarget: 'nas' });
      if (url.endsWith('/links')) {
        const body = JSON.parse(String(init?.body)) as Record<string, unknown>;
        sent.push({ url, body });
        return Response.json(answer(body));
      }
      const put = init?.method === 'PUT';
      return new Response(put ? '{"stop":false}' : null, { status: put ? 200 : 204 });
    }),
  );
  const host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  await act(async () =>
    root.render(
      <I18nProvider>
        <GlobalIntake />
      </I18nProvider>,
    ),
  );
  await wait(1300);
});

afterEach(() => {
  act(() => root.unmount());
  document.body.replaceChildren();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const wait = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

async function copy(text: string) {
  clipboard.text = text;
  await wait(1300);
}

const windows = () => [...document.querySelectorAll('[role="dialog"]')];
const button = (name: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find((b) => b.textContent === name)!;

const added = () => sent.filter((s) => !s.body.clipboard);

it('asks once about the links of one copy that were held, and adds them on a yes', async () => {
  await copy(`${NAS}\n${MAGNET}`);
  expect(windows()).toHaveLength(1);
  expect(windows()[0]!.textContent).toContain('Add these copied links?');
  expect(windows()[0]!.textContent).toContain('192.168.1.1, Magnet');

  await wait(600);
  await act(async () => button('Add').click());
  expect(added()).toEqual([{ url: '/api/instances/nas/links', body: { links: `${NAS}\n${MAGNET}`, package: '', report: true } }]);
  await wait(1000);
  expect(windows()).toHaveLength(0);
});

it('asks about links copied while the question is open in one of their own', async () => {
  await copy(NAS);
  await copy(MAGNET);
  await copy(`${NAS}\n${OTHER}`);
  expect(windows()).toHaveLength(1);
  expect(windows()[0]!.textContent).toContain('Add this copied link?');
  await act(async () => button('Add').click());
  expect(added().map((s) => s.body.links)).toEqual([NAS]);

  // The second click of a double-click lands on the next question.
  await act(async () => button('Add')?.click());
  expect(added()).toHaveLength(1);
  await wait(1000);
  expect(windows()).toHaveLength(1);
  expect(windows()[0]!.textContent).toContain('Magnet, 192.168.1.2');
  await act(async () => button('Add').click());
  expect(added().map((s) => s.body.links)).toEqual([NAS, `${MAGNET}\n${OTHER}`]);
  await wait(1000);
  expect(windows()).toHaveLength(0);
});

it('adds nothing on a no', async () => {
  await copy(NAS);
  await act(async () => button('Cancel').click());
  await wait(1000);
  expect(windows()).toHaveLength(0);
  expect(sent).toHaveLength(1);
});

it('asks nothing when an instance from before the question answers', async () => {
  answer = () => [{ id: '1', url: NAS }];
  await copy(NAS);
  expect(sent).toHaveLength(1);
  expect(windows()).toHaveLength(0);
});

// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

type UIStateModule = typeof import('./uistate');

let stored: Record<string, unknown>;
let refuse: boolean;
let puts: Record<string, unknown>[];
let ui: UIStateModule;

beforeEach(async () => {
  vi.useFakeTimers();
  vi.resetModules();
  stored = { columns: [120, 80], 'onboarding.done': true };
  refuse = true;
  puts = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (_url: string, init?: RequestInit) => {
      if (init?.method === 'PUT') {
        puts.push(JSON.parse(String(init.body)));
        return new Response(null, { status: 204 });
      }
      if (refuse) return new Response('unauthorized', { status: 401 });
      return Response.json(stored);
    }),
  );
  ui = await import('./uistate');
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it('holds writes made before the stored document arrived and merges them into it', async () => {
  void ui.readUIState();
  await vi.advanceTimersByTimeAsync(0);
  ui.writeUIState('whatsNew', { version: 'v3.0.8' });
  await vi.advanceTimersByTimeAsync(5_000);
  expect(puts).toEqual([]);

  refuse = false;
  await vi.advanceTimersByTimeAsync(60_000);
  expect(puts[puts.length - 1]).toEqual({ columns: [120, 80], 'onboarding.done': true, whatsNew: { version: 'v3.0.8' } });
});

it('answers readers with the stored document, not an empty one, after a refused first read', async () => {
  let answer: Record<string, unknown> | undefined;
  void ui.readUIState().then((s) => (answer = s));
  await vi.advanceTimersByTimeAsync(0);
  expect(answer).toBeUndefined();

  refuse = false;
  await vi.advanceTimersByTimeAsync(60_000);
  expect(answer).toEqual(stored);
});

it('reads again at once after a sign-in', async () => {
  let answer: Record<string, unknown> | undefined;
  void ui.readUIState().then((s) => (answer = s));
  await vi.advanceTimersByTimeAsync(0);

  refuse = false;
  ui.reloadUIState();
  await vi.advanceTimersByTimeAsync(0);
  expect(answer).toEqual(stored);
});

it('sends the document again on pagehide while an earlier write is still out', async () => {
  refuse = false;
  await ui.readUIState();
  let release!: () => void;
  vi.mocked(fetch).mockImplementationOnce(async (_url, init) => {
    puts.push(JSON.parse(String(init?.body)));
    await new Promise<void>((r) => (release = r));
    return new Response(null, { status: 204 });
  });
  ui.writeUIState('savedView', 'mine');
  void ui.flushUIState();
  await vi.advanceTimersByTimeAsync(0);
  expect(puts).toHaveLength(1);

  dispatchEvent(new Event('pagehide'));
  await vi.advanceTimersByTimeAsync(0);
  expect(puts).toHaveLength(2);
  const calls = vi.mocked(fetch).mock.calls;
  const last = calls[calls.length - 1];
  expect(last[1]).toMatchObject({ method: 'PUT', keepalive: true });
  expect(puts[1]).toMatchObject({ savedView: 'mine' });
  release();
});

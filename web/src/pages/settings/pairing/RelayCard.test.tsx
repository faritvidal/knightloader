// @vitest-environment jsdom
import { act, useState } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { ConnectInfo, RelayConfig } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { RELAY_RUN_COMMAND, RelayCard } from './RelayCard';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      disconnect() {}
    },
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

const group = {
  active: false,
  connected: false,
  passwordSet: true,
  relayUrl: '',
  selfHosted: false,
  relayMode: 'project',
  projectRelayUrl: 'wss://parleyport.halleluja.design/relay/connect',
  name: 'nas',
  members: [],
  apps: [],
  away: [],
  joinedAgo: 0,
  memberSeen: false,
  pending: [],
  awaiting: false,
  fingerprint: '',
  relayKeyDropped: false,
  droppedInstances: [],
  behind: [],
} satisfies ConnectInfo;

const relay: RelayConfig = { mode: 'project', relayUrl: '', connected: false, serve: false, serveClients: 0 };

function draw(g: Partial<ConnectInfo>, r: Partial<RelayConfig> = {}) {
  act(() =>
    root.render(
      <I18nProvider>
        <RelayCard group={{ ...group, ...g }} relay={{ ...relay, ...r }} onRelay={() => {}} />
      </I18nProvider>,
    ),
  );
}

const state = () => host.querySelector('[data-relay="state"]')!.textContent;
const address = () => host.querySelector<HTMLInputElement>('[data-relay="address"] input')!;
const picture = () => host.querySelector('svg[role="img"]')!.getAttribute('aria-label');

describe('RelayCard', () => {
  it('says there is no group yet instead of not reachable before a phrase', () => {
    draw({});
    expect(state()).toBe('No group yet');
    expect(host.textContent).not.toContain('What to check');
  });

  it('reports the connection once there is a group', () => {
    draw({ active: true });
    expect(state()).toBe('Relay not reachable');
    draw({ active: true }, { connected: true });
    expect(state()).toBe('Connected');
  });

  it('says No relay when none is picked, group or not', () => {
    draw({ relayMode: 'off' }, { mode: 'off' });
    expect(state()).toBe('No relay');
  });

  it('lists what to check while a group cannot reach its relay', () => {
    const onRefresh = vi.fn();
    act(() =>
      root.render(
        <I18nProvider>
          <RelayCard group={{ ...group, active: true }} relay={relay} onRelay={() => {}} onRefresh={onRefresh} />
        </I18nProvider>,
      ),
    );
    expect(host.textContent).toContain('What to check');
    expect(host.textContent).toContain('parleyport.halleluja.design');
    act(() => [...host.querySelectorAll('button')].find((b) => b.textContent === 'Check again')!.click());
    expect(onRefresh).toHaveBeenCalledTimes(1);

    draw({ active: true }, { connected: true });
    expect(host.textContent).not.toContain('What to check');
  });

  it('draws the route that is picked, and this instance as the relay once it serves one', () => {
    draw({});
    expect(picture()).toContain('through the relay');
    draw({ relayMode: 'own' }, { mode: 'own', serve: true });
    expect(picture()).toContain('One KnightLoader is the relay itself');
    draw({ relayMode: 'off' }, { mode: 'off' });
    expect(picture()).toContain('only on the same network');
  });

  it('offers serving the relay as a route of its own beside the other three', () => {
    draw({});
    const routes = [...host.querySelectorAll('[role="radio"]')].map((b) => b.textContent);
    expect(routes).toEqual(['Project relay', 'Own relay', 'KnightLoader instance', 'No relay']);
    draw({ relayMode: 'own' }, { mode: 'own' });
    expect(picked('Own relay')).toBe(true);
    expect(host.querySelector('[data-relay="serve"]')).toBeNull();
    expect(address().placeholder).toBe('wss://relay.example.org');
  });

  it('shows an instance that serves the relay on that route, with who is connected to it', () => {
    draw({ relayMode: 'own', active: true }, { mode: 'own', serve: true, serveClients: 2, connected: true });
    expect(picked('KnightLoader instance')).toBe(true);
    expect(host.textContent).toContain('Connected right now: 2');
    expect(address().placeholder).toBe('https://knightloader.example.org/relay/connect');
  });

  it('stores the switch with the route, on for serving and off for every other one', async () => {
    const sent: unknown[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        const body = JSON.parse(String(init!.body)) as { mode: RelayConfig['mode']; serve: boolean };
        sent.push(body);
        return Response.json({ ...relay, mode: body.mode, serve: body.serve });
      }),
    );
    act(() =>
      root.render(
        <I18nProvider>
          <Stateful start={relay} />
        </I18nProvider>,
      ),
    );
    await act(async () => tab('KnightLoader instance').click());
    expect(sent[sent.length - 1]).toMatchObject({ mode: 'own', serve: true });
    expect(picked('KnightLoader instance')).toBe(true);

    await act(async () => tab('Own relay').click());
    expect(sent[sent.length - 1]).toMatchObject({ mode: 'own', serve: false });
    expect(picked('Own relay')).toBe(true);

    await act(async () => tab('KnightLoader instance').click());
    await act(async () => tab('Project relay').click());
    expect(sent[sent.length - 1]).toMatchObject({ mode: 'project', serve: false });
  });

  it('offers the command that starts an own relay only while the own route is picked', () => {
    draw({ active: true }, { mode: 'own', relayUrl: 'wss://relay.example' });
    const run = host.querySelector('[data-relay="run-own"]')!;
    expect(run.querySelector('input')!.value).toBe(RELAY_RUN_COMMAND);
    draw({ active: true });
    expect(host.querySelector('[data-relay="run-own"]')).toBeNull();
  });

  it('says what the relay sees and what it does not in a window, and offers none without a relay', () => {
    const dialog = () => document.body.querySelector('[role="dialog"]');
    const opener = () => host.querySelector<HTMLButtonElement>('[data-relay="sees"]');
    draw({});
    act(() => opener()!.click());
    expect(dialog()!.textContent).toContain('The relay sees:');
    expect(dialog()!.textContent).toContain('The relay does not see:');
    // A window that only tells has no foot, and Escape closes it.
    act(() => dialog()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })));
    expect(dialog()).toBeNull();

    draw({ relayMode: 'off' }, { mode: 'off' });
    expect(opener()).toBeNull();
  });

  it('goes back to the stored mode when picking another one fails', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('the settings could not be saved', { status: 500 })));
    draw({ active: true });
    await act(async () => tab('Own relay').click());
    expect(picked('Project relay')).toBe(true);
    expect(host.querySelector('[data-relay="address"]')).toBeNull();
  });

  it('keeps what is typed while an earlier address is being saved', async () => {
    vi.useFakeTimers();
    try {
      const answers: ((body: RelayConfig) => void)[] = [];
      vi.stubGlobal(
        'fetch',
        vi.fn(
          () =>
            new Promise<Response>((resolve) => answers.push((body) => resolve(Response.json(body)))),
        ),
      );
      act(() =>
        root.render(
          <I18nProvider>
            <Stateful />
          </I18nProvider>,
        ),
      );
      type(address(), 'https://relay.example');
      await act(async () => vi.advanceTimersByTime(800));
      type(address(), 'https://relay.example.org');
      await act(async () => answers[0]({ ...relay, mode: 'own', relayUrl: 'https://relay.example' }));
      expect(address().value).toBe('https://relay.example.org');
    } finally {
      vi.useRealTimers();
    }
  });
});

const tab = (name: string) => [...host.querySelectorAll<HTMLButtonElement>('[role="radio"]')].find((b) => b.textContent === name)!;
const picked = (name: string) => tab(name).getAttribute('aria-checked') === 'true';

/** RelayCard with the page's own state around it, so a save's answer reaches the card. */
function Stateful({ start = { ...relay, mode: 'own' } }: { start?: RelayConfig }) {
  const [r, setR] = useState<RelayConfig>(start);
  return <RelayCard group={{ ...group, active: true, relayMode: 'own' }} relay={r} onRelay={setR} />;
}

/** Types into a controlled input the way a keystroke does. */
function type(el: HTMLInputElement, value: string) {
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, value);
    el.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

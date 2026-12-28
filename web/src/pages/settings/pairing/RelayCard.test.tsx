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
  id: '',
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
  });

  it('reports the connection once there is a group', () => {
    draw({ active: true });
    expect(state()).toBe('No connection');
    draw({ active: true }, { connected: true });
    expect(state()).toBe('Connected');
  });

  it('reads a relay stored as off as ParleyPort', () => {
    draw({ relayMode: 'off' }, { mode: 'off' });
    expect(picked('ParleyPort')).toBe(true);
  });

  it('keeps what to check in the window behind its button and checks again on the card', () => {
    const onRefresh = vi.fn();
    act(() =>
      root.render(
        <I18nProvider>
          <RelayCard group={{ ...group, active: true }} relay={relay} onRelay={() => {}} onRefresh={onRefresh} />
        </I18nProvider>,
      ),
    );
    expect(document.body.textContent).not.toContain('What you can check');
    act(() => button('Info & setup').click());
    expect(windowPart('check')).toContain('What you can check');
    act(() => button('Check again').click());
    expect(onRefresh).toHaveBeenCalledTimes(1);
  });

  it('draws the route that is picked, and this instance as the relay once it serves one', () => {
    draw({});
    expect(picture()).toContain('through the relay');
    draw({ relayMode: 'project' }, { mode: 'project', serve: true });
    expect(picture()).toContain('One KnightLoader is the relay itself');
  });

  it('offers three ways and asks for an address only on the self-hosted one', () => {
    draw({});
    const routes = [...host.querySelectorAll('[role="radio"]')].map((b) => b.textContent);
    expect(routes).toEqual(['ParleyPort', 'Self-hosted', 'This instance']);
    expect(host.querySelector('[data-relay="address"]')).toBeNull();
    draw({ relayMode: 'own' }, { mode: 'own' });
    expect(picked('Self-hosted')).toBe(true);
    expect(address().placeholder).toBe('relay.example.org:8760');
    draw({}, { serve: true });
    expect(picked('This instance')).toBe(true);
    expect(host.querySelector('[data-relay="address"]')).toBeNull();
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
    await act(async () => tab('This instance').click());
    expect(sent[sent.length - 1]).toMatchObject({ mode: 'project', serve: true });
    expect(picked('This instance')).toBe(true);

    await act(async () => tab('Self-hosted').click());
    expect(sent[sent.length - 1]).toMatchObject({ mode: 'own', serve: false });
    expect(picked('Self-hosted')).toBe(true);

    await act(async () => tab('This instance').click());
    await act(async () => tab('ParleyPort').click());
    expect(sent[sent.length - 1]).toMatchObject({ mode: 'project', serve: false });
  });

  it('offers the command that starts an own relay in the window of the self-hosted way', () => {
    draw({ active: true }, { mode: 'own', relayUrl: 'wss://relay.example' });
    act(() => button('Info & setup').click());
    expect(document.body.querySelector<HTMLInputElement>('[data-relay="command"] input')!.value).toBe(RELAY_RUN_COMMAND);
  });

  it('says in its window what the relay sees and what it does not', () => {
    draw({});
    expect(document.body.querySelector('[role="dialog"]')).toBeNull();
    act(() => button('Info & setup').click());
    expect(windowPart('sees')).toContain('What the relay sees');
    expect(windowPart('hidden')).not.toBe('');
  });

  it("draws KnightLoader's logo for both instances in the route picture", () => {
    draw({});
    const marks = host.querySelectorAll('.glim-relay-pic image');
    expect(marks.length).toBeGreaterThanOrEqual(2);
  });

  it('goes back to the stored mode when picking another one fails', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('the settings could not be saved', { status: 500 })));
    draw({ active: true });
    await act(async () => tab('Self-hosted').click());
    expect(picked('ParleyPort')).toBe(true);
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

const button = (name: string) =>
  [...document.body.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent === name || b.getAttribute('aria-label') === name,
  )!;
const windowPart = (part: string) => document.body.querySelector(`[role="dialog"] [data-relay="${part}"]`)?.textContent ?? '';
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

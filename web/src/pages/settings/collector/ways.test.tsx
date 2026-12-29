// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Way } from '../../../components/pictures/WaysIn';
import type { FeedSubscription } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { SettingsProvider, type SettingsDraft } from '../context';
import type { Feature } from '../features';
import { clearJump, pendingJump } from '../jump';
import { useWays } from './ways';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let seen: { ways: Way[]; open: (id: string) => void; at: string };

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  clearJump();
  vi.unstubAllGlobals();
});

const feature = (id: string, fields: Partial<Feature> = {}): Feature => ({
  id,
  verdict: 'shipped',
  page: 'collector',
  enabled: false,
  switch: 'setting',
  parked: false,
  ...fields,
});

function Probe({ watch }: { watch: boolean }) {
  const { ways, open } = useWays(watch);
  seen = { ways, open, at: useLocation().pathname };
  return null;
}

async function mount(
  modules: Feature[],
  answers: { apps?: unknown[]; members?: unknown[] } = {},
  watch = false,
  feeds: FeedSubscription[] = [],
) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => {
      const body = { members: answers.members ?? [], apps: answers.apps ?? [] };
      return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
    }),
  );
  const features = { features: { modules, pages: [] }, toggle: async () => {} };
  await act(async () =>
    root.render(
      <I18nProvider>
        <MemoryRouter initialEntries={['/settings/collector']}>
          <SettingsProvider draft={{ cfg: { feeds } } as unknown as SettingsDraft} features={features}>
            <Probe watch={watch} />
          </SettingsProvider>
        </MemoryRouter>
      </I18nProvider>,
    ),
  );
}

const state = (id: string) => seen.ways.find((w) => w.id === id)?.state;

describe('the ways into the collector', () => {
  it('are open, off or not set up as the modules stand', async () => {
    await mount([
      feature('cnl', { enabled: true }),
      feature('crawler'),
      feature('watch', { switch: 'parked' }),
    ]);
    expect(state('cnl')).toBe('on');
    expect(state('crawler')).toBe('off');
    // A folder that was never named is not set up.
    expect(state('watch')).toBe('unset');
    // Pasting and adding a file have no switch.
    expect([state('paste'), state('file'), state('bookmarklet')]).toEqual(['on', 'on', 'on']);
  });

  it('show the subscriptions as on while one of them is', async () => {
    const row = (url: string, disabled = false): FeedSubscription => ({ url, intervalMinutes: 0, disabled });
    await mount([], {}, false, [row('https://a.example/rss'), row('https://b.example/rss', true)]);
    expect(seen.ways.find((w) => w.id === 'feeds')).toMatchObject({ state: 'on', detail: '1 subscription' });
    await mount([], {}, false, [row('https://a.example/rss', true)]);
    expect(state('feeds')).toBe('off');
    await mount([]);
    expect(state('feeds')).toBe('unset');
  });

  it('leave out a way this build does not have', async () => {
    await mount([feature('cnl', { verdict: 'not-built' })]);
    expect(seen.ways.map((w) => w.id)).toEqual(['paste', 'file', 'clipboard', 'feeds', 'extension', 'bookmarklet', 'phone']);
  });

  it('follow the clipboard watch of this browser', async () => {
    await mount([], {}, true);
    expect(state('clipboard')).toBe('on');
    await mount([], {}, false);
    expect(state('clipboard')).toBe('off');
  });

  it('count a phone and a browser extension once they have joined the group, by name', async () => {
    await mount([], {
      apps: [
        { id: '1', name: 'Pixel', deployment: 'mobile' },
        { id: '2', name: 'Brave', deployment: 'extension' },
      ],
    });
    expect(seen.ways.find((w) => w.id === 'phone')).toMatchObject({ state: 'on', detail: 'Pixel' });
    expect(seen.ways.find((w) => w.id === 'extension')).toMatchObject({ state: 'on', detail: 'Brave' });
  });

  it('count a phone and a browser extension as not set up while the group has neither', async () => {
    await mount([]);
    expect([state('phone'), state('extension')]).toEqual(['unset', 'unset']);
  });

  it('count the other instances while the module is on', async () => {
    await mount([feature('federation', { enabled: true })], { members: [{ id: 'id-nas', name: 'nas' }] });
    expect(seen.ways.find((w) => w.id === 'instances')).toMatchObject({ state: 'on', detail: 'nas' });
  });

  it('count the instances as off with their module', async () => {
    await mount([feature('federation')]);
    expect(state('instances')).toBe('off');
  });

  it('go to the row a way is set up in', async () => {
    await mount([feature('downloadclient')]);
    act(() => seen.open('downloadclient'));
    expect(seen.at).toBe('/settings/access');
    expect(pendingJump()).toMatchObject({
      page: 'access',
      title: 'settings.access.tokens.title',
      label: 'settings.module.downloadclient',
    });
  });
});

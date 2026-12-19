// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider, applyStoredLanguage } from '../lib/i18n';
import { load } from '../lib/locales';
import { catalogEntry } from '../lib/catalogs/catalog';
import { DOWNLOAD_PROVIDERS } from '../lib/catalogs/downloadProviders';
import { type AccountTraffic, ServiceConnection, TrafficLine } from './AccountConnection';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  // A bundled mark is drawn once it scrolls into view, which jsdom has none of.
  vi.stubGlobal('IntersectionObserver', class {
    observe() {}
    disconnect() {}
  });
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 10, 15, 10, 0));
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  localStorage.clear();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** The line's text with the app set to lang, applied as the boot does. */
async function line(traffic: AccountTraffic, lang = 'en'): Promise<string> {
  localStorage.setItem('kl-lang', lang);
  applyStoredLanguage();
  await load(lang);
  act(() =>
    root.render(
      <I18nProvider>
        <TrafficLine traffic={traffic} />
      </I18nProvider>,
    ),
  );
  return host.textContent ?? '';
}

it('words a remainder with no stated total in the units every size uses', async () => {
  expect(await line({ leftKnown: true, left: 84 * 1024 ** 2 })).toBe('84 MB left');
});

it('shows a spent remainder as zero rather than as missing', async () => {
  expect(await line({ leftKnown: true, left: 0 })).toBe('0 byte left');
});

it('words a small allowance as what is used and what is left of its total', async () => {
  expect(await line({ limit: 98_828_288, used: 98_828_288 - 88_348_718 })).toBe('10 MB used84.3 MB of 94.3 MB left');
});

it('fills the allowance bar in the accent, then amber, then red as it runs out', async () => {
  const fill = async (used: number) => {
    await line({ limit: 100e9, used });
    return host.querySelector('[role="meter"] > span')!.className;
  };
  expect(await fill(50e9)).toContain('bg-accent');
  expect(await fill(80e9)).toContain('bg-statusWarnSolid');
  expect(await fill(95e9)).toContain('bg-statusFailSolid');
  expect(host.querySelector('[role="meter"]')!.getAttribute('aria-valuenow')).toBe('95');
});

it('words a plan of a thousand million bytes in megabytes, since it is under a gigabyte', async () => {
  expect(await line({ limit: 1e9, used: 0 })).toBe('0 byte used954 MB of 954 MB left');
});

it("names a reset later today as a time in the app's language", async () => {
  const at = new Date(2026, 10, 15, 18, 24);
  expect(await line({ leftKnown: true, left: 0, resetsAt: at.toISOString() }, 'en')).toMatch(/^0 byte left6:24:00\sPM$/);
});

it("names a reset on another day with its date in the app's language", async () => {
  const at = new Date(2026, 10, 16, 18, 24);
  expect(await line({ leftKnown: true, left: 0, resetsAt: at.toISOString() }, 'de')).toBe('Noch 0 Byte16.11.2026, 18:24');
});

const text = { test: 'Test', edit: 'Edit', remove: 'Remove' };

it("shows a service's bundled mark where it stands in for the catalog mark", () => {
  act(() =>
    root.render(
      <ServiceConnection name="AllDebrid" catalogMark={catalogEntry(DOWNLOAD_PROVIDERS, 'alldebrid')?.mark} host="alldebrid.com" text={text} />,
    ),
  );
  expect(host.innerHTML).toContain('/hosters/alldebrid.com');
  expect(host.querySelector('.glim-connection-mark--wordmark')).toBeNull();
});

it('keeps the catalog mark of a service whose bundled picture does not stand in for it', () => {
  act(() =>
    root.render(
      <ServiceConnection name="CocoLeech" catalogMark={catalogEntry(DOWNLOAD_PROVIDERS, 'cocoleech')?.mark} host="cocoleech.com" text={text} />,
    ),
  );
  expect(host.innerHTML).not.toContain('/hosters/cocoleech.com');
});

it('gives a bundled wordmark the width of a name on its tile', () => {
  act(() => root.render(<ServiceConnection name="Jumploads" host="jumploads.com" text={text} />));
  expect(host.querySelector('.glim-connection-mark--wordmark')).not.toBeNull();
});

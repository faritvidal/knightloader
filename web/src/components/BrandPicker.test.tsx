// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { HOSTER_LOGOS } from '../lib/hosterLogos';
import { I18nProvider } from '../lib/i18n';
import { BrandPicker, siteOf, type Brand } from './BrandPicker';
import { Modal } from './ui';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

/** The one call of node:fs used here; the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  // The settings behind the window come from the server, which is not here.
  vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})));
  // The logos are fetched for tiles in view, which jsdom has none of.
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

const BRANDS: Brand[] = [
  { id: 'torbox', name: 'TorBox', host: 'https://torbox.app/settings', sub: 'Connected', held: true },
  { id: 'alldebrid', name: 'AllDebrid', host: 'https://alldebrid.com/apikeys', sub: 'alldebrid.com' },
];

function Window({
  onPick,
  onClose = () => {},
  selected,
}: {
  onPick: (id: string) => void;
  onClose?: () => void;
  selected?: string;
}) {
  return (
    <I18nProvider>
      <Modal title="Pick a service" height="capped" onClose={onClose}>
        <BrandPicker brands={BRANDS} onPick={onPick} none="Nothing here" selected={selected} />
      </Modal>
    </I18nProvider>
  );
}

const tiles = () => [...host.querySelectorAll('li')];
const field = () => host.querySelector('input[type="search"]');

it('lights a tile in its brand colour, never the accent', () => {
  act(() =>
    root.render(
      <I18nProvider>
        <BrandPicker
          brands={[
            ...BRANDS,
            { id: 'vpn', name: 'Some VPN', mark: <span />, paint: { tile: '#4ce576', ink: '#161616' } },
            { id: 'mcp', name: 'Zed', mark: <span />, tile: 'glim-tile-zed' },
          ]}
          onPick={() => {}}
          none=""
        />
      </I18nProvider>,
    ),
  );
  const [, alldebrid, vpn, mcp] = tiles();
  expect(alldebrid.style.getPropertyValue('--tile')).toBe(HOSTER_LOGOS.get('alldebrid.com')!.tile);
  expect(vpn.style.getPropertyValue('--tile')).toBe('#4ce576');
  expect(vpn.style.getPropertyValue('--tile-ink')).toBe('#161616');
  expect(mcp.className).toContain('glim-tile-zed');
  for (const tile of tiles()) {
    expect(tile.className).not.toContain('glim-tile-house');
    expect(tile.getAttribute('style') ?? '').not.toContain('accent');
  }
});

it('sets a long name smaller to fit its tile rather than cutting it', () => {
  // jsdom lays nothing out, so the name reports twice the width its tile gives it.
  const widths = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(100);
  const scroll = vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(function (this: HTMLElement) {
    return this.classList.contains('glim-readme-btn-name') ? 200 : 100;
  });
  act(() =>
    root.render(
      <I18nProvider>
        <BrandPicker brands={[{ id: 'kvs', name: 'discuss.eroscripts.com', host: 'discuss.eroscripts.com' }]} onPick={() => {}} none="" />
      </I18nProvider>,
    ),
  );
  widths.mockRestore();
  scroll.mockRestore();
  const name = host.querySelector<HTMLElement>('.glim-readme-btn-name')!;
  expect(name.style.fontSize).not.toBe('');
  const css = fs.readFileSync('src/index.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  expect(css).not.toMatch(/\.glim-provider-pick [^{]*glim-readme-btn-name[^{]*\{[^}]*ellipsis/);
});

it('lights a tile under the pointer without a sheen crossing it', () => {
  act(() =>
    root.render(
      <I18nProvider>
        <BrandPicker brands={BRANDS} onPick={() => {}} none="" />
      </I18nProvider>,
    ),
  );
  expect(host.querySelector('.glim-readme-btn-sheen')).toBeNull();
});

it('leaves a greyed-out brand without anything to light', () => {
  act(() =>
    root.render(
      <I18nProvider>
        <BrandPicker brands={[{ ...BRANDS[1], unavailable: 'Not here' }]} onPick={() => {}} none="" />
      </I18nProvider>,
    ),
  );
  const [tile] = tiles();
  expect(tile.className).toContain('glim-readme-btn-soon');
  expect(tile.querySelector('.glim-brand-tile, .glim-mark-hover, .glim-readme-btn-sheen')).toBeNull();
  expect(tile.getAttribute('style')).toBeNull();
});

it('draws every brand as a tile and hands back the one picked', () => {
  const picked: string[] = [];
  act(() => root.render(<Window onPick={(id) => picked.push(id)} />));
  expect(tiles().map((t) => t.querySelector('button')!.getAttribute('aria-label'))).toEqual([
    'TorBox Connected',
    'AllDebrid alldebrid.com',
  ]);
  act(() => tiles()[1].querySelector('button')!.click());
  expect(picked).toEqual(['alldebrid']);
});

it('keeps a second line that says a state in view', () => {
  act(() => root.render(<Window onPick={() => {}} />));
  expect(tiles().map((t) => t.className.includes('glim-readme-btn-unit--note'))).toEqual([true, false]);
});

it('opens without a search field, its first tile focused', () => {
  act(() => root.render(<Window onPick={() => {}} />));
  expect(field()).toBeNull();
  expect(document.activeElement).toBe(buttons()[0]);
});

it('closes on the first Escape', () => {
  const close = vi.fn();
  act(() => root.render(<Window onPick={() => {}} onClose={close} />));
  key(buttons()[0], 'Escape');
  expect(close).toHaveBeenCalledOnce();
});

it('marks the brand picked before and hands it the focus on the way back from its form', () => {
  act(() => root.render(<Window onPick={() => {}} selected="alldebrid" />));
  expect(buttons().map((b) => b.getAttribute('aria-current'))).toEqual([null, 'true']);
  expect(document.activeElement).toBe(buttons()[1]);
});

it('names the site an address belongs to', () => {
  expect(siteOf('https://www.premiumize.me/account')).toBe('premiumize.me');
  expect(siteOf('')).toBe('');
});

const key = (el: Element, k: string) => act(() => el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })));
const buttons = () => [...host.querySelectorAll<HTMLButtonElement>('li button')];

it('moves across the tiles with the arrow keys and stays on the first row going up', () => {
  act(() => root.render(<Window onPick={() => {}} />));
  buttons()[0].focus();
  key(buttons()[0], 'ArrowRight');
  expect(document.activeElement).toBe(buttons()[1]);
  key(buttons()[1], 'Home');
  expect(document.activeElement).toBe(buttons()[0]);
  key(buttons()[0], 'ArrowUp');
  expect(document.activeElement).toBe(buttons()[0]);
});


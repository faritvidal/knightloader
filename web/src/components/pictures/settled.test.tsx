// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../../lib/i18n';
import { PriorityFlow } from './PriorityFlow';
import { Routes, routesOf } from './Routes';
import { WaysIn } from './WaysIn';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
// Chromium stops repainting a paused svg, so a paused picture keeps the first frame of its way in.
const paused = vi.fn();
let host: HTMLDivElement;

beforeEach(() => {
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  // A picture that is never scrolled into view.
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      observe() {}
      disconnect() {}
    },
  );
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      disconnect() {}
    },
  );
  // jsdom keeps no SMIL clock.
  Object.assign(SVGSVGElement.prototype, { pauseAnimations: paused, unpauseAnimations() {}, setCurrentTime() {} });
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

describe('a moving picture that is never scrolled into view', () => {
  it('still comes together, so a page captured whole shows it complete', async () => {
    await act(async () =>
      root.render(
        <I18nProvider>
          <PriorityFlow backends={[{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }]} label="Order" />
        </I18nProvider>,
      ),
    );
    const svg = host.querySelector('svg')!;
    expect(svg.querySelectorAll('[data-part]').length).toBeGreaterThan(0);
    expect(svg.hasAttribute('data-held')).toBe(false);
    expect(paused).not.toHaveBeenCalled();
  });
});

// The web build carries no Node types, and Vitest hands a test every stylesheet empty.
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): { readFileSync(path: string, encoding: 'utf8'): string } } }).process.getBuiltinModule('node:fs');
const CSS = fs.readFileSync('src/index.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

describe('a picture drawn in a wide and a narrow arrangement', () => {
  it('only hides the one that does not fit, so a change of width never starts the picture over', async () => {
    await act(async () =>
      root.render(
        <I18nProvider>
          <Routes routes={routesOf({ rows: [], enabled: true, torrentInterface: '', interfaceUp: true, tasks: [] })} test={{ run: 0, verdicts: {} }} label="Out" onPick={() => {}} />
          <WaysIn ways={[{ id: 'paste', name: 'Paste', thing: 'clipboard', state: 'on' }]} label="In" onPick={() => {}} />
        </I18nProvider>,
      ),
    );
    for (const pic of host.querySelectorAll('.kl-pic')) {
      const classes = [...pic.querySelectorAll(':scope > svg')].map((svg) => svg.getAttribute('class')!.split(' '));
      expect(classes.map((c) => c.find((n) => /^kl-net-(wide|narrow)$/.test(n)))).toEqual(['kl-net-wide', 'kl-net-narrow']);
      for (const c of classes) expect(c.filter((n) => /(^|:)(hidden|block)$/.test(n))).toEqual([]);
      // A hidden arrangement lies over the shown one and must not take its clicks.
      for (const hit of pic.querySelectorAll('circle[pointer-events]')) expect(hit.getAttribute('pointer-events')).toBe('visibleFill');
    }
    const rules = [...CSS.matchAll(/([^{}]*\.kl-net-(?:wide|narrow)\b[^{}]*)\{([^}]*)\}/g)];
    expect(rules.length).toBeGreaterThan(0);
    for (const [, selector, body] of rules) expect(body, selector.trim()).not.toMatch(/display:\s*none/);
    const hidden = rules.filter(([, , body]) => /visibility:\s*hidden/.test(body)).map(([, selector]) => selector.trim());
    expect(hidden).toEqual(['.kl-net-wide', '.kl-net-36.kl-net-narrow', '.kl-net-38.kl-net-narrow', '.kl-net-42.kl-net-narrow']);
  });

  it('switches every picture drawn twice the same way, by the width its card crosses', () => {
    for (const file of ['AfterDownload', 'Pulse', 'Routes', 'TransferFlow', 'WaysIn']) {
      const source = fs.readFileSync(`src/components/pictures/${file}.tsx`, 'utf8');
      expect(source, file).not.toMatch(/@\[\d+rem\]:(hidden|block)/);
      expect(source, file).toMatch(/kl-net-wide kl-net-(36|38|42)/);
      expect(source, file).toMatch(/kl-net-narrow kl-net-(36|38|42)/);
    }
  });
});

// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it } from 'vitest';

import type { Delivery } from '../lib/eventtargets';
import { I18nProvider } from '../lib/i18n';
import { marksOf, RunLegend, RunStrip } from './RunStrip';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const at = '2026-03-01T12:00:00Z';
const delivered: Delivery = { at, outcome: 'delivered' };
const failed: Delivery = { at, outcome: 'failed' };
const waiting: Delivery = { at, outcome: 'waiting' };

let cleanup = () => {};
afterEach(() => cleanup());

function draw(node: ReactNode): HTMLElement {
  const host = document.createElement('div');
  document.body.append(host);
  const root = createRoot(host);
  act(() => root.render(<I18nProvider>{node}</I18nProvider>));
  cleanup = () => {
    act(() => root.unmount());
    host.remove();
  };
  return host;
}

const pills = (host: HTMLElement) =>
  [...host.querySelectorAll('[data-testid="run-strip"] > span')].map((el) => el.getAttribute('data-mark'));

it('puts the newest message on the right and pads the left with empty pills', () => {
  // The server lists the newest first.
  const host = draw(<RunStrip recent={[waiting, failed, delivered]} />);
  expect(pills(host)).toEqual(['none', 'none', 'none', 'none', 'none', 'none', 'none', 'ok', 'failed', 'warn']);
});

it('shows only the newest ten', () => {
  const recent = [failed, ...Array<Delivery>(11).fill(delivered)];
  const marks = marksOf(recent);
  expect(marks).toHaveLength(10);
  expect(marks[9]).toBe('failed');
  expect(marks.slice(0, 9).every((m) => m === 'ok')).toBe(true);
});

it('colours each outcome', () => {
  const host = draw(<RunStrip recent={[waiting, failed, delivered]} />);
  const strip = host.querySelector('[data-testid="run-strip"]')!;
  const classes = [...strip.children].slice(-3).map((el) => el.className);
  expect(classes[0]).toContain('bg-statusOkSolid');
  expect(classes[1]).toContain('bg-statusFailSolid');
  expect(classes[2]).toContain('bg-statusWarnSolid');
  expect(strip.children[0].className).toContain('var(--stone-text-muted)');
});

it('keeps its order in a right to left language', () => {
  const host = draw(<RunStrip recent={[delivered]} />);
  expect(host.querySelector('[data-testid="run-strip"]')!.className).toContain('[direction:ltr]');
});

it('counts the messages in its label', () => {
  const host = draw(<RunStrip recent={[failed, delivered, delivered, waiting]} />);
  expect(host.querySelector('[data-testid="run-strip"]')!.getAttribute('aria-label')).toBe(
    'the last ten messages, newest on the right: 2 delivered, 1 failed, 1 still on its way',
  );
});

it('says so when nothing was sent yet', () => {
  const host = draw(<RunStrip recent={[]} />);
  expect(pills(host)).toEqual(Array(10).fill('none'));
  expect(host.querySelector('[data-testid="run-strip"]')!.getAttribute('aria-label')).toBe(
    'the last ten messages, newest on the right: no messages yet',
  );
});

it('names every colour in the legend', () => {
  const host = draw(<RunLegend />);
  expect(host.textContent).toContain('delivered');
  expect(host.textContent).toContain('failed');
  expect(host.textContent).toContain('still on its way');
  expect(host.textContent).toContain('newest on the right');
});

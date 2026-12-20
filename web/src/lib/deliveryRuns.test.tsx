// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it } from 'vitest';
import { RunLegend } from '@glimstone/react/RunLegend';
import { RunStrip } from '@glimstone/react/RunStrip';

import type { Delivery } from './eventtargets';
import { deliveryMarks, useDeliveryRunsText } from './deliveryRuns';
import { I18nProvider } from './i18n';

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

function Strip({ recent }: { recent: Delivery[] }) {
  return <RunStrip runs={deliveryMarks(recent)} text={useDeliveryRunsText()} />;
}

function Legend() {
  return <RunLegend text={useDeliveryRunsText()} />;
}

const strip = (host: HTMLElement) => host.querySelector('[data-glim="RunStrip"]')!;
const pills = (host: HTMLElement) => [...strip(host).children].map((el) => el.getAttribute('data-mark'));

it('puts the newest message on the right and pads the left with empty pills', () => {
  // The server lists the newest first.
  const host = draw(<Strip recent={[waiting, failed, delivered]} />);
  expect(pills(host)).toEqual(['none', 'none', 'none', 'none', 'none', 'none', 'none', 'ok', 'fail', 'warn']);
});

it('shows only the newest ten', () => {
  const host = draw(<Strip recent={[failed, ...Array<Delivery>(11).fill(delivered)]} />);
  const marks = pills(host);
  expect(marks).toHaveLength(10);
  expect(marks[9]).toBe('fail');
  expect(marks.slice(0, 9).every((m) => m === 'ok')).toBe(true);
});

it('counts the messages in its label', () => {
  const host = draw(<Strip recent={[failed, delivered, delivered, waiting]} />);
  expect(strip(host).getAttribute('aria-label')).toBe(
    'the last ten messages, newest on the right: 2 delivered, 1 failed, 1 still on its way',
  );
});

it('says so when nothing was sent yet', () => {
  const host = draw(<Strip recent={[]} />);
  expect(pills(host)).toEqual(Array(10).fill('none'));
  expect(strip(host).getAttribute('aria-label')).toBe('the last ten messages, newest on the right: no messages yet');
});

it('names every colour in the legend', () => {
  const host = draw(<Legend />);
  expect(host.textContent).toContain('delivered');
  expect(host.textContent).toContain('failed');
  expect(host.textContent).toContain('still on its way');
  expect(host.textContent).toContain('newest on the right');
});

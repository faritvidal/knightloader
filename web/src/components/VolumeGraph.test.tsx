// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { oklabOf } from '../lib/contrast';
import { VolumeGraph, type VolumeSeries } from './VolumeGraph';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

const draw = (series: VolumeSeries[]) => act(() => root.render(<VolumeGraph labels={['Mon', 'Tue']} series={series} label="Volume" />));

// The two colours a band takes, one per theme, as light-dark() names them.
const bands = () => {
  const first = new Map<string, SVGRectElement>();
  for (const r of host.querySelectorAll<SVGRectElement>('rect[data-band]')) if (!first.has(r.dataset.band!)) first.set(r.dataset.band!, r);
  return [...first].map(([band, r]) => {
    const [, light, dark] = /light-dark\((#\w+), (#\w+)\)/.exec(r.style.getPropertyValue('--band'))!;
    return { band, light, dark };
  });
};
const apart = (a: string, b: string) => {
  const [x, y] = [oklabOf(a), oklabOf(b)];
  return Math.hypot(x[0] - y[0], x[1] - y[1], x[2] - y[2]);
};

describe('the volume graph', () => {
  it('draws each provider in its own brand colour', async () => {
    await draw([
      { id: 'rapidgator.net', label: 'rapidgator.net', colour: '#E5484D', values: [3, 4] },
      { id: 'ddownload.com', label: 'ddownload.com', colour: '#2F80ED', values: [1, 2] },
    ]);
    const [a, b] = bands();
    expect(a).toMatchObject({ band: 'rapidgator.net', light: '#E5484D', dark: '#E5484D' });
    expect(b.band).toBe('ddownload.com');
    expect(apart(a.dark, b.dark)).toBeGreaterThan(0.15);
  });

  it('gives a provider whose brand colour is near an earlier one a clearly different colour', async () => {
    await draw([
      { id: 'a.example', label: 'a', colour: '#2F80ED', values: [3, 4] },
      { id: 'b.example', label: 'b', colour: '#3B82F6', values: [1, 2] },
      { id: 'c.example', label: 'c', values: [1, 1] },
    ]);
    const colours = bands().map((b) => b.dark);
    for (const [i, x] of colours.entries()) for (const y of colours.slice(i + 1)) expect(apart(x, y)).toBeGreaterThan(0.1);
  });

  it('draws each segment as a square-cornered body with a lit half and no baseline under the bars', async () => {
    await draw([
      { id: 'a.example', label: 'a', colour: '#2F80ED', values: [3, 4] },
      { id: 'b.example', label: 'b', colour: '#E5484D', values: [1, 2] },
    ]);
    const shades = host.querySelectorAll('rect[data-band]');
    expect(shades).toHaveLength(4);
    for (const shade of shades) {
      expect(shade.nextElementSibling?.tagName).toBe('path');
      expect(shade.getAttribute('rx')).toBeNull();
    }
    expect(host.querySelector('svg line')).toBeNull();
  });
});

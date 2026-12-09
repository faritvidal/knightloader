// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { InstanceRow } from './InstanceCard';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let asked: string[];

beforeEach(() => {
  asked = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      asked.push(url);
      return new Response('[]', { headers: { 'Content-Type': 'application/json' } });
    }),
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

const show = (row: ReactNode) => act(async () => root.render(<I18nProvider>{row}</I18nProvider>));

it('does not poll the task list for the row of this instance', async () => {
  await show(<InstanceRow name="Cellar" base="/api" local />);
  expect(host.textContent).toContain('Connected');
  expect(asked.filter((url) => url.endsWith('/tasks'))).toEqual([]);
});

it('polls a peer to tell whether it answers', async () => {
  await show(<InstanceRow name="Attic" base="/api/instances/attic" />);
  expect(asked).toContain('/api/instances/attic/tasks');
  expect(host.textContent).toContain('Connected');
});

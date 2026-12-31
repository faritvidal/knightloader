// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Task } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { ListMenu } from './ListToolbar';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
const fetchMock = vi.fn(async (url: string, _init?: RequestInit) =>
  new Response(url.endsWith('/categories') ? '{"categories":[{"id":"films","name":"Films"}]}' : '[]', {
    headers: { 'Content-Type': 'application/json' },
  }),
);

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  fetchMock.mockClear();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const row = (id: string, extractDir?: string) =>
  ({ id, name: `${id}.rar`, status: 'collected', package: 'Films', extractDir }) as Task;

async function openMenu(tasks: Task[]) {
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <ListMenu
            anchor={{ x: 10, y: 10 }}
            onClose={() => {}}
            all={tasks}
            selected={new Set(tasks.map((x) => x.id))}
            base="/api"
            removal={{ remove: async () => {}, dialog: null }}
            queue={{ choices: [], stopMark: '', mark: async () => {} }}
          />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
}

const entries = () => [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')];
const labels = () => entries().map((x) => x.textContent?.trim());
const box = () => document.querySelector<HTMLInputElement>('input[aria-label="Extraction folder"]')!;

async function openWindow(tasks: Task[]) {
  await openMenu(tasks);
  await act(async () => entries().find((x) => x.textContent?.trim() === 'Set extraction folder')!.click());
}

async function type(value: string) {
  const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
  await act(async () => {
    set.call(box(), value);
    box().dispatchEvent(new Event('input', { bubbles: true }));
  });
}

async function save() {
  const button = [...document.querySelectorAll<HTMLElement>('[role="dialog"] button')].find(
    (x) => x.textContent?.trim() === 'Save',
  )!;
  await act(async () => button.click());
}

const sent = () => {
  const call = fetchMock.mock.calls.find(([url]) => url.endsWith('/tasks/options'));
  return call && JSON.parse(String(call[1]?.body));
};

describe('the extraction folder in the list menu', () => {
  it('stands right below the download folder', async () => {
    await openMenu([row('a')]);
    const at = labels().indexOf('Set download folder');
    expect(at).toBeGreaterThan(-1);
    expect(labels()[at + 1]).toBe('Set extraction folder');
  });

  it('opens on the folder the links have and sends the new one alone', async () => {
    await openWindow([row('a', '/media/old'), row('b', '/media/old')]);
    expect(box().value).toBe('/media/old');
    expect(document.activeElement).toBe(box());
    await type('/media/new');
    await save();
    expect(sent()).toEqual({ ids: ['a', 'b'], extractDir: '/media/new' });
  });

  it('hands the links back to the settings when emptied', async () => {
    await openWindow([row('a', '/media/old')]);
    await type('');
    await save();
    expect(sent()).toEqual({ ids: ['a'], extractDir: '' });
  });

  it('keeps the folders of links that differ until one is typed', async () => {
    await openWindow([row('a', '/media/one'), row('b', '/media/two')]);
    expect(box().value).toBe('');
    await save();
    expect(sent()).toBeUndefined();
  });
});

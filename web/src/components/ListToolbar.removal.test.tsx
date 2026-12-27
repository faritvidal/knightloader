// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { writeUIState } from '../lib/uistate';
import { useCleanup, useRemoval } from './ListToolbar';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
/** What the server says is still on disk of the downloads a removal takes. */
let weight: Response;

/** Two files on disk, one of them an archive that was unpacked. */
const TWO_FILES = { files: 2, bytes: 3 * 1024 ** 3, archives: 1, archiveBytes: 1024 ** 3 };
const NO_FILES = { files: 0, bytes: 0, archives: 0, archiveBytes: 0 };

const answer = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const fetchMock = vi.fn((url: string, init?: RequestInit) => {
  if (url.endsWith('/tasks/disk-weight')) return Promise.resolve(weight);
  if (url.includes('/cleanup/') && init?.method !== 'POST')
    return Promise.resolve(answer({ ids: ['t1', 't2'], count: 2, digest: 'seen' }));
  if (url.includes('/tasks/delete') || url.includes('/cleanup/'))
    return Promise.resolve(answer({ ids: ['t1'], count: 1, undo: 'token', undoMs: 30000 }));
  return Promise.resolve(answer({}));
});

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  weight = answer(TWO_FILES);
  fetchMock.mockClear();
  vi.stubGlobal('fetch', fetchMock);
  writeUIState('remove.erase', 'nothing');
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

function Removal({ ids, base, drawn }: { ids: string[]; base: string; drawn?: ReadonlySet<string> }) {
  const removal = useRemoval({ selected: new Set(ids), base, drawn, onDone: () => {} });
  return (
    <>
      <button type="button" data-remove onClick={() => void removal.remove(ids)} />
      <button type="button" data-files onClick={() => void removal.remove(ids, 'files')} />
      {removal.dialog}
    </>
  );
}

function Cleanup() {
  const cleanup = useCleanup();
  return (
    <>
      <button type="button" data-finished onClick={() => void cleanup.preview('finished')} />
      <button type="button" data-offline onClick={() => void cleanup.preview('offline')} />
      {cleanup.dialog}
    </>
  );
}

const show = (what: ReactNode) =>
  act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>{what}</ToastProvider>
      </I18nProvider>,
    ),
  );
const list = (more: { base?: string; drawn?: ReadonlySet<string> } = {}) =>
  show(<Removal ids={['t1', 't2']} base="/api" {...more} />);

const press = (what: string) => act(async () => host.querySelector<HTMLButtonElement>(`[data-${what}]`)!.click());
const key = (shiftKey = false) =>
  act(async () =>
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete', shiftKey, bubbles: true })),
  );
const dialog = () => document.body.querySelector('[role="dialog"]');
const button = (label: string) =>
  [...(dialog()?.querySelectorAll('button') ?? [])].find((b) => b.textContent === label);

const REMOVE = 'Remove';

/** The choice of what goes from disk, by its accessible name. */
const picker = () => dialog()?.querySelector<HTMLButtonElement>('button[aria-label^="What gets deleted"]') ?? null;

const pick = async (label: string) => {
  await act(async () => picker()!.click());
  const entry = [...document.body.querySelectorAll<HTMLElement>('[role^="menuitem"]')].find((e) => e.textContent === label);
  await act(async () => entry!.click());
};

/** Presses the window's Remove, twice where it asks once more. */
const confirmRemoval = async (times = 1) => {
  const b = button(REMOVE)!;
  for (let i = 0; i < times; i++) await act(async () => b.click());
};

/** The bodies sent to the routes that remove something. */
const removals = () =>
  fetchMock.mock.calls
    .filter(([url, init]) => init?.method === 'POST' && (url.includes('/tasks/delete') || url.includes('/cleanup/')))
    .map(([, init]) => JSON.parse(String(init?.body)));

describe('removing downloads', () => {
  it('asks with the number of files and their size while they are on disk', async () => {
    await list();
    await press('remove');
    expect(dialog()?.textContent).toContain('The files stay on disk (3 GB).');
    expect(picker()?.textContent).toBe('Only the link');
    expect(removals()).toHaveLength(0);
    const asked = fetchMock.mock.calls.find(([url]) => url.endsWith('/tasks/disk-weight'));
    expect(JSON.parse(String(asked?.[1]?.body))).toEqual({ ids: ['t1', 't2'] });
  });

  it('counts the downloads in its heading', async () => {
    await list();
    await press('remove');
    expect(dialog()?.querySelector('h2')?.textContent).toBe('Remove 2 downloads?');
  });

  it('shows what goes from disk in its picture', async () => {
    const picture = () => dialog()?.querySelector('.kl-window-stage svg')?.innerHTML;
    await list();
    await press('remove');
    const links = picture();
    await pick('Link and unpacked archives');
    const archives = picture();
    await pick('Link and all files');
    expect(new Set([links, archives, picture()]).size).toBe(3);
  });

  it('offers to stop asking only while nothing goes from disk', async () => {
    const mute = () => dialog()?.querySelector<HTMLElement>('[role="checkbox"], input[type="checkbox"]') ?? null;
    await list();
    await press('remove');
    await act(async () => mute()!.click());
    await pick('Link and unpacked archives');
    expect(mute()).toBeNull();
    await confirmRemoval(2);
    weight = answer(TWO_FILES);
    await press('remove');
    expect(dialog()).not.toBeNull();
  });

  it('takes them off the list at once, with an undo, when no file is left', async () => {
    weight = answer(NO_FILES);
    await list();
    await press('remove');
    expect(dialog()).toBeNull();
    expect(removals()).toEqual([{ ids: ['t1', 't2'], archives: false, files: false }]);
    expect(document.body.textContent).toContain('Undo');
  });

  it('keeps every file on one press while only the link goes', async () => {
    await list();
    await press('remove');
    await confirmRemoval();
    expect(dialog()).toBeNull();
    expect(removals()).toEqual([{ ids: ['t1', 't2'], archives: false, files: false }]);
  });

  it('deletes the unpacked archives on the second press', async () => {
    await list();
    await press('remove');
    await pick('Link and unpacked archives');
    expect(dialog()?.textContent).toContain('The archives are deleted (1 GB), what was unpacked stays.');
    const remove = button(REMOVE)!;
    await act(async () => remove.click());
    expect(removals()).toHaveLength(0);
    await act(async () => remove.click());
    expect(removals()).toEqual([{ ids: ['t1', 't2'], archives: true, files: false }]);
  });

  it('deletes all files on the second press', async () => {
    await list();
    await press('remove');
    await pick('Link and all files');
    expect(dialog()?.textContent).toContain('The files are deleted from disk (3 GB).');
    await confirmRemoval(2);
    expect(removals()).toEqual([{ ids: ['t1', 't2'], archives: false, files: true }]);
  });

  it('keeps the files, with an undo, when none of the archives was unpacked', async () => {
    weight = answer({ ...TWO_FILES, archives: 0, archiveBytes: 0 });
    await list();
    await press('remove');
    await pick('Link and unpacked archives');
    expect(dialog()?.textContent).toContain('No unpacked archive is on disk, so everything stays there.');
    await confirmRemoval();
    expect(removals()).toEqual([{ ids: ['t1', 't2'], archives: false, files: false }]);
  });

  it('offers the last choice again', async () => {
    await list();
    await press('remove');
    await pick('Link and unpacked archives');
    await confirmRemoval(2);
    weight = answer(TWO_FILES);
    await press('remove');
    expect(picker()?.textContent).toBe('Link and unpacked archives');
  });

  it('forgets a choice that was cancelled', async () => {
    await list();
    await press('remove');
    await pick('Link and all files');
    await act(async () => button('Cancel')!.click());
    weight = answer(TWO_FILES);
    await press('remove');
    expect(picker()?.textContent).toBe('Only the link');
  });

  it('asks on Delete too', async () => {
    await list();
    await key();
    expect(dialog()).not.toBeNull();
    expect(removals()).toHaveLength(0);
  });

  it('starts at all files on Shift+Delete and leaves the remembered choice alone', async () => {
    await list();
    await key(true);
    expect(picker()?.textContent).toBe('Link and all files');
    await confirmRemoval(2);
    weight = answer(TWO_FILES);
    await press('remove');
    expect(picker()?.textContent).toBe('Only the link');
  });

  it('leaves the selection alone on Delete while a window is open over the list', async () => {
    await list();
    await press('remove');
    await key();
    expect(removals()).toHaveLength(0);
  });

  it('removes nothing when the server cannot say what is on disk', async () => {
    weight = answer({ error: 'broken' }, 500);
    await list();
    await press('remove');
    expect(dialog()).toBeNull();
    expect(removals()).toHaveLength(0);
  });

  it('asks nothing on another instance, which keeps its files from this one', async () => {
    await list({ base: '/api/instances/nas' });
    await press('remove');
    expect(dialog()).toBeNull();
    expect(removals()).toEqual([{ ids: ['t1', 't2'], archives: false, files: false }]);
  });
});

describe('cleaning up', () => {
  it('asks about the files of finished downloads', async () => {
    await show(<Cleanup />);
    await press('finished');
    expect(dialog()?.textContent).toContain('The files stay on disk (3 GB).');
    await confirmRemoval();
    expect(removals()).toEqual([{ digest: 'seen', archives: false, files: false }]);
  });

  it('deletes the unpacked archives of finished downloads', async () => {
    await show(<Cleanup />);
    await press('finished');
    await pick('Link and unpacked archives');
    await confirmRemoval(2);
    expect(removals()).toEqual([{ digest: 'seen', archives: true, files: false }]);
  });

  it('takes finished downloads off at once, with an undo, when no file is left', async () => {
    weight = answer(NO_FILES);
    await show(<Cleanup />);
    await press('finished');
    expect(dialog()).toBeNull();
    expect(removals()).toEqual([{ digest: 'seen', archives: false, files: false }]);
    expect(document.body.textContent).toContain('Undo');
  });

  it('still says what any other clean-up takes when no file is left', async () => {
    weight = answer(NO_FILES);
    await show(<Cleanup />);
    await press('offline');
    expect(dialog()?.textContent).toContain('Remove 2 downloads?');
    expect(picker()).toBeNull();
    expect(removals()).toHaveLength(0);
  });
});

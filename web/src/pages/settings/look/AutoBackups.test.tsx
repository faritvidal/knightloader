// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { AutoBackupState, Settings } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { en } from '../../../lib/locales/en';
import { SettingsProvider, type SettingsDraft } from '../context';
import { AutoBackupsCard } from './AutoBackups';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let state: AutoBackupState;
let keyed: boolean;
let patch: ReturnType<typeof vi.fn>;

const json = (body: unknown) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  keyed = true;
  state = {
    dir: '/data/backups',
    defaultDir: '/data/backups',
    files: [{ name: 'knightloader-auto-20261001-030000.zip.sealed', bytes: 2048, createdAt: '2026-10-01T03:00:00Z' }],
    running: false,
    nextRunAt: null,
    last: null,
  };
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) => {
      const path = String(input);
      if (path === '/api/system/access') return Promise.resolve(json({ appKey: keyed, behindProxy: false }));
      return Promise.resolve(json(state));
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

async function open(cfg: Partial<Settings>) {
  patch = vi.fn();
  const draft = {
    cfg,
    saved: cfg,
    patch,
    dirty: false,
    fieldError: () => undefined,
    showRefusalsAt: () => () => {},
  } as unknown as SettingsDraft;
  const features = { features: { modules: [], pages: [] }, toggle: async () => {} };
  await act(async () =>
    root.render(
      <I18nProvider>
        <SettingsProvider draft={draft} features={features}>
          <AutoBackupsCard hue={0} />
        </SettingsProvider>
      </I18nProvider>,
    ),
  );
}

const card = () => host.querySelector('[data-glim="AutoBackupCard"]');
const rowOf = (label: string) =>
  [...host.querySelectorAll<HTMLElement>('.glim-field-row')].find((r) => r.textContent?.includes(label));
const downloads = () =>
  [...host.querySelectorAll('a')].filter((a) => a.textContent === en['settings.diagnostics.fileDownload']);

describe('the automatic backups card', () => {
  it("is GlimStone's card, which keeps only the latest backup and the files while the switch is off", async () => {
    await open({ backupAuto: false });
    expect(card()).not.toBeNull();
    expect(rowOf(en['settings.autoBackup.interval'])).toBeUndefined();
    expect(rowOf('Latest backup')).toBeDefined();
    expect(downloads()).toHaveLength(1);
  });

  it('asks for the days, the count and the folder, with no time of day, and says the app key locks the files', async () => {
    await open({ backupAuto: true, backupIntervalDays: 3, backupKeep: 5, backupDir: '' });
    expect(rowOf(en['settings.autoBackup.interval'])!.querySelector('input')!.value).toBe('3');
    expect(rowOf(en['settings.autoBackup.keep'])!.querySelector('input')!.value).toBe('5');
    expect(rowOf(en['settings.autoBackup.where'])!.querySelector('input')!.placeholder).toBe('/data/backups');
    expect(rowOf('Time of day')).toBeUndefined();
    expect(rowOf('Backup password')!.textContent).toContain('Locked by KnightLoader');
  });

  it('says the files are not locked on an install without an app key', async () => {
    keyed = false;
    await open({ backupAuto: true });
    expect(rowOf('Backup password')!.textContent).toContain(en['settings.autoBackup.unsealed']);
  });

  it('stores the switch and the days in the settings draft', async () => {
    await open({ backupAuto: true, backupIntervalDays: 1, backupKeep: 7, backupDir: '' });
    const days = rowOf(en['settings.autoBackup.interval'])!.querySelector('input')!;
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
      set.call(days, '4');
      days.dispatchEvent(new Event('input', { bubbles: true }));
    });
    expect(patch).toHaveBeenLastCalledWith({ backupIntervalDays: 4 });
    await act(async () => host.querySelector<HTMLElement>('[role="switch"]')!.click());
    expect(patch).toHaveBeenLastCalledWith({ backupAuto: false });
  });

  it('puts why the last run wrote nothing under the rows', async () => {
    state = { ...state, last: { at: '2026-10-02T03:00:00Z', error: 'disk full' } };
    await open({ backupAuto: true });
    expect(host.querySelector('.glim-backup-said')!.textContent).toContain('disk full');
  });
});

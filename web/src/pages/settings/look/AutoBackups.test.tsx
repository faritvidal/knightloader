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
const field = (label: string) => host.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
const guard = () => host.querySelector<HTMLElement>('.glim-backup-guard');
const downloads = () =>
  [...host.querySelectorAll('a')].filter((a) => a.textContent === en['settings.diagnostics.fileDownload']);

describe('the automatic backups card', () => {
  it("is GlimStone's card, which keeps only the status and the files while the switch is off", async () => {
    await open({ backupAuto: false, backupKeep: 7 });
    expect(card()).not.toBeNull();
    expect(field(en['settings.autoBackup.interval'])).toBeNull();
    expect(host.querySelector('.glim-backup-line')!.textContent).toMatch(/^Backed up /);
    expect(host.querySelectorAll('.glim-backup-slot[data-slot="kept"]')).toHaveLength(1);
    expect(downloads()).toHaveLength(1);
  });

  it('asks for the days, the count and the folder, with no time of day, and says the app key locks the files', async () => {
    await open({ backupAuto: true, backupIntervalDays: 3, backupKeep: 5, backupDir: '' });
    expect(field(en['settings.autoBackup.interval'])!.value).toBe('3');
    expect(field(en['settings.autoBackup.keep'])!.value).toBe('5');
    expect(field(en['settings.autoBackup.where'])!.placeholder).toBe('/data/backups');
    expect(host.querySelectorAll('.glim-backup-tile')).toHaveLength(2);
    expect(guard()!.classList.contains('glim-backup-guard--warn')).toBe(false);
    expect(guard()!.textContent).toContain('Locked by KnightLoader');
  });

  it('warns that the files are not locked on an install without an app key', async () => {
    keyed = false;
    await open({ backupAuto: true });
    expect(guard()!.classList.contains('glim-backup-guard--warn')).toBe(true);
    expect(guard()!.textContent).toContain(en['settings.autoBackup.unsealed']);
  });

  it('stores the switch and the days in the settings draft', async () => {
    await open({ backupAuto: true, backupIntervalDays: 1, backupKeep: 7, backupDir: '' });
    const days = field(en['settings.autoBackup.interval'])!;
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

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
let calls: { path: string; init?: RequestInit }[];
let patch: ReturnType<typeof vi.fn>;

const json = (body: unknown) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  calls = [];
  state = {
    dir: '/data/backups',
    defaultDir: '/data/backups',
    files: [{ name: 'knightloader-auto-20261001-030000-locked.age', bytes: 2048, createdAt: '2026-10-01T03:00:00Z' }],
    running: false,
    nextRunAt: null,
    last: null,
    locked: false,
  };
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input);
      calls.push({ path, init });
      if (path === '/api/system/backup-password') {
        state = { ...state, locked: JSON.parse(String(init?.body)).password !== '' };
      }
      if (path === '/api/system/backup') {
        return Promise.resolve(
          new Response('archive', { headers: { 'Content-Disposition': 'attachment; filename="knightloader-backup-locked.age"' } }),
        );
      }
      return Promise.resolve(json(state));
    }),
  );
  URL.createObjectURL = () => 'blob:backup';
  URL.revokeObjectURL = () => {};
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
          <AutoBackupsCard hue={0} onShutdown={() => {}} />
        </SettingsProvider>
      </I18nProvider>,
    ),
  );
}

const card = () => host.querySelector('[data-glim="AutoBackupCard"]');
const field = (label: string) => host.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
const guard = () => host.querySelector<HTMLElement>('.glim-backup-guard');
const button = (label: string) => [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === label);
const carry = () => host.querySelector<HTMLElement>('.glim-backup-carry [role="switch"]');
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

  it('asks for the days, the count, the folder and a backup password, with no time of day', async () => {
    await open({ backupAuto: true, backupIntervalDays: 3, backupKeep: 5, backupDir: '' });
    expect(field(en['settings.autoBackup.interval'])!.value).toBe('3');
    expect(field(en['settings.autoBackup.keep'])!.value).toBe('5');
    expect(field(en['settings.autoBackup.where'])!.placeholder).toBe('/data/backups');
    expect(host.querySelectorAll('.glim-backup-tile')).toHaveLength(2);
    expect(guard()!.querySelector('input[type="password"]')).not.toBeNull();
  });

  it('sets the backup password and shows only that one is set', async () => {
    await open({ backupAuto: true });
    const input = guard()!.querySelector<HTMLInputElement>('input[type="password"]')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, 'a-backup-password');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });
    const save = [...guard()!.querySelectorAll('button')].find((b) => !b.disabled && b.textContent?.trim())!;
    await act(async () => save.click());

    const sent = calls.find((c) => c.path === '/api/system/backup-password')!;
    expect(sent.init?.method).toBe('PUT');
    expect(JSON.parse(String(sent.init?.body))).toEqual({ password: 'a-backup-password' });
    expect(guard()!.querySelector('input[type="password"]')).toBeNull();
  });

  it('says when a backup went without the stored passwords', async () => {
    state = { ...state, locked: true, last: { at: '2026-10-02T03:00:00Z', file: 'x', secretsLeftOut: 'it does not open' } };
    await open({ backupAuto: true });
    expect(host.querySelector('.glim-backup-said')!.textContent).toContain('it does not open');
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

  it('switches whether the backups carry the stored passwords', async () => {
    state = { ...state, locked: true };
    await open({ backupAuto: true, backupCredentials: true });
    expect(carry()!.getAttribute('aria-checked')).toBe('true');
    await act(async () => carry()!.click());
    expect(patch).toHaveBeenLastCalledWith({ backupCredentials: false });
  });

  it('holds the credentials back until a backup password is set', async () => {
    await open({ backupAuto: true, backupCredentials: true });
    expect(carry()!.getAttribute('aria-checked')).toBe('false');
  });

  it('holds Download backup and Upload backup at its end', async () => {
    await open({ backupAuto: false });
    const more = host.querySelector('.glim-backup-more')!;
    expect(more.textContent).toContain(en['settings.system.backupButton']);
    expect(more.textContent).toContain(en['settings.system.restoreButton']);
  });

  it('downloads right away, locked with the backup password, once one is set', async () => {
    state = { ...state, locked: true };
    await open({ backupAuto: true });
    await act(async () => button(en['settings.system.backupButton'])!.click());
    const sent = calls.find((c) => c.path === '/api/system/backup')!;
    expect(JSON.parse(String(sent.init?.body))).toEqual({ password: '' });
    expect(host.ownerDocument.querySelector('[role="dialog"]')).toBeNull();
  });

  it('asks for a password of its own to download without a backup password', async () => {
    await open({ backupAuto: true });
    await act(async () => button(en['settings.system.backupButton'])!.click());
    expect(calls.find((c) => c.path === '/api/system/backup')).toBeUndefined();
    expect(host.ownerDocument.body.textContent).toContain(en['settings.system.backupPasswordHint']);
  });
});

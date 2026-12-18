// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { AutoBackupState, Settings } from '../../../lib/api';
import { fmtBytes } from '../../../lib/format';
import { I18nProvider } from '../../../lib/i18n';
import { en } from '../../../lib/locales/en';
import { SettingsProvider, type SettingsDraft } from '../context';
import { AutoBackupsCard } from './AutoBackups';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

vi.mock('../../../lib/toast', () => ({ useToast: () => ({ toast: () => {} }) }));

let root: Root;
let host: HTMLDivElement;
let state: AutoBackupState;
let failing: boolean;
let calls: { path: string; init?: RequestInit }[];
let patch: ReturnType<typeof vi.fn>;

const json = (body: unknown) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });

const file = (name: string, createdAt: string) => ({ name, bytes: 2048, createdAt });

beforeEach(() => {
  calls = [];
  failing = false;
  state = {
    dir: '/data/backups',
    defaultDir: '/data/backups',
    files: [file('knightloader-auto-20261001-030000-locked.age', '2026-10-01T03:00:00Z')],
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
      if (path === '/api/system/backups' && failing) return Promise.resolve(new Response('down', { status: 500 }));
      if (path === '/api/system/backup-password') {
        state = { ...state, locked: JSON.parse(String(init?.body)).password !== '' };
      }
      if (path === '/api/signin/v1/options')
        return Promise.resolve(json({ open: false, owner: true, minPassword: 12, signedIn: true, passkeys: false, services: [] }));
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

async function open(cfg: Partial<Settings>, saved: Partial<Settings> = cfg) {
  patch = vi.fn();
  const draft = {
    cfg,
    saved,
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

const tile = (label: string) => host.querySelector<HTMLElement>(`[data-glim-label="${label}"]`);
const button = (label: string) => [...host.querySelectorAll('button')].find((b) => b.textContent === label);
const band = () => host.querySelector<HTMLElement>('[data-testid="backup-protection"]')!;
const slots = () => [...host.querySelectorAll<HTMLAnchorElement>('a[download]')];

async function type(input: HTMLInputElement, value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

describe('the backup card', () => {
  it('keeps the status, the kept backups, the password band and the buttons while the switch is off', async () => {
    await open({ backupAuto: false, backupKeep: 7 });
    expect(host.textContent).toContain(en['settings.backupCard.off']);
    expect(host.textContent).toContain('1 of 7 kept');
    expect(tile(en['settings.backupCard.everyDays'])).toBeNull();
    expect(tile(en['settings.backupCard.folder'])).toBeNull();
    expect(band().textContent).toContain(en['settings.backupCard.open']);
    expect(button(en['settings.system.backupButton'])).toBeDefined();
    expect(button(en['settings.system.restoreButton'])).toBeDefined();
  });

  it('asks for the days, the time, the count and the folder', async () => {
    await open({ backupAuto: true, backupIntervalDays: 3, backupAt: '22:30', backupKeep: 5, backupDir: '' });
    expect(tile(en['settings.backupCard.everyDays'])!.querySelector('input')!.value).toBe('3');
    const at = tile(en['settings.backupCard.at'])!.querySelectorAll('[role="spinbutton"]');
    expect([...at].map((seg) => seg.textContent)).toEqual(['22', '30']);
    expect(tile(en['settings.backupCard.keep'])!.querySelector('input')!.value).toBe('5');
    expect(tile(en['settings.backupCard.folder'])!.querySelector('input')!.placeholder).toBe('/data/backups');
  });

  it('shows the days inside the interval field, which lines up with the count beside it', async () => {
    await open({ backupAuto: true, backupIntervalDays: 3, backupKeep: 5, backupDir: '' });
    const days = tile(en['settings.backupCard.everyDays'])!;
    const unit = days.querySelector('.glim-rate-unit')!;
    expect(unit.textContent).toBe(en['settings.backupCard.days']);
    expect(days.querySelector('input')!.getAttribute('aria-describedby')).toBe(unit.id);
    expect(days.querySelector('.glim-rate')!.className).toBe(tile(en['settings.backupCard.keep'])!.querySelector('.glim-rate')!.className);
  });

  it('puts the download and upload buttons last, under the password band', async () => {
    await open({ backupAuto: true });
    const download = button(en['settings.system.backupButton'])!;
    expect(band().compareDocumentPosition(download) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(host.textContent).not.toContain('Backup & transfer');
  });

  it('says when the next backup is due', async () => {
    const next = new Date();
    next.setDate(next.getDate() + 1);
    next.setHours(3, 0, 0, 0);
    state = { ...state, nextRunAt: next.toISOString() };
    await open({ backupAuto: true });
    expect(host.textContent).toMatch(/next tomorrow at 0?3:00/);
  });

  it('counts an unsaved time into the next backup', async () => {
    const newest = new Date();
    newest.setHours(1, 0, 0, 0);
    state = { ...state, files: [file('knightloader-auto-x.age', newest.toISOString())], nextRunAt: newest.toISOString() };
    const draft = { backupAuto: true, backupIntervalDays: 1, backupAt: '21:15' };
    await open(draft, { ...draft, backupAt: '03:00' });
    expect(host.textContent).toMatch(/next tomorrow at (21:15|0?9:15\sPM)/);
  });

  it('says a backup is being written while one runs', async () => {
    state = { ...state, running: true };
    await open({ backupAuto: true });
    expect(host.textContent).toContain(en['settings.backupCard.running']);
  });

  it('offers each kept backup for download behind its slot, oldest first', async () => {
    state = {
      ...state,
      files: [
        file('knightloader-auto-20261003-030000-locked.age', '2026-10-03T03:00:00Z'),
        file('knightloader-auto-20261002-030000-locked.age', '2026-10-02T03:00:00Z'),
        file('knightloader-auto-20261001-030000-locked.age', '2026-10-01T03:00:00Z'),
      ],
    };
    await open({ backupAuto: true, backupKeep: 7 });
    expect(slots().map((a) => a.getAttribute('href'))).toEqual([
      '/api/system/backups/knightloader-auto-20261001-030000-locked.age',
      '/api/system/backups/knightloader-auto-20261002-030000-locked.age',
      '/api/system/backups/knightloader-auto-20261003-030000-locked.age',
    ]);
    expect(slots()[0].getAttribute('aria-label')).toContain(fmtBytes(2048));
  });

  it('sets the backup password and then offers to remove it', async () => {
    await open({ backupAuto: true });
    await type(band().querySelector<HTMLInputElement>('input[type="password"]')!, 'a-backup-password');
    await act(async () => button(en['settings.backupCard.set'])!.click());

    const sent = calls.find((c) => c.path === '/api/system/backup-password')!;
    expect(sent.init?.method).toBe('PUT');
    expect(JSON.parse(String(sent.init?.body))).toEqual({ password: 'a-backup-password' });
    expect(band().textContent).toContain(en['settings.backupCard.sealed']);
    expect(band().querySelector('input[type="password"]')).toBeNull();
    expect(button(en['settings.backupCard.remove'])).toBeDefined();
  });

  it('removes the backup password only on a second press', async () => {
    state = { ...state, locked: true };
    await open({ backupAuto: true });
    await act(async () => button(en['settings.backupCard.remove'])!.click());
    expect(calls.some((c) => c.path === '/api/system/backup-password')).toBe(false);
    await act(async () => band().querySelector<HTMLElement>('[data-glim="ConfirmButton"] button')!.click());

    const sent = calls.find((c) => c.path === '/api/system/backup-password')!;
    expect(JSON.parse(String(sent.init?.body))).toEqual({ password: '' });
    expect(band().textContent).toContain(en['settings.backupCard.open']);
  });

  it('holds the sign-ins switch off until a backup password is set', async () => {
    await open({ backupAuto: true, backupCredentials: true });
    const carry = band().querySelector<HTMLElement>('[role="switch"]')!;
    expect(carry.getAttribute('aria-checked')).toBe('false');
    expect(band().textContent).toContain(en['settings.backupCard.credentialsWaiting']);
    await act(async () => carry.click());
    expect(patch).not.toHaveBeenCalled();
  });

  it('stores the sign-ins switch and says the sign-ins stay out', async () => {
    state = { ...state, locked: true };
    await open({ backupAuto: true, backupCredentials: false });
    const carry = band().querySelector<HTMLElement>('[role="switch"]')!;
    expect(carry.getAttribute('aria-checked')).toBe('false');
    expect(band().textContent).toContain(en['settings.backupCard.leftOut']);
    await act(async () => carry.click());
    expect(patch).toHaveBeenLastCalledWith({ backupCredentials: true });
  });

  it('says the sign-ins go in while the switch is on and a password is set', async () => {
    state = { ...state, locked: true };
    await open({ backupAuto: true, backupCredentials: true });
    expect(band().querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true');
    expect(band().textContent).toContain(en['settings.backupCard.carried']);
  });

  it('says when a backup went without the stored passwords', async () => {
    state = { ...state, locked: true, last: { at: '2026-10-02T03:00:00Z', file: 'x', secretsLeftOut: 'it does not open' } };
    await open({ backupAuto: true });
    expect(host.querySelector('.glim-backup-said')!.textContent).toContain('it does not open');
  });

  it('stores the switch and the days in the settings draft', async () => {
    await open({ backupAuto: true, backupIntervalDays: 1, backupKeep: 7, backupDir: '' });
    await type(tile(en['settings.backupCard.everyDays'])!.querySelector('input')!, '4');
    expect(patch).toHaveBeenLastCalledWith({ backupIntervalDays: 4 });
    await act(async () => host.querySelector<HTMLElement>('[role="switch"]')!.click());
    expect(patch).toHaveBeenLastCalledWith({ backupAuto: false });
  });

  it('puts why the last run wrote nothing under the status', async () => {
    state = { ...state, last: { at: '2026-10-02T03:00:00Z', error: 'disk full' } };
    await open({ backupAuto: true });
    expect(host.querySelector('.glim-backup-said')!.textContent).toContain('disk full');
  });

  it('keeps the download and upload buttons when the schedule cannot be read', async () => {
    failing = true;
    await open({ backupAuto: true });
    expect(host.textContent).toContain(en['settings.autoBackup.loadFailed']);
    expect(button(en['settings.system.backupButton'])).toBeDefined();
    expect(button(en['settings.system.restoreButton'])).toBeDefined();
  });
});

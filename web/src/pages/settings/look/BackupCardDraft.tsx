import { useState, type CSSProperties, type ReactNode } from 'react';
import { backupCount, backupPasswordRow, type AutoBackupCardText, type AutoBackupSettings } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import { Button } from '@glimstone/react/Button';
import { Card } from '@glimstone/react/Card';
import { ConfirmButton } from '@glimstone/react/ConfirmButton';
import { InfoBubble } from '@glimstone/react/InfoBubble';
import { PasswordField } from '@glimstone/react/PasswordField';
import { PathField } from '@glimstone/react/PathField';
import { TimePicker } from '@glimstone/react/TimePicker';
import { Toggle } from '@glimstone/react/Toggle';
import { useT } from '../../../lib/i18n';
import { timeAgo } from '../../../lib/versionCards';
import { UnitField } from './UnitField';

/** One backup in the folder, fetched through the slot that stands for it. */
export interface BackupCopy {
  href: string;
  /** What the slot is called for a screen reader and in its tooltip. */
  label: string;
}

const MAX_SLOTS = 30;

const inset: CSSProperties = {
  background: 'var(--stone-surface2)',
  borderRadius: 'var(--radius-nested)',
  padding: 'var(--space-8)',
};

const sub: CSSProperties = {
  margin: 0,
  fontSize: 'var(--text-subline)',
  color: 'var(--stone-text-sub)',
};

function Slots({ copies, keep, on }: { copies: BackupCopy[]; keep: number; on: boolean }) {
  const stored = copies.length;
  const slots = Math.min(keep, MAX_SLOTS);
  const filled = keep > MAX_SLOTS ? Math.round((stored / keep) * slots) : stored;
  const pill: CSSProperties = { width: 10, height: 22, borderRadius: 3 };
  // The oldest copy stands left and the newest right before the next free slot,
  // so a slot picks its copy from the newest-first list from the end.
  const copyAt = (i: number) => copies[stored - 1 - (filled > 1 ? Math.round((i * (stored - 1)) / (filled - 1)) : stored - 1)];
  return (
    <span className="flex" style={{ gap: 5 }}>
      {Array.from({ length: slots }, (_, i) => {
        if (i < filled) {
          const copy = copyAt(i);
          return (
            <a
              key={i}
              href={copy.href}
              download
              aria-label={copy.label}
              title={copy.label}
              style={{ ...pill, background: 'var(--accent)' }}
            />
          );
        }
        const look: CSSProperties =
          i === filled && on
            ? { outline: '2px dashed var(--accent)', outlineOffset: -2 }
            : { background: 'color-mix(in oklab, var(--stone-text) 14%, transparent)' };
        return <span key={i} aria-hidden style={{ ...pill, ...look }} />;
      })}
    </span>
  );
}

function Tile({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    // A well, so the field in it takes the next surface up and stays visible,
    // with label and field on one line so the tile is no taller than its field.
    <div
      style={{ ...inset, paddingBlock: 'var(--space-6)', gap: 'var(--space-4)' }}
      className="glim-well flex min-w-0 flex-wrap items-center justify-between"
      data-glim-label={label}
    >
      <span className="flex items-center gap-1.5" style={{ ...sub, color: 'var(--stone-text)' }}>
        {label}
        {hint && <InfoBubble tip={hint} />}
      </span>
      <div className="flex-none">{children}</div>
    </div>
  );
}

/**
 * backupCredentialsRow stands in for GlimStone's for an app that takes a
 * password: the switch counts only while one is set, and says why it is off
 * until then.
 */
function backupCredentialsRow(on: boolean, locked: boolean, waiting: string): { checked: boolean; refused?: string } {
  return locked ? { checked: on } : { checked: false, refused: waiting };
}

function Lock() {
  return (
    <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden style={{ color: 'var(--accent)', flexShrink: 0 }}>
      <path d="M7 10V7a5 5 0 0 1 10 0v3" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
      <rect x="4" y="10" width="16" height="12" rx="2.5" fill="currentColor" />
    </svg>
  );
}

/**
 * BackupCardDraft is the automatic backups card as a status head with a strip
 * of the kept copies, the schedule, the password band and the app's own
 * buttons at the foot. It stands in for GlimStone's card of the same name
 * until a release carries it.
 */
export function BackupCardDraft({
  value,
  onChange,
  locked,
  onPassword,
  credentials,
  onCredentials,
  latest,
  next,
  running,
  copies,
  text,
  hint,
  pickFolder,
  folderPlaceholder,
  folderError,
  failures,
  hueIndex,
  removeKey,
  saveKey,
  children,
}: {
  value: AutoBackupSettings;
  onChange: (next: AutoBackupSettings) => void;
  locked: boolean;
  onPassword: (password: string) => Promise<unknown>;
  /** Whether the copies take the stored sign-ins while a password is set. */
  credentials: boolean;
  onCredentials: (on: boolean) => void;
  latest: Date | null;
  /** When the server writes the next copy, or null while it has none planned. */
  next: Date | null;
  running: boolean;
  /** Newest first. */
  copies: BackupCopy[];
  text: AutoBackupCardText;
  hint: string;
  pickFolder: (current: string) => Promise<string | null>;
  folderPlaceholder?: string;
  folderError?: string;
  failures: string[];
  hueIndex: number;
  removeKey: string;
  saveKey: string;
  children: ReactNode;
}) {
  const { t, lang, locale } = useT();
  const [typed, setTyped] = useState('');
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<string>();
  const set = (part: Partial<AutoBackupSettings>) => onChange({ ...value, ...part });
  const row = backupPasswordRow(locked, typed, busy);
  const carry = backupCredentialsRow(credentials, locked, t('settings.backupCard.credentialsWaiting'));

  function lock(password: string) {
    setBusy(true);
    setRefused(undefined);
    onPassword(password)
      .then(
        () => setTyped(''),
        (e: unknown) => setRefused(e instanceof Error ? e.message : String(e)),
      )
      .finally(() => setBusy(false));
  }

  const now = new Date();
  const last = latest ? t('settings.backupCard.last', { when: timeAgo(latest, locale || lang, now) }) : t('settings.backupCard.none');
  let status = last;
  if (value.on && running) status = `${last} · ${t('settings.backupCard.running')}`;
  else if (value.on && next) status = `${last} · ${nextLine(next, now, t, locale || lang)}`;
  const kept = copies.slice(0, value.keep);
  let protection = t('settings.backupCard.openHint');
  if (locked) protection = carry.checked ? t('settings.backupCard.carried') : t('settings.backupCard.leftOut');

  return (
    <Card title={text.title} hint={hint} hueIndex={hueIndex}>
      <div className="flex flex-col" style={{ gap: 'var(--space-8)' }}>
        <div style={inset} className="flex flex-wrap items-center gap-x-6 gap-y-4">
          <Toggle checked={value.on} onChange={(on) => set({ on })} label={text.on} hideLabel />
          <div className="min-w-0 flex-1">
            <p
              style={{
                margin: 0,
                fontSize: '1.25rem',
                fontWeight: 600,
                color: 'var(--stone-text)',
              }}
            >
              {value.on ? t('settings.backupCard.on') : t('settings.backupCard.off')}
            </p>
            <p style={{ ...sub, marginTop: 'var(--space-3)' }}>{status}</p>
          </div>
          <div className="flex flex-col items-end" style={{ gap: 'var(--space-4)' }}>
            <Slots copies={kept} keep={value.keep} on={value.on} />
            <span style={sub}>{t('settings.backupCard.kept', { n: kept.length, of: value.keep })}</span>
          </div>
        </div>

        {failures.length > 0 && (
          <div className="flex flex-col" style={{ gap: 'var(--space-3)' }}>
            {failures.map((line) => (
              <p key={line} className="glim-backup-said" role="alert">
                {line}
              </p>
            ))}
          </div>
        )}

        {value.on && (
          <>
            <div
              className="grid"
              style={{
                gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
                gap: 'var(--space-6)',
              }}
            >
              <Tile label={t('settings.backupCard.everyDays')} hint={text.everyDaysHint}>
                <UnitField
                  label={text.everyDays}
                  unit={t('fieldUnit.days', { n: value.everyDays })}
                  min={1}
                  max={365}
                  value={value.everyDays}
                  onChange={(n) => backupCount(String(n), 365) !== null && set({ everyDays: n })}
                />
              </Tile>
              <Tile label={t('settings.backupCard.at')} hint={text.atHint}>
                <TimePicker
                  label={text.at}
                  value={value.at ?? null}
                  onChange={(at) => at && set({ at })}
                  text={text.timePicker}
                />
              </Tile>
              <Tile label={t('settings.backupCard.keep')} hint={text.keepHint}>
                <UnitField
                  label={text.keep}
                  min={1}
                  max={1000}
                  value={value.keep}
                  onChange={(n) => backupCount(String(n), 1000) !== null && set({ keep: n })}
                />
              </Tile>
            </div>

            <div className="flex items-center gap-x-6" data-glim-label={t('settings.backupCard.folder')}>
              <span className="flex items-center gap-1.5 text-body" style={{ minWidth: '7rem', color: 'var(--stone-text)' }}>
                {t('settings.backupCard.folder')}
                <InfoBubble tip={text.folderHint} />
              </span>
              <PathField
                className="min-w-0 flex-1"
                width="fill"
                label={text.folder}
                value={value.folder}
                onChange={(folder) => set({ folder })}
                pick={pickFolder}
                placeholder={folderPlaceholder}
                text={{ pick: text.pick }}
                error={folderError}
              />
            </div>
          </>
        )}

        <div
          data-testid="backup-protection"
          className="flex flex-wrap items-center gap-x-6 gap-y-4"
          style={{
            ...inset,
            background: 'color-mix(in oklab, var(--accent) 12%, var(--stone-surface2))',
          }}
        >
          <Lock />
          <div className="min-w-0 flex-[1_1_14rem]">
            <p style={{ margin: 0, fontWeight: 600, color: 'var(--stone-text)' }}>
              {locked ? t('settings.backupCard.sealed') : t('settings.backupCard.open')}
            </p>
            <p style={{ ...sub, marginTop: 'var(--space-2)' }}>
              {protection}
            </p>
          </div>
          <span className="flex items-center gap-x-3">
            <span style={{ ...sub, color: 'var(--stone-text)' }}>{t('settings.backupCard.credentials')}</span>
            <Toggle
              checked={carry.checked}
              refused={carry.refused}
              onChange={onCredentials}
              label={t('settings.backupCard.credentials')}
              hideLabel
            />
          </span>
          {locked ? (
            <ConfirmButton
              label={t('settings.backupCard.remove')}
              labelKey={removeKey}
              verb="remove"
              text={componentText(lang).confirmButton}
              disabled={!row.canRemove}
              onConfirm={() => lock('')}
            />
          ) : (
            <span className="glim-backup-password" style={{ flex: '0 1 auto' }}>
              <PasswordField
                value={typed}
                onChange={(e) => setTyped(e.currentTarget.value)}
                autoComplete="new-password"
                aria-label={text.password}
                text={text.passwordField}
                error={refused}
              />
              <Button
                label={t('settings.backupCard.set')}
                labelKey={saveKey}
                busy={busy}
                disabled={!row.canSave}
                onClick={() => lock(typed)}
              />
            </span>
          )}
        </div>

        <div>{children}</div>
      </div>
    </Card>
  );
}

function nextLine(next: Date, now: Date, t: ReturnType<typeof useT>['t'], locale: string): string {
  const day = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((day(next) - day(now)) / 86400000);
  const at = new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }).format(next);
  if (days <= 0) return t('settings.backupCard.today', { at });
  if (days === 1) return t('settings.backupCard.tomorrow', { at });
  const date = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' }).format(next);
  return t('settings.backupCard.later', { day: date, at });
}

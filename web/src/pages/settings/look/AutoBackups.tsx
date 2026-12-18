import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { AutoBackupSettings } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import { Card } from '@glimstone/react/Card';
import { autoBackupHref, fetchAutoBackups, setBackupPassword, type AutoBackupState, type Settings } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { fmtBytes, fmtDate } from '../../../lib/format';
import { useResource } from '../../../lib/useResource';
import { FolderPicker } from '../../../components/FolderPicker';
import { ErrorCard, LoadingCard } from '../../../components/ui';
import { useDraft, useFieldError } from '../context';
import { BackupCardDraft } from './BackupCardDraft';
import { SettingsTransfer } from './SettingsTransfer';

/**
 * AutoBackupsCard schedules the archive Download backup makes and holds the
 * buttons that download and upload one by hand. The schedule belongs to the
 * shared draft; the files, the last run and the password state come from the
 * server.
 */
export function AutoBackupsCard({ hue, onShutdown }: { hue: number; onShutdown: () => void }) {
  const { t, lang } = useT();
  const { cfg, saved, patch, dirty } = useDraft();
  const folderError = useFieldError('backupDir');
  const { data, failed, loading, reload, setData } = useResource<AutoBackupState>(fetchAutoBackups);
  const [picking, setPicking] = useState<((path: string | null) => void) | null>(null);

  // A save can switch the schedule on or move its folder, so the state is re-read then.
  const wasDirty = useRef(dirty);
  useEffect(() => {
    if (wasDirty.current && !dirty) reload();
    wasDirty.current = dirty;
  }, [dirty, reload]);

  // Polled while a run is going or due, so the new file shows without a reload.
  const due = !!data && (data.running || (data.nextRunAt !== null && Date.parse(data.nextRunAt) <= Date.now()));
  useEffect(() => {
    if (!due) return;
    const id = window.setInterval(() => {
      void fetchAutoBackups().then(setData, () => undefined);
    }, 15000);
    return () => window.clearInterval(id);
  }, [due, setData]);

  const transfer = <SettingsTransfer onShutdown={onShutdown} />;

  if (loading) return <LoadingCard label={t('common.loading')} />;
  if (failed || !data) {
    // The buttons do not need the schedule, so they stay when it cannot be read.
    return (
      <Card title={t('settings.autoBackup.title')} hint={t('settings.autoBackup.titleHint')} hueIndex={hue}>
        <div className="flex flex-col gap-4">
          <ErrorCard nested message={t('settings.autoBackup.loadFailed')} retry={reload} retryLabel={t('common.retry')} />
          {transfer}
        </div>
      </Card>
    );
  }

  const value: AutoBackupSettings = {
    on: cfg.backupAuto ?? false,
    everyDays: cfg.backupIntervalDays ?? 1,
    at: cfg.backupAt ?? '03:00',
    keep: cfg.backupKeep ?? 7,
    folder: cfg.backupDir ?? '',
  };
  function change(next: AutoBackupSettings) {
    const changed: Partial<Settings> = {};
    if (next.on !== value.on) changed.backupAuto = next.on;
    if (next.everyDays !== value.everyDays) changed.backupIntervalDays = next.everyDays;
    if (next.at !== value.at) changed.backupAt = next.at;
    if (next.keep !== value.keep) changed.backupKeep = next.keep;
    if (next.folder !== value.folder) changed.backupDir = next.folder;
    patch(changed);
  }

  // The hints say how this app's schedule counts and what a file holds.
  const text = {
    ...componentText(lang).autoBackupCard,
    title: t('settings.autoBackup.title'),
    everyDays: t('settings.autoBackup.interval'),
    everyDaysHint: t('settings.autoBackup.intervalHint'),
    atHint: t('settings.backupCard.atHint'),
    keep: t('settings.autoBackup.keep'),
    keepHint: t('settings.autoBackup.keepHint'),
    folder: t('settings.autoBackup.where'),
    folderHint: t('settings.autoBackup.whereHint'),
  };

  // The folder field is gone while the switch is off, so its refusal moves up with the others.
  const failures = [value.on ? undefined : folderError, lastFailure(data, t)].filter((line): line is string => !!line);
  const newest = data.files[0];
  const latest = newest ? new Date(newest.createdAt) : null;
  // The server's time takes a retry after a failed run into account, so it
  // stands until the schedule is edited. An unsaved edit is counted here.
  const asSaved =
    saved.backupAuto && (saved.backupIntervalDays ?? 1) === value.everyDays && (saved.backupAt ?? '03:00') === value.at;
  let next: Date | null = null;
  if (value.on && asSaved) next = data.nextRunAt ? new Date(data.nextRunAt) : null;
  else if (value.on) next = plannedRun(latest, value.everyDays, value.at ?? '03:00', new Date());

  return (
    <div data-new="auto-backups">
      <BackupCardDraft
        value={value}
        onChange={change}
        locked={data.locked}
        onPassword={(password) => setBackupPassword(password).then(setData)}
        credentials={cfg.backupCredentials ?? true}
        onCredentials={(on) => patch({ backupCredentials: on })}
        latest={latest}
        next={next}
        running={data.running}
        copies={data.files.map((f) => ({
          href: autoBackupHref(f.name),
          label: t('settings.backupCard.fetch', { when: fmtDate(f.createdAt), size: fmtBytes(f.bytes) }),
        }))}
        text={text}
        hint={t('settings.autoBackup.titleHint')}
        pickFolder={() => new Promise<string | null>((resolve) => setPicking(() => resolve))}
        folderPlaceholder={data.defaultDir}
        folderError={value.on ? folderError : undefined}
        failures={failures}
        hueIndex={hue}
        saveKey="settings.backupCard.set"
        removeKey="settings.backupCard.remove"
      >
        {transfer}
      </BackupCardDraft>
      {picking &&
        createPortal(
          <FolderPicker
            value={value.folder || data.defaultDir}
            title={t('settings.autoBackup.where')}
            missingHint={t('settings.autoBackup.missing')}
            onClose={() => {
              picking(null);
              setPicking(null);
            }}
            onPick={(path) => {
              picking(path);
              setPicking(null);
            }}
          />,
          document.body,
        )}
    </div>
  );
}

/** When the server runs a schedule: everyDays after the newest copy's day at the time set, or now once that has passed. */
function plannedRun(newest: Date | null, everyDays: number, at: string, now: Date): Date {
  if (!newest) return now;
  const [hour, minute] = at.split(':').map(Number);
  const next = new Date(newest.getFullYear(), newest.getMonth(), newest.getDate() + everyDays, hour, minute);
  return next < now ? now : next;
}

/** Why the last run wrote nothing, or nothing when it wrote its file. */
function lastFailure(state: AutoBackupState, t: ReturnType<typeof useT>['t']): string | undefined {
  const last = state.last;
  if (state.running || !last) return undefined;
  if (last.secretsLeftOut) return t('settings.autoBackup.secretsLeftOut', { when: fmtDate(last.at), error: last.secretsLeftOut });
  if (last.error) return t('settings.autoBackup.failed', { when: fmtDate(last.at), error: last.error });
  if (last.skipped) {
    return t('settings.autoBackup.lowSpace', {
      free: fmtBytes(last.freeBytes ?? 0),
      floor: fmtBytes(last.floorBytes ?? 0),
    });
  }
  return undefined;
}

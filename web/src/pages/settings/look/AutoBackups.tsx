import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { AutoBackupSettings } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import { AutoBackupCard } from '@glimstone/react/AutoBackupCard';
import { autoBackupHref, fetchAutoBackups, setBackupPassword, type AutoBackupState, type Settings } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { fmtBytes, fmtDate } from '../../../lib/format';
import { useResource } from '../../../lib/useResource';
import { FolderPicker } from '../../../components/FolderPicker';
import { ErrorCard, LoadingCard } from '../../../components/ui';
import { BackupButtons } from './BackupButtons';
import { useDraft, useFieldError } from '../context';

/**
 * AutoBackupsCard schedules the same archive Download backup makes, drawn by
 * GlimStone's automatic backups card, with Download backup and Upload backup
 * at its end. The schedule and whether the stored passwords go along belong
 * to the shared draft; the files, the last run and whether a backup password
 * is set are read from the server, which keeps the password. There is no time
 * of day, since a run follows the newest file. A restore that restarts the
 * server reports through `onShutdown`.
 */
export function AutoBackupsCard({ hue, onShutdown }: { hue: number; onShutdown: () => void }) {
  const { t, lang } = useT();
  const { cfg, patch, dirty } = useDraft();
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

  if (loading) return <LoadingCard label={t('common.loading')} />;
  if (failed || !data) {
    return <ErrorCard message={t('settings.autoBackup.loadFailed')} retry={reload} retryLabel={t('common.retry')} />;
  }

  const value: AutoBackupSettings = {
    on: cfg.backupAuto ?? false,
    everyDays: cfg.backupIntervalDays ?? 1,
    keep: cfg.backupKeep ?? 7,
    folder: cfg.backupDir ?? '',
  };
  function change(next: AutoBackupSettings) {
    const changed: Partial<Settings> = {};
    if (next.on !== value.on) changed.backupAuto = next.on;
    if (next.everyDays !== value.everyDays) changed.backupIntervalDays = next.everyDays;
    if (next.keep !== value.keep) changed.backupKeep = next.keep;
    if (next.folder !== value.folder) changed.backupDir = next.folder;
    patch(changed);
  }

  // The rows the settings search finds keep this app's words, and so do the
  // hints that say how its schedule counts and what a file holds.
  const words = componentText(lang).autoBackupCard;
  const text = {
    ...words,
    title: t('settings.autoBackup.title'),
    hint: t('settings.autoBackup.titleHint', {
      download: t('settings.system.backupButton'),
      upload: t('settings.system.restoreButton'),
      credentials: words.credentialsShort,
    }),
    everyDays: t('settings.autoBackup.interval'),
    everyDaysHint: t('settings.autoBackup.intervalHint'),
    keep: t('settings.autoBackup.keep'),
    keepHint: t('settings.autoBackup.keepHint'),
    folder: t('settings.autoBackup.where'),
    folderHint: t('settings.autoBackup.whereHint'),
  };

  const failures = [folderError, lastFailure(data, t)].filter((line): line is string => !!line);
  const newest = data.files[0];

  return (
    <div data-new="auto-backups">
      <AutoBackupCard
        value={value}
        onChange={change}
        locked={data.locked}
        onPassword={(password) => setBackupPassword(password).then(setData)}
        credentials={cfg.backupCredentials ?? true}
        onCredentials={(on) => patch({ backupCredentials: on })}
        latest={newest ? new Date(newest.createdAt) : null}
        stored={data.files.length}
        text={text}
        app="KnightLoader"
        lang={lang}
        pickFolder={() => new Promise<string | null>((resolve) => setPicking(() => resolve))}
        folderPlaceholder={data.defaultDir}
        failures={failures}
        hueIndex={hue}
      >
        {/* One item, so the slot's row does not squeeze the file list beside the buttons. */}
        <div className="flex w-full flex-col gap-3">
          {value.on && (data.running || data.nextRunAt) && (
            <p className="text-meta text-stone-textMuted">
              {data.running
                ? t('settings.autoBackup.running')
                : t('settings.autoBackup.next', { when: fmtDate(data.nextRunAt!) })}
            </p>
          )}
          {/* Kept while the switch is off, so the backups already written can still be fetched. */}
          {data.files.length > 0 && (
            <div className="flex flex-col gap-2">
              {data.files.map((f) => (
                <div key={f.name} className="flex flex-wrap items-center gap-3 text-sm">
                  <span className="min-w-0 break-all text-stone-textSub" dir="ltr">
                    {f.name}
                  </span>
                  <span className="glim-num text-stone-text">{fmtBytes(f.bytes)}</span>
                  <span className="flex-1" />
                  {/* An anchor for its download attribute, drawn as a badge. */}
                  <a
                    href={autoBackupHref(f.name)}
                    download
                    className="inline-flex h-[var(--btn-h)] shrink-0 items-center rounded-[var(--radius-pill)] bg-stone-surface2
                      px-2.5 text-xs font-medium text-stone-textSub transition-colors hover:bg-hover hover:text-stone-text"
                  >
                    {t('settings.diagnostics.fileDownload')}
                  </a>
                </div>
              ))}
            </div>
          )}
          <BackupButtons locked={data.locked} onShutdown={onShutdown} />
        </div>
      </AutoBackupCard>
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

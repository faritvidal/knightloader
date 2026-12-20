import { useMemo } from 'react';
import type { RunDayCount, RunEntry, RunPart, RunsText } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import { RunDays } from '@glimstone/react/RunDays';
import { RunsBand } from '@glimstone/react/RunsBand';
import type { HistoryEntry, Task, VolumeCurve } from '../lib/api';
import { fmtTotal } from '../lib/format';
import { dayKey, failedAt, fromDayKey, historyDays, type HistoryItem } from '../lib/historyDays';
import { useT } from '../lib/i18n';
import { failedForGood } from '../lib/needs';
import { explainFailure } from '../lib/taskError';
import { failureFallback } from './columns';
import { Card, EmptyState, SectionTitle } from './ui';

/** How many finished downloads the overview reads, newest first. */
export const HISTORY_LIMIT = 500;

/** How far back the band over the days counts. */
export const HISTORY_WINDOW_DAYS = 30;

/** How many days the card lists. */
const DAYS_SHOWN = 7;

const DAY_MS = 86_400_000;

type Translate = ReturnType<typeof useT>['t'];

const daysAgo = (day: Date, now: Date) => Math.round((fromDayKey(dayKey(now)).getTime() - fromDayKey(dayKey(day)).getTime()) / DAY_MS);

const clock = (at: Date, locale: string) => new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }).format(at);

/**
 * OverviewHistory is the overview's card of finished downloads as GlimStone's
 * runs: the band over the month, then a list per day under the day's name. A
 * download that failed or has something to say about its archive or checksum
 * stands on its own line, and the plain ones of a busy day fold into one line
 * that opens on a click.
 */
export function OverviewHistory({
  entries,
  volume,
  tasks,
  hue,
}: {
  entries: HistoryEntry[] | null;
  volume: VolumeCurve | null;
  tasks: Task[];
  hue: number;
}) {
  const { t } = useT();
  const text = useHistoryText();
  const failed = useMemo(() => tasks.filter((x) => failedForGood(x, Date.now())), [tasks]);
  const runs = useMemo(() => {
    if (!entries) return [];
    const all = historyDays(entries, failed);
    // A full page may have cut its oldest day short, so that day stays out.
    const days = (entries.length >= HISTORY_LIMIT ? all.slice(0, -1) : all).slice(0, DAYS_SHOWN);
    return days.flatMap((d) => d.items.map((item) => runOf(d.key, item, t)));
  }, [entries, failed, t]);

  return (
    <Card hue={hue} className="flex flex-col gap-3">
      <SectionTitle>{t('overview.history.title')}</SectionTitle>
      {entries &&
        (runs.length === 0 ? (
          <EmptyState art="downloads" nested title={t('overview.noDownloads')} />
        ) : (
          <>
            {volume && <RunsBand days={bandDays(volume, failed, new Date())} latest={entries[0]?.finishedAt} text={text} />}
            <RunDays runs={runs} withToday text={text} />
          </>
        ))}
    </Card>
  );
}

/** One package or file on its day as a run: how it went, what there is to say, and its size where a run says how long it took. */
function runOf(day: string, item: HistoryItem, t: Translate): RunEntry {
  const run: RunEntry = { id: `${day}:${item.key}`, name: item.name, started: new Date(item.at).toISOString(), state: 'ok' };
  if (item.failed) {
    run.state = 'fail';
    run.failure = explainFailure(t, item.failed, failureFallback(item.failed, t))?.line ?? t('status.error');
    return run;
  }
  if (item.note === 'checksum' || item.note === 'unpackFailed') {
    run.state = 'fail';
    run.failure = t(item.note === 'checksum' ? 'task.checksumFail' : 'archive.failed');
  } else {
    const parts: RunPart[] = item.files > 1 ? [{ text: t('overview.history.files', { n: item.files }) }] : [];
    if (item.note === 'password') {
      run.state = 'warn';
      parts.push({ text: t('archive.needsPassword'), warn: true });
    }
    if (item.note === 'unpacked') parts.push({ text: t('overview.history.unpacked') });
    if (parts.length > 0) run.parts = parts;
  }
  if (item.size > 0) run.took = fmtTotal(item.size);
  return run;
}

/**
 * The days of the band, oldest first up to today. The curve's buckets are
 * days, newest last, and the failed downloads count into the day they failed.
 */
function bandDays(volume: VolumeCurve, failed: Task[], now: Date): RunDayCount[] {
  const failures = new Map<string, number>();
  for (const task of failed) {
    const at = failedAt(task);
    if (at === null) continue;
    const key = dayKey(new Date(at));
    failures.set(key, (failures.get(key) ?? 0) + 1);
  }
  return Array.from({ length: HISTORY_WINDOW_DAYS }, (_, i) => {
    const back = HISTORY_WINDOW_DAYS - 1 - i;
    const day = dayKey(new Date(now.getFullYear(), now.getMonth(), now.getDate() - back));
    const bucket = volume.buckets[volume.buckets.length - 1 - back];
    const fails = failures.get(day) ?? 0;
    return { day, runs: (bucket?.count ?? 0) + fails, failed: fails };
  });
}

/** GlimStone's runs in this app's words for a download. */
function useHistoryText(): RunsText {
  const { t, lang, locale } = useT();
  return useMemo(() => {
    const base = componentText(lang).runs;
    const short = (d: Date) => new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' }).format(d);
    return {
      ...base,
      window: (n, days) => t('overview.history.window', { n, days }),
      failedOf: (n) => t('overview.history.failed', { n }),
      last: (at, now) => lastFinish(at, now, locale, t),
      ran: t('status.done'),
      failed: t('overview.tile.failed'),
      today: t('overview.history.today'),
      short,
      column: (d, n, today) => `${today ? t('overview.history.today') : short(d)}, ${t('overview.history.count', { n })}`,
      day: (d, now) => dayHead(d, now, locale, t),
      runs: (n) => t('overview.history.count', { n }),
      nothingToday: t('overview.history.nothingToday'),
      clock: (at) => clock(at, locale),
      unchanged: t('status.done'),
      moreQuiet: (n) => t('overview.history.moreQuiet', { n }),
      allQuiet: (n) => t('overview.history.allQuiet', { n }),
      show: t('common.show'),
      hide: t('common.hide'),
    };
  }, [t, lang, locale]);
}

function lastFinish(at: Date, now: Date, locale: string, t: Translate): string {
  const ago = daysAgo(at, now);
  const day =
    ago <= 1
      ? new Intl.RelativeTimeFormat(locale, { numeric: 'auto' }).format(-ago, 'day')
      : ago < 7
        ? new Intl.DateTimeFormat(locale, { weekday: 'long' }).format(at)
        : new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'long' }).format(at);
  return t('overview.history.last', { day, time: clock(at, locale) });
}

function dayHead(day: Date, now: Date, locale: string, t: Translate): { name: string; date: string } {
  const ago = daysAgo(day, now);
  const weekday = new Intl.DateTimeFormat(locale, { weekday: 'long' }).format(day);
  const name =
    ago === 0
      ? t('overview.history.today')
      : ago === 1
        ? t('overview.history.yesterday')
        : weekday.charAt(0).toLocaleUpperCase(locale) + weekday.slice(1);
  const date = new Intl.DateTimeFormat(locale, {
    ...(ago <= 1 ? { weekday: 'long' as const } : {}),
    day: 'numeric',
    month: 'long',
    ...(day.getFullYear() !== now.getFullYear() ? { year: 'numeric' as const } : {}),
  }).format(day);
  return { name, date };
}

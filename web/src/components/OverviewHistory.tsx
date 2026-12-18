import { useMemo, useState } from 'react';
import type { HistoryEntry, Task, VolumeCurve } from '../lib/api';
import { fmtTotal } from '../lib/format';
import { dayKey, failedAt, fromDayKey, historyDays, type HistoryDay, type HistoryItem, type HistoryNote } from '../lib/historyDays';
import { useT } from '../lib/i18n';
import { IconExpand } from '../lib/icons';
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

const DOT: Record<HistoryNote, string> = {
  failed: 'bg-statusFailSolid',
  checksum: 'bg-statusFailSolid',
  unpackFailed: 'bg-statusFailSolid',
  password: 'bg-statusWarnSolid',
  unpacked: 'bg-statusOkSolid',
  plain: 'bg-statusOkSolid',
};

/**
 * OverviewHistory is the overview's card of finished downloads, a list per day
 * under the day's name. A download that failed or has something to say about
 * its archive or checksum stands on its own line, and the plain ones of a day
 * fold into one line that opens on a click.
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
  const failed = useMemo(() => tasks.filter((x) => failedForGood(x, Date.now())), [tasks]);
  const days = useMemo(() => {
    if (!entries) return [];
    const all = historyDays(entries, failed);
    // A full page may have cut its oldest day short, so that day stays out.
    return (entries.length >= HISTORY_LIMIT ? all.slice(0, -1) : all).slice(0, DAYS_SHOWN);
  }, [entries, failed]);

  return (
    <Card hue={hue} className="flex flex-col gap-3">
      <SectionTitle>{t('overview.history.title')}</SectionTitle>
      {entries &&
        (days.length === 0 ? (
          <EmptyState art="downloads" nested title={t('overview.noDownloads')} />
        ) : (
          <>
            {volume && <HistoryBand volume={volume} failed={failed} latest={entries[0]?.finishedAt} />}
            <HistoryDays days={days} />
          </>
        ))}
    </Card>
  );
}

/** The month at a glance: how many downloads there were, how much they came to, how many of them failed and when the last one finished. */
function HistoryBand({ volume, failed, latest }: { volume: VolumeCurve; failed: Task[]; latest?: string }) {
  const { t, locale } = useT();
  const bytes = volume.buckets.reduce((sum, b) => sum + b.bytes, 0);
  const since = Date.now() - HISTORY_WINDOW_DAYS * DAY_MS;
  const failures = failed.filter((x) => (failedAt(x) ?? 0) >= since).length;
  const count = volume.buckets.reduce((sum, b) => sum + b.count, 0) + failures;
  const sub = [
    bytes > 0 && t('overview.history.loaded', { size: fmtTotal(bytes) }),
    failures > 0 && t('overview.history.failed', { n: failures }),
    latest && lastFinish(new Date(latest), locale, t),
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <div data-testid="history-band" className="flex flex-col gap-0.5 rounded-card bg-stone-surface2 p-5">
      <span className="text-body font-semibold text-stone-text">
        {t('overview.history.window', { n: count, days: HISTORY_WINDOW_DAYS })}
      </span>
      {sub && <span className="text-subline text-stone-textSub">{sub}</span>}
    </div>
  );
}

function lastFinish(at: Date, locale: string, t: Translate): string {
  const ago = daysAgo(at, new Date());
  const day =
    ago <= 1
      ? new Intl.RelativeTimeFormat(locale, { numeric: 'auto' }).format(-ago, 'day')
      : ago < 7
        ? new Intl.DateTimeFormat(locale, { weekday: 'long' }).format(at)
        : new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'long' }).format(at);
  return t('overview.history.last', { day, time: clock(at, locale) });
}

/** The days, newest first, with today standing at the top even before anything finished. */
function HistoryDays({ days }: { days: HistoryDay[] }) {
  const { t } = useT();
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  const now = new Date();
  const toggle = (key: string) =>
    setOpened((was) => {
      const next = new Set(was);
      if (!next.delete(key)) next.add(key);
      return next;
    });

  return (
    <div data-testid="history-days" className="@container flex flex-col gap-5">
      {days[0].key !== dayKey(now) && (
        <section className="flex flex-col gap-2">
          <DayHead day={now} now={now} />
          <div className="flex min-h-11 items-center gap-3 rounded-card bg-stone-surface2 px-4 text-subline text-stone-textSub">
            <span aria-hidden className="h-[7px] w-[7px] shrink-0 rounded-full border border-stone-textMuted" />
            {t('overview.history.nothingToday')}
          </div>
        </section>
      )}
      {days.map(({ key, files, items }) => {
        const told = items.filter((item) => item.note !== 'plain');
        const plain = items.filter((item) => item.note === 'plain');
        const quiet = plain.reduce((sum, item) => sum + item.files, 0);
        const open = opened.has(key);
        return (
          <section key={key} data-day={key} className="flex flex-col gap-2">
            <DayHead day={fromDayKey(key)} now={now} total={t('overview.history.count', { n: files })} />
            <ul className="divide-y divide-stone-border overflow-hidden rounded-card bg-stone-surface2">
              {told.map((item) => (
                <DayLine key={item.key} item={item} />
              ))}
              {plain.length > 0 && (
                <li>
                  <button
                    type="button"
                    aria-expanded={open}
                    onClick={() => toggle(key)}
                    className="flex min-h-11 w-full items-center gap-3 px-4 text-start text-subline text-stone-textSub hover:bg-hover"
                  >
                    <span aria-hidden className="h-[7px] w-[7px] shrink-0 rounded-full border border-statusOkSolid" />
                    <span className="min-w-0 flex-1">
                      {t(told.length === 0 ? 'overview.history.allQuiet' : 'overview.history.moreQuiet', { n: quiet })}
                    </span>
                    <span className="flex shrink-0 items-center gap-1 text-stone-text">
                      {t(open ? 'common.hide' : 'common.show')}
                      <IconExpand aria-hidden className={`h-3 w-3 transition-transform${open ? ' rotate-180' : ''}`} />
                    </span>
                  </button>
                </li>
              )}
              {open && plain.map((item) => <DayLine key={item.key} item={item} />)}
            </ul>
          </section>
        );
      })}
    </div>
  );
}

function DayHead({ day, now, total }: { day: Date; now: Date; total?: string }) {
  const { t, locale } = useT();
  const ago = daysAgo(day, now);
  const near = ago <= 1;
  const weekday = new Intl.DateTimeFormat(locale, { weekday: 'long' }).format(day);
  const name =
    ago === 0
      ? t('overview.history.today')
      : ago === 1
        ? t('overview.history.yesterday')
        : weekday.charAt(0).toLocaleUpperCase(locale) + weekday.slice(1);
  const date = new Intl.DateTimeFormat(locale, {
    ...(near ? { weekday: 'long' as const } : {}),
    day: 'numeric',
    month: 'long',
    ...(day.getFullYear() !== now.getFullYear() ? { year: 'numeric' as const } : {}),
  }).format(day);
  return (
    <h3 className="flex items-baseline gap-2 px-1">
      <span className="text-body font-semibold text-stone-text">{name}</span>
      <span className="text-subline text-stone-textSub">{date}</span>
      {total && <span className="glim-num ms-auto text-subline text-stone-textSub">{total}</span>}
    </h3>
  );
}

/** One package or file on its day: a dot for how it went, its name, what there is to say, its size and when. A failure has no size, so its reason takes that room. */
function DayLine({ item }: { item: HistoryItem }) {
  const { locale } = useT();
  const failed = item.note === 'failed';
  return (
    <li
      data-note={item.note}
      className="flex min-h-11 flex-wrap items-center gap-x-4 gap-y-0.5 px-4 py-2 @xl:grid @xl:grid-cols-[auto_minmax(6rem,16rem)_minmax(0,1fr)_5rem_4rem]"
    >
      <span aria-hidden className={`h-[7px] w-[7px] shrink-0 rounded-full ${DOT[item.note]}`} />
      <span dir="auto" className="min-w-0 flex-1 truncate text-body font-semibold text-stone-text">
        {item.name}
      </span>
      <span
        className={`min-w-0 text-subline @max-xl:order-last @max-xl:basis-full @max-xl:ps-[calc(7px+1rem)]${failed ? ' @xl:col-span-2' : ''}`}
      >
        <ItemSummary item={item} />
      </span>
      {!failed && (
        <span className="glim-num shrink-0 whitespace-nowrap text-end text-subline text-stone-textSub">
          {item.size > 0 ? fmtTotal(item.size) : ''}
        </span>
      )}
      <span className="glim-num shrink-0 whitespace-nowrap text-end text-subline font-medium text-stone-text">
        {clock(new Date(item.at), locale)}
      </span>
    </li>
  );
}

/** How many files a line holds and what went wrong or was done with them. */
function ItemSummary({ item }: { item: HistoryItem }) {
  const { t } = useT();
  if (item.failed) {
    const why = explainFailure(t, item.failed, failureFallback(item.failed, t))?.line ?? t('status.error');
    return <span className="text-statusFail [overflow-wrap:anywhere]">{why}</span>;
  }
  const said: Record<Exclude<HistoryNote, 'failed' | 'plain'>, { text: string; ink: string }> = {
    checksum: { text: t('task.checksumFail'), ink: 'font-semibold text-statusFail' },
    unpackFailed: { text: t('archive.failed'), ink: 'font-semibold text-statusFail' },
    password: { text: t('archive.needsPassword'), ink: 'font-semibold text-statusWarn' },
    unpacked: { text: t('overview.history.unpacked'), ink: '' },
  };
  const note = item.note === 'plain' || item.note === 'failed' ? null : said[item.note];
  return (
    <span className="text-stone-textSub">
      {t('overview.history.files', { n: item.files })}
      {note && (
        <>
          <span aria-hidden> · </span>
          <span className={note.ink}>{note.text}</span>
        </>
      )}
    </span>
  );
}

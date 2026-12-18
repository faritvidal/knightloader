import type { Delivery } from '../lib/eventtargets';
import { useT } from '../lib/i18n';

/** How many messages a strip shows, as many as the server keeps. */
const SHOWN = 10;

type Mark = 'ok' | 'failed' | 'warn' | 'none';

const FILL: Record<Mark, string> = {
  ok: 'bg-statusOkSolid',
  failed: 'bg-statusFailSolid',
  warn: 'bg-statusWarnSolid',
  none: 'bg-[color-mix(in_srgb,var(--stone-text-muted)_16%,transparent)]',
};

const MARK: Record<Delivery['outcome'], Exclude<Mark, 'none'>> = {
  delivered: 'ok',
  failed: 'failed',
  waiting: 'warn',
};

const WORD = {
  ok: 'settings.eventTargets.strip.delivered',
  failed: 'settings.eventTargets.strip.failed',
  warn: 'settings.eventTargets.strip.waiting',
} as const;

const COUNT = {
  ok: 'settings.eventTargets.strip.count.delivered',
  failed: 'settings.eventTargets.strip.count.failed',
  warn: 'settings.eventTargets.strip.count.waiting',
} as const;

/** The last ten marks, oldest first, padded with empty ones in front. */
export function marksOf(recent: readonly Delivery[]): Mark[] {
  const marks = recent.slice(0, SHOWN).map((d) => MARK[d.outcome]).reverse();
  return [...Array<Mark>(SHOWN - marks.length).fill('none'), ...marks];
}

/** One pill per message, newest on the right in every language, as the legend says. */
export function RunStrip({ recent }: { recent: readonly Delivery[] }) {
  const { t } = useT();
  const marks = marksOf(recent);
  const counted = (['ok', 'failed', 'warn'] as const)
    .map((m) => [m, marks.filter((x) => x === m).length] as const)
    .filter(([, n]) => n > 0)
    .map(([m, n]) => t(COUNT[m], { n }));
  return (
    <span
      role="img"
      aria-label={`${t('settings.eventTargets.strip.order')}: ${counted.join(', ') || t('settings.eventTargets.strip.none')}`}
      data-testid="run-strip"
      className="flex shrink-0 items-center gap-0.5 [direction:ltr]"
    >
      {marks.map((m, i) => (
        <span key={i} data-mark={m} className={`h-[1.125rem] w-1.5 rounded-[2px] ${FILL[m]}`} />
      ))}
    </span>
  );
}

/** What the strip's colours mean. */
export function RunLegend() {
  const { t } = useT();
  return (
    <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-meta text-stone-textSub">
      {(['ok', 'failed', 'warn'] as const).map((m) => (
        <span key={m} className="flex items-center gap-1.5">
          <span aria-hidden="true" className={`h-3 w-1.5 rounded-[2px] ${FILL[m]}`} />
          {t(WORD[m])}
        </span>
      ))}
      <span className="ms-auto">{t('settings.eventTargets.strip.order')}</span>
    </div>
  );
}

// What the accounts page's rows share to draw a connected service as a
// ConnectionRow: the service's mark, where it leads as the status line, what
// is left of its allowance as a bar under it, and the switch that every stored
// account has beside Test, Edit and Remove.
import { useState, type ComponentProps, type ReactNode } from 'react';
import type { TileMark } from '../lib/catalogs/catalog';
import { GB, fmtBytes, fmtClock, fmtDate, fmtDateFull, fmtGB, fmtTotal } from '../lib/format';
import { useT } from '../lib/i18n';
import { IconPower } from '../lib/icons';
import { ConnectionRow, type ConnectionAction } from './ConnectionRow';
import { HosterIcon, hostPaint, type Paint } from './HosterIcon';
import { ownLogo } from './OwnLogos';
import { SloshPops } from './ProgressBar';
import { useTooltip } from './ui';

type Translate = ReturnType<typeof useT>['t'];

/**
 * AccountTraffic is an allowance in one of the three shapes services report:
 * unlimited, bytes, or a percentage. A 0 is never read as "unknown" (see
 * app.TrafficState.PercentKnown).
 */
export interface AccountTraffic {
  unlimited?: boolean;
  /** Bytes, when the service quotes bytes. limit 0 means it does not. */
  used?: number;
  limit?: number;
  /** A percentage of an allowance the service does not express in bytes. */
  usedPercent?: number;
  percentKnown?: boolean;
  /** Bytes still available when the service names no total. */
  left?: number;
  /** The service stated `left`, including zero. */
  leftKnown?: boolean;
  /** RFC3339, when the allowance comes back. */
  resetsAt?: string;
}

/**
 * ServiceConnection is a ConnectionRow for a service known by its host: the
 * catalog's mark where GlimStone has one and KnightLoader's own picture does
 * not stand in for it, else the logo HosterIcon finds for the host, lit in the
 * colours read from it, or `glyph` on the accent for a service with neither.
 */
export function ServiceConnection({
  catalogMark,
  host,
  glyph,
  ...row
}: Omit<ComponentProps<typeof ConnectionRow>, 'mark' | 'paint'> & { catalogMark?: TileMark; host: string; glyph?: ReactNode }) {
  const [read, setRead] = useState<Paint>();
  const own = ownLogo(host);
  if (catalogMark && !own?.info.overCatalog) return <ConnectionRow mark={catalogMark} {...row} />;
  if (glyph && !own) return <ConnectionRow mark={glyph} {...row} />;
  return (
    <ConnectionRow
      mark={<HosterIcon host={host} size={40} lit onPaint={setRead} />}
      wordmark={own?.info.wordmark}
      paint={read ?? hostPaint(host)}
      {...row}
    />
  );
}

/** The palette places of the accounts page's two cards, which the windows opened from them wear. */
export const ADD_HUE = 0;
export const LIST_HUE = 1;

/**
 * ConnectionList holds the page's rows, named after its card. Every row is at
 * least as tall as one with an allowance bar, so the colour bands line up.
 */
export function ConnectionList({ label, children, ...rest }: { label: string; children: ReactNode } & ComponentProps<'div'>) {
  return (
    <div
      role="group"
      aria-label={label}
      className="flex flex-col gap-2 [&>.glim-connection]:min-h-[7rem] [&>.glim-connection>.glim-connection-main]:justify-center"
      {...rest}
    >
      {children}
    </div>
  );
}

/**
 * planLine is the status line of an account that works: its plan and how long
 * it runs. "premium" and "free" are translated, and any other plan, such as
 * TorBox's "essential", is the service's own product name.
 */
export function planLine(t: Translate, tier?: string, expiry?: string): string | undefined {
  const plan =
    !tier || tier === 'unknown'
      ? ''
      : tier === 'premium'
        ? t('accounts.tier.premium')
        : tier === 'free'
          ? t('accounts.tier.free')
          : tier.charAt(0).toUpperCase() + tier.slice(1);
  const until = expiry ? t('accounts.runsUntil', { date: fmtDate(expiry) }) : '';
  return [plan, until].filter(Boolean).join(' · ') || undefined;
}

/**
 * placeLine is the status line of a row: where the account leads, left out
 * where the row's name already says it.
 */
export function placeLine(name: string, place?: string): string | undefined {
  return place && place !== name ? place : undefined;
}

/** switchAction is the row's button that disables a stored account or enables it again. */
export function switchAction(t: Translate, enabled: boolean, onToggle: (enabled: boolean) => void): ConnectionAction {
  return {
    id: 'switch',
    label: enabled ? t('menu.disable') : t('menu.enable'),
    icon: <IconPower />,
    onClick: () => onToggle(!enabled),
  };
}

/**
 * TrafficLine is what is left of an allowance, as a bar of what is used with
 * both figures under it, or nothing for a service that reports none. Byte
 * figures use fmtGB, the unit vendors advertise in.
 */
export function TrafficLine({ traffic }: { traffic?: AccountTraffic }) {
  const { t } = useT();
  if (!traffic) return null;
  if (traffic.unlimited) {
    // No bar without a limit. Some services, such as TorBox, still report the
    // total downloaded, which is shown beside the symbol.
    return (
      <span className="glim-num flex items-center gap-2">
        <span>∞</span>
        {(traffic.used ?? 0) > 0 && t('accounts.trafficUsedTotal', { used: fmtGB(traffic.used ?? 0) })}
      </span>
    );
  }
  const limit = traffic.limit ?? 0;
  if (limit > 0) {
    const used = Math.min(traffic.used ?? 0, limit);
    return (
      <Allowance
        share={used / limit}
        used={t('accounts.page.used', { used: sized(used, limit) })}
        left={trafficCaption(limit - used, limit, t)}
        resetsAt={traffic.resetsAt}
      />
    );
  }
  if (traffic.leftKnown) {
    // No total, so no bar: the remainder alone, with when it refills.
    return (
      <span className="flex flex-wrap items-center gap-x-2">
        <span className="glim-num">{t('accounts.trafficLeft', { left: fmtTotal(traffic.left ?? 0) })}</span>
        <QuotaReset at={traffic.resetsAt} />
      </span>
    );
  }
  if (traffic.percentKnown) {
    const usedPct = Math.max(0, Math.min(100, traffic.usedPercent ?? 0));
    return (
      <Allowance
        share={usedPct / 100}
        used={t('accounts.page.usedPercent', { n: Math.ceil(usedPct) })}
        left={t('accounts.trafficLeftPercent', { n: Math.floor(100 - usedPct) })}
      />
    );
  }
  return null;
}

/**
 * Allowance is how much of a quota is used, as a short bar that turns amber
 * and then red as it fills, with what is used at its start and what is left at
 * its end. The fill sloshes at its end like every fill level.
 */
function Allowance({ share, used, left, resetsAt }: { share: number; used: string; left: string; resetsAt?: string }) {
  const percent = Math.round(share * 100);
  const fill = share >= 0.9 ? 'bg-statusFailSolid' : share >= 0.75 ? 'bg-statusWarnSolid' : 'bg-accent';
  return (
    <span className="mt-1 flex w-full max-w-[26rem] flex-col gap-1.5">
      <span
        role="meter"
        aria-label={left}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={percent}
        className="block h-2 w-full overflow-hidden rounded-[var(--radius-pill)] bg-[color-mix(in_srgb,var(--stone-text-muted)_18%,transparent)]"
      >
        <span className={`glim-slosh-edge relative block h-full ${fill}`} style={{ width: `${Math.max(percent, 2)}%` }}>
          <SloshPops />
        </span>
      </span>
      <span className="glim-num flex justify-between gap-4 text-meta">
        <span>{used}</span>
        <span className="flex gap-2">
          <span>{left}</span>
          <QuotaReset at={resetsAt} />
        </span>
      </span>
    </span>
  );
}

/** sized is a figure of an allowance in the unit its plan is sold in, or in
 *  the units every size uses where gigabytes would round it away. */
function sized(n: number, limit: number): string {
  return limit < GB || n < GB / 10 ? fmtTotal(n) : fmtGB(n);
}

/** trafficCaption is what is left of the total, in the app's translated
 *  "left of total" words. A plan sold in GB keeps that unit; a plan below a
 *  gigabyte, or a remainder of a few megabytes, uses fmtTotal so it does not
 *  collapse to "< 0.1 GB". */
function trafficCaption(left: number, limit: number, t: Translate): string {
  return t('accounts.trafficLeftOf', { left: sized(left, limit), total: limit < GB ? fmtBytes(limit) : fmtGB(limit) });
}

/** fmtReset is the clock time the allowance comes back, in the app's locale,
 *  with the date as well when that is not today. */
function fmtReset(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  if (d.toDateString() !== new Date().toDateString()) return fmtDate(iso);
  return fmtClock(d.getTime());
}

/** QuotaReset is when the allowance comes back. The full sentence is the
 *  tooltip; the line itself keeps the clock time. */
function QuotaReset({ at }: { at?: string }) {
  const { t } = useT();
  const when = at ? fmtReset(at) : '';
  const tip = useTooltip<HTMLSpanElement>(at ? t('failure.quotaUsed.nextReset', { resetsAt: fmtDateFull(at) }) : '');
  if (!when) return null;
  return (
    <>
      <span className="glim-num text-carbon-textSub" {...tip.triggerProps}>
        {when}
      </span>
      {tip.node}
    </>
  );
}

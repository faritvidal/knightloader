import type { CSSProperties } from 'react';
import { RAINBOW } from '../lib/appearance';
import { markColours, oklabOf, validHex } from '../lib/contrast';
import { fmtGB } from '../lib/format';
import { useRainbow } from '../lib/useRainbow';
import { litHalf } from './pictures/art';

/** One band of the stack: a hoster, a backend, or the "other" band. */
export interface VolumeSeries {
  id: string;
  label: string;
  /** One figure per bucket, aligned with `labels`. */
  values: number[];
  /** The provider's brand colour as `#rrggbb`, where it has one. */
  colour?: string;
}

// The viewBox. The svg scales uniformly, unlike SpeedGraph's stretched one,
// because it carries axis text that would stretch with it.
const W = 620;
const H = 220;
// Room for the outermost labels. The value axis is printed above the plot, so
// neither side needs a gutter.
const PAD_L = 8;
const PAD_R = 8;
const PAD_T = 12;
const PAD_B = 26;

const PLOT_W = W - PAD_L - PAD_R;
const PLOT_H = H - PAD_T - PAD_B;

// Keeps twelve monthly bars from turning into slabs.
const BAR_MAX = 46;

// The corner of a bar's segment, and the gap that keeps two apart.
const CORNER = 10;
const GAP = 3;

// Two colours closer than this in OKLab read as one band.
const NEAR = 0.12;

const apart = (a: string, b: string) => {
  const [x, y] = [oklabOf(a), oklabOf(b)];
  return Math.hypot(x[0] - y[0], x[1] - y[1], x[2] - y[2]);
};

/**
 * bandColours gives every band the brand colour of its provider, or a colour
 * of the rainbow where it has none or its brand's is too near a band before
 * it, so neighbouring bands never differ by shade alone. Each comes as one
 * light-dark() pair that stands out on both themes' cards.
 */
function bandColours(series: VolumeSeries[]): string[] {
  const taken: string[] = [];
  return series.map((s, i) => {
    const free = (c: string) => taken.every((t) => apart(t, c) >= NEAR);
    const own = s.colour && validHex(s.colour) && free(s.colour) ? s.colour : (RAINBOW.find(free) ?? RAINBOW[i % RAINBOW.length]);
    taken.push(own);
    const { light, dark } = markColours(own);
    return `light-dark(${light}, ${dark})`;
  });
}

/**
 * VolumeGraph draws one stacked bar per bucket. Bars, not a curve, because a
 * day is a bucket rather than a sample. The scale tops out at the tallest
 * bucket; SpeedGraph's decaying ceiling needs a tick these buckets never get.
 */
export function VolumeGraph({
  labels,
  series,
  label,
}: {
  /** Formatted bucket labels, oldest first. */
  labels: string[];
  /** Stacked bottom-up in the order given. */
  series: VolumeSeries[];
  label: string;
}) {
  // Subscribed, so the bands take the palette the moment the mode goes on.
  const rainbow = useRainbow();

  const n = labels.length;
  const totals = labels.map((_, i) => series.reduce((sum, s) => sum + (s.values[i] ?? 0), 0));
  const peak = Math.max(0, ...totals);

  const scale = peak > 0 ? peak : 1;
  const y = (v: number) => PAD_T + PLOT_H - (v / scale) * PLOT_H;

  const slot = n > 0 ? PLOT_W / n : PLOT_W;
  const barW = Math.min(slot * 0.72, BAR_MAX);
  const barX = (i: number) => PAD_L + slot * i + (slot - barW) / 2;

  const multi = series.length > 1;

  // The palette is read directly rather than through .glim-hue, which reactive
  // rainbow mode greys out until hover; here the colour is the legend. The
  // root's property rather than the hex, so disco's walk reaches the bands. A
  // lone band keeps the single accent.
  const brands = bandColours(series);
  const band = (i: number): string => {
    if (!multi) return 'var(--accent)';
    if (rainbow.on) return `var(--rb-${i % RAINBOW.length})`;
    return brands[i];
  };

  return (
    <div className="flex flex-col gap-3">
      {/* The top of the scale; the foot is zero. Printed in every state. */}
      <span className="glim-num self-end text-meta leading-none text-stone-textMuted">
        {fmtGB(peak)}
      </span>
      <svg
        viewBox={`0 0 ${W} ${H}`}
        className="block h-auto w-full"
        role="img"
        aria-label={label}
        focusable="false"
      >
        {labels.map((lab, i) => {
          let floor = 0;
          return (
            <g key={`${i}-${lab}`}>
              <title>{`${lab} ${fmtGB(totals[i])}`}</title>
              {series.map((s, si) => {
                const v = s.values[i] ?? 0;
                if (v <= 0) return null;
                const bottom = y(floor);
                floor += v;
                const top = y(floor);
                const h = Math.max(1, bottom - top - (si > 0 ? GAP : 0));
                const x = barX(i);
                const rx = Math.min(CORNER, barW * 0.3, h / 2);
                const style = { '--band': band(si) } as CSSProperties;
                return (
                  <g key={s.id} className="kl-bar-rise">
                    <rect
                      x={x}
                      y={top}
                      width={barW}
                      height={h}
                      rx={rx}
                      data-band={s.id}
                      style={{ ...style, fill: 'color-mix(in oklab, var(--band) 76%, black)' }}
                    />
                    <path d={litHalf(x, top, barW, h, rx)} style={{ ...style, fill: 'var(--band)' }} />
                  </g>
                );
              })}
            </g>
          );
        })}

        {/* Only the two ends; each bar's tooltip names its own date. */}
        {n > 0 && (
          <text x={PAD_L} y={H - 7} textAnchor="start" fontSize="12" fontWeight="600" className="glim-num" fill="var(--stone-text-muted)">
            {labels[0]}
          </text>
        )}
        {n > 1 && (
          <text x={W - PAD_R} y={H - 7} textAnchor="end" fontSize="12" fontWeight="600" className="glim-num" fill="var(--stone-text-muted)">
            {labels[n - 1]}
          </text>
        )}
      </svg>

      {multi && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-meta text-stone-textMuted">
          {series.map((s, si) => (
            <span key={s.id} className="flex min-w-0 items-center gap-1.5">
              <span
                className="h-2.5 w-2.5 shrink-0 rounded-[var(--radius-control)]"
                style={{ background: band(si) }}
              />
              <span className="truncate">{s.label}</span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}

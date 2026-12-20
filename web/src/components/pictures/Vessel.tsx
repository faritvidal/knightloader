import { useId, type CSSProperties, type ReactNode } from 'react';
import { useTooltip } from '../ui';
import { Part } from './art';
import { FAIL, FILL, WARN, useStage } from './scene';

// BombVault's bucket in a 34 by 40 box: its handle arcs over an open rim seen
// a little from above, and the body narrows from the rim to a rounded floor.
const RIM = { cx: 17, cy: 12, rx: 13.8, ry: 3.6 };
const OPENING = { cx: 17, cy: 12.3, rx: 11.6, ry: 2.5 };
const TOP = { y: 12, half: 13 };
const BASE = { y: 36, half: 9, sag: 2 };
const SHELL = `M${17 - TOP.half} ${TOP.y}L${17 - BASE.half} ${BASE.y}A${BASE.half} ${BASE.sag} 0 0 0 ${17 + BASE.half} ${BASE.y}L${17 + TOP.half} ${TOP.y}Z`;
// The body's shaded half lies below its diagonal, from the rim's right end to
// the floor's left one.
const DIAGONAL = { x0: 17 + TOP.half, y0: TOP.y, x1: 17 - BASE.half, y1: BASE.y + BASE.sag };
const SHADE = `M${DIAGONAL.x0} ${DIAGONAL.y0}L${DIAGONAL.x1} ${DIAGONAL.y1}H34V${DIAGONAL.y0}Z`;
const HANDLE = 'M2.6 13A14.4 12 0 0 1 31.4 13H29.8A12.8 10.6 0 0 0 4.2 13Z';

// The liquid stands between the floor and the brim, where the vessel is full.
const BRIM = OPENING.cy;
const FLOOR = BASE.y;
// From this share on the contents reach the rim, which then takes the warning colour.
const FULL = 0.98;
// The liquid reaches well past the walls, so it still fills the vessel while
// it tilts. The back layer stands a little higher and shows where the front
// one has swung away from it.
const BODY = 'M-20 0H54V45H-20z';
const BACK = 'M-20 -.5H54V45H-20z';
// A crest stands at a wall and runs up it as the stylesheet stretches it; the
// hump crosses the middle. Both rest squashed flat.
const CREST = 'M-5 .6V-1H0C.9 -.55 2.7 -.03 6 0V.6z';
const HUMP = 'M11 .6V0C13 0 14.5 -1 17 -1S21 0 23 0V.6z';
// The ripple a splash sends from the left wall to the right one.
const RIPPLE = 'M0 .6V0C1.5 0 2.1 -1 3 -1S4.5 0 6 0V.6z';
const SPLASH = 'glim-slosh-splash';
// Each is [x, radius]. The stylesheet times each by its place among its
// kind, so their order here is part of the animation.
const BUBBLES = [
  [10.5, 0.5],
  [16.5, 0.45],
  [24.5, 0.7],
];
const POPS = [
  [13.5, 0.7],
  [19, 0.6],
  [21, 0.65],
];
// White in every theme: it only needs to be lighter than the liquid.
const BUBBLE = '#fff';
// Where the liquid rests in a vessel with no brim to measure against.
const UNMEASURED = 28;

const n = (v: number) => +v.toFixed(2);
const heightOf = (share: number) => n(FLOOR - Math.max(0, Math.min(1, share)) * (FLOOR - BRIM));
const ellipse = (cx: number, cy: number, rx: number, ry: number) =>
  `M${n(cx - rx)} ${n(cy)}a${n(rx)} ${n(ry)} 0 1 0 ${n(2 * rx)} 0a${n(rx)} ${n(ry)} 0 1 0 ${n(-2 * rx)} 0z`;
/** The body's outer edge at height y, as the distance from the middle. */
const halfWidth = (y: number) => TOP.half - ((TOP.half - BASE.half) * (y - TOP.y)) / (BASE.y - TOP.y);
const diagonalAt = (y: number) => DIAGONAL.x0 + ((DIAGONAL.x1 - DIAGONAL.x0) * (y - DIAGONAL.y0)) / (DIAGONAL.y1 - DIAGONAL.y0);

export interface VesselMark {
  /** The fill share the line stands at, 0 to 1. */
  at: number;
  tone: 'warn' | 'fail';
  label: string;
}

// The liquid is a fill like a progress bar's, so it takes the accent itself.
const PAINT = { accent: FILL, warn: WARN, fail: FAIL };

/**
 * Vessel draws a fill level in BombVault's bucket, full at its rim, with each
 * mark a line to read the level against. A `share` of null is a vessel whose
 * size nobody set, its liquid standing low.
 */
export function Vessel({
  share,
  label,
  tone = 'accent',
  marks = [],
}: {
  share: number | null;
  /** What the level measures, read out with the percentage. */
  label: string;
  tone?: keyof typeof PAINT;
  marks?: VesselMark[];
}) {
  const clip = useId();
  const { stage, still } = useStage();
  const measured = share !== null;
  const level = measured ? heightOf(share) : UNMEASURED;
  const full = measured && share >= FULL;
  const paint = PAINT[tone];
  const wall = n(17 - halfWidth(level));
  // The surface as seen through the opening, wide enough at the brim to fill it.
  const surface = (OPENING.rx * halfWidth(level)) / halfWidth(BRIM) + 0.3;
  // The liquid's own shaded half, drawn with the surface at y 0.
  const liquidShade = `M${n(diagonalAt(level))} 0H54V45H${n(diagonalAt(level + 45))}Z`;

  // The contents stand with their surface at y 0 and rise there from the floor.
  const contents = (children: ReactNode) => (
    <g transform={`translate(0 ${level})`}>
      <g>
        {!still && (
          <animateTransform
            attributeName="transform"
            type="translate"
            values={`0 ${n(FLOOR - level + 3)};0 0`}
            keyTimes="0;1"
            calcMode="spline"
            keySplines=".2 .8 .3 1"
            dur="1.1s"
            fill="freeze"
          />
        )}
        {children}
      </g>
    </g>
  );

  return (
    <span className="relative block h-[52px] w-[44px] shrink-0">
      <svg
        ref={stage}
        viewBox="0 0 34 40"
        className={`glim-art kl-vessel block h-full w-full overflow-visible ${full ? 'kl-vessel-full' : ''}`}
        role={measured ? 'progressbar' : 'img'}
        aria-label={label}
        aria-valuemin={measured ? 0 : undefined}
        aria-valuemax={measured ? 100 : undefined}
        aria-valuenow={measured ? Math.round(Math.max(0, Math.min(1, share)) * 100) : undefined}
        style={{ '--liquid-depth': (FLOOR - level).toFixed(2) } as CSSProperties}
      >
        <clipPath id={clip}>
          <path d={SHELL} />
        </clipPath>
        <clipPath id={`${clip}-opening`}>
          <path d={ellipse(OPENING.cx, OPENING.cy, OPENING.rx, OPENING.ry)} />
        </clipPath>
        <Part name="tank" layer={1}>
          <path className="kl-vessel-handle" d={HANDLE} />
          <path className="kl-vessel-body" d={SHELL} />
          <g clipPath={`url(#${clip})`}>
            <path className="kl-vessel-shade" d={SHADE} />
          </g>
        </Part>
        <Part name="liquid" layer={2}>
          <g clipPath={`url(#${clip})`}>
            {contents(
              <>
                {/* The liquid sloshes for as long as it is shown, on the motion
                    engine's dials (glim-slosh in index.css), which the motion
                    setting and a request for less motion both stop. A splash
                    rocks the whole liquid on top of its slosh and rests level,
                    so a vessel nothing lands in never shows it. */}
                <g className="glim-slosh-splash-tilt">
                  <path d={BACK} fill={paint} fillOpacity=".45" className="glim-slosh-back" />
                  <g className="glim-slosh">
                    <path d={BODY} fill={paint} />
                    <path d={HUMP} fill={paint} className="glim-slosh-hump" />
                    <g transform={`translate(${wall} 0)`}>
                      <path d={RIPPLE} fill={paint} className="glim-slosh-splash-ripple" />
                      <path d={CREST} fill={paint} className="glim-slosh-crest glim-slosh-crest-left" />
                      <path d={CREST} fill={paint} className="glim-slosh-splash-crest" />
                    </g>
                    <g transform={`translate(${n(34 - wall)} 0) scale(-1 1)`}>
                      <path d={CREST} fill={paint} className="glim-slosh-crest glim-slosh-crest-right" />
                    </g>
                    <path d={liquidShade} className="kl-vessel-liquid-shade" />
                  </g>
                </g>
                <g fill={BUBBLE}>
                  {BUBBLES.map(([cx, r]) => (
                    <circle key={cx} className="glim-slosh-bubble" cx={cx} cy="0" r={r} />
                  ))}
                </g>
                <g>
                  {POPS.map(([cx, r]) => (
                    <g key={cx} className="glim-slosh-pop">
                      <circle className="glim-slosh-pop-bubble" cx={cx} cy="0" r={r} fill={BUBBLE} stroke={paint} strokeWidth=".25" />
                      <circle className="glim-slosh-pop-ring" cx={cx} cy="0" r={r} fill="none" stroke={paint} strokeWidth=".22" />
                      {[0, 1, 2].map((d) => (
                        <circle key={d} className="glim-slosh-pop-drop" cx={cx} cy="0" r=".3" fill={paint} />
                      ))}
                    </g>
                  ))}
                </g>
              </>,
            )}
          </g>
        </Part>
        <Part name="brim" layer={3}>
          <circle className="kl-vessel-handle" cx={n(17 - halfWidth(14.6) + 0.2)} cy="14.6" r="1.2" />
          <circle className="kl-vessel-handle" cx={n(17 + halfWidth(14.6) - 0.2)} cy="14.6" r="1.2" />
          <path className="kl-vessel-lip" d={ellipse(RIM.cx, RIM.cy + 1.2, RIM.rx, RIM.ry)} />
          <path className="kl-vessel-rim" d={ellipse(RIM.cx, RIM.cy, RIM.rx, RIM.ry)} />
          <path className="kl-vessel-inner" d={ellipse(OPENING.cx, OPENING.cy, OPENING.rx, OPENING.ry)} />
          <g clipPath={`url(#${clip}-opening)`}>
            <path className="kl-vessel-opening" d={ellipse(OPENING.cx, OPENING.cy + 1.6, OPENING.rx, OPENING.ry)} />
            {contents(
              <g className="glim-slosh">
                <path d={ellipse(17, 0, surface, (surface * OPENING.ry) / OPENING.rx)} fill={paint} />
              </g>,
            )}
          </g>
          {marks.map((m) => {
            const y = heightOf(m.at);
            const half = n(halfWidth(y) - 1);
            return <path key={m.label} d={`M${n(17 - half)} ${y}H${n(17 + half)}`} stroke={PAINT[m.tone]} strokeWidth="1.6" strokeLinecap="round" />;
          })}
        </Part>
      </svg>
      {marks.map((m) => (
        <MarkTarget key={m.label} mark={m} />
      ))}
    </span>
  );
}

/**
 * splash makes the liquid in a vessel's svg kick up at its left wall, where
 * the transfer flow's packets come in, and settle back into its slosh. A
 * splash still running starts over rather than adding to itself.
 */
export function splash(vessel: SVGSVGElement) {
  vessel.classList.remove(SPLASH);
  // Reading the layout applies the removal, so the class added back starts a new animation.
  void vessel.getBoundingClientRect();
  vessel.classList.add(SPLASH);
}

// The line itself is too thin to point at, so a taller strip over it carries
// its words. A component of its own because useTooltip is a hook.
function MarkTarget({ mark }: { mark: VesselMark }) {
  const tip = useTooltip<HTMLSpanElement>(mark.label);
  return (
    <>
      <span
        {...tip.triggerProps}
        role="img"
        aria-label={mark.label}
        style={{ top: `${(heightOf(mark.at) / 40) * 100}%` }}
        className="absolute inset-x-0 h-2 -translate-y-1/2"
      />
      {tip.node}
    </>
  );
}

// The form the pictures of an order share: one lane down the left edge, a
// station per entry and its name beside it. The priority order, the captcha
// chain and the rule list are drawn from these parts, so they read alike.
import type { ReactNode } from 'react';
import { Kit, Lit, LitPath, fitWidth, type KitName, type Tone } from './art';
import { Answer, Hop, litFrom, type Loop } from './station';

export const WIDTH = 320;
export const LANE = 22;
/** Where whatever travels comes in, above the first station. */
export const ENTRY = 20;
export const FIRST = 64;
export const PITCH = 36;
export const RADIUS = 11;

/** How far down the picture station `i` stands. */
export const stopAt = (i: number) => FIRST + i * PITCH;

/** Track is a way something can take, drawn before anything takes it. */
export function Track({ d }: { d: string }) {
  return <path d={d} className="kl-art-track" />;
}

/** Entry is the place the traveller comes from: the thing that comes in, a link unless it says otherwise. */
export function Entry({ thing = 'link' }: { thing?: KitName }) {
  return <Kit name={thing} x={LANE} y={ENTRY} width={fitWidth(thing, RADIUS * 2.2)} />;
}

/** numbered is a station's face that says its place in the order, in the colour role it is handed. */
export const numbered = (n: number) => (role: string) => (
  <text y="4" textAnchor="middle" fontSize="11" fontWeight="700" className={`glim-num glim-art-fill-${role}`}>
    {n}
  </text>
);

const circle = (cx: number, cy: number, r: number) =>
  `M${+(cx - r).toFixed(2)} ${+cy.toFixed(2)}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0Z`;

// A rosette as a prize for a place has it: a disc with twelve round lobes,
// and two ribbon ends hanging from behind it.
const ROSETTE =
  circle(0, -1, 9.6) +
  Array.from({ length: 12 }, (_, i) => {
    const a = (i * Math.PI) / 6;
    return circle(9 * Math.sin(a), -1 - 9 * Math.cos(a), 3.2);
  }).join('');
const RIBBONS = ['M-7.5 3L-2 6L-4.5 17L-7.5 14L-10.5 15.5Z', 'M7.5 3L2 6L4.5 17L7.5 14L10.5 15.5Z'];

// A funnel, the rules' own thing: a rim, a bowl wide enough for the number,
// and a spout the lane runs on through.
const FUNNEL = 'M-12.5 -7H12.5L4 4V11Q4 13 2 13.4L-1.5 14.1Q-4 14.6 -4 12V4ZM-10.5 -13H10.5A3.5 3.5 0 0 1 10.5 -6H-10.5A3.5 3.5 0 0 1 -10.5 -13Z';

/**
 * Mark is what a station stands as: a disc, a rosette for a place in an order
 * of services, or a funnel for a rule a link passes through.
 */
export type Mark = 'disc' | 'rank' | 'rule';

function Body({ mark, tone }: { mark: Mark; tone: Tone }) {
  if (mark === 'rank') {
    return (
      <>
        {RIBBONS.map((d) => (
          <LitPath key={d} tone={tone} d={d} box={[-10.5, 3, 21, 14]} />
        ))}
        <LitPath tone={tone} d={ROSETTE} box={[-12.2, -13.2, 24.4, 24.4]} />
        <circle cy="-1" r="7.6" className={`glim-art-fill-${tone}`} />
      </>
    );
  }
  if (mark === 'rule') return <LitPath tone={tone} d={FUNNEL} box={[-14, -13, 28, 27.6]} />;
  return <Lit tone={tone} shape={{ cx: 0, cy: 0, r: RADIUS }} />;
}

// Where the number stands on each mark: in the rosette's middle, in the funnel's bowl.
const FACE_AT: Record<Mark, string | undefined> = {
  disc: undefined,
  rank: 'translate(0 -1)',
  rule: 'translate(0 -1.5) scale(.82)',
};

/**
 * Stop is one station, a flat mark with its shade half. One that takes the
 * traveller waits in stone and takes the accent in one step at `at`, with a
 * ring and a small hop; in a still frame it stands in the accent. One that is
 * passed stays stone, and one that is switched off stands faint.
 */
export function Stop({
  x = LANE,
  y,
  state,
  mark = 'disc',
  face,
  tone = 'accent',
  at,
  loop,
  still,
}: {
  x?: number;
  y: number;
  state: 'takes' | 'passed' | 'off';
  mark?: Mark;
  /** What stands in the station, drawn in the colour role it is handed. */
  face: (role: string) => ReactNode;
  /** What a station that takes the traveller turns, the accent unless it says a verdict. */
  tone?: 'accent' | 'ok' | 'fail';
  /** When the traveller arrives, as a share of the loop. */
  at: number;
  loop: Loop;
  still: boolean;
}) {
  const answers = state === 'takes' && !still;
  return (
    <g transform={`translate(${x} ${y})`} data-mark={mark}>
      {answers && <Answer radius={RADIUS} at={at} loop={loop} />}
      <g>
        {answers && <Hop at={at} loop={loop} />}
        {state === 'off' && mark === 'disc' ? (
          <circle r={RADIUS} className="kl-art-place" />
        ) : (
          <g opacity={state === 'off' ? 0.4 : undefined}>
            <Body mark={mark} tone="stone" />
          </g>
        )}
        <g opacity={state === 'off' ? 0.6 : undefined} transform={FACE_AT[mark]}>
          {face('detail')}
        </g>
        {state === 'takes' && (
          <g opacity={still ? undefined : 0}>
            {!still && <animate attributeName="opacity" {...litFrom(at, loop)} {...loop.smil} />}
            {tone === 'fail' ? <FailDisc /> : <Body mark={mark} tone={tone} />}
            <g transform={FACE_AT[mark]}>{face('cut')}</g>
          </g>
        )}
      </g>
    </g>
  );
}

/** A station that turns a link away, in the failing state's colour with its shade band. */
function FailDisc() {
  const k = RADIUS / Math.SQRT2;
  return (
    <>
      <circle r={RADIUS} className="kl-art-fill-fail-shade" />
      <path d={`M${-k} ${k}A${RADIUS} ${RADIUS} 0 0 1 ${k} ${-k}Z`} className="kl-art-fill-fail" />
    </>
  );
}

/**
 * Name is the words beside a station: what it is and, under it, a note such as
 * why it is passed. `quiet` sets the name back for a station nothing reaches,
 * `onOpen` makes the words the button that opens what the station stands for,
 * and `actions` are the row's own buttons just after the words, for a station
 * inside a `.glim-row`.
 */
export function Name({
  x = LANE + 22,
  y,
  quiet = false,
  note,
  onOpen,
  actions,
  children,
}: {
  x?: number;
  y: number;
  quiet?: boolean;
  note?: ReactNode;
  onOpen?: () => void;
  actions?: ReactNode;
  children: ReactNode;
}) {
  const words = (
    <>
      {/* dir="auto": a hoster login's row is a host name. */}
      <span dir="auto" className={`block truncate text-[13px] leading-[15px] ${quiet ? 'text-stone-textMuted' : 'text-stone-text'}`}>
        {children}
      </span>
      {note && <span className="block truncate text-meta leading-[14px] text-stone-textMuted">{note}</span>}
    </>
  );
  const named = onOpen ? (
    <button
      type="button"
      onClick={onOpen}
      aria-haspopup="dialog"
      className="flex h-full w-full min-w-0 flex-col justify-center rounded-[var(--radius-control)] text-start
        transition-colors hover:bg-hover"
    >
      {words}
    </button>
  ) : (
    <div className="flex h-full min-w-0 flex-col justify-center">{words}</div>
  );
  // A row's badge is 2rem high, a little more than the words need.
  const height = actions ? 32 : 30;
  return (
    <foreignObject x={x} y={y - height / 2} width={WIDTH - x - 2} height={height}>
      {actions ? (
        <div className="flex h-full min-w-0 items-center gap-1.5">
          <div className="h-full min-w-0">{named}</div>
          <div className="glim-row-actions flex shrink-0 items-center gap-0.5">{actions}</div>
        </div>
      ) : (
        named
      )}
    </foreignObject>
  );
}

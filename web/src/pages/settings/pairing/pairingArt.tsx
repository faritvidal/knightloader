// The pictures of the Pairing tab: the scene the three step cards play and
// the glyphs of the phrase card. They draw with the theme's own tokens, so they follow dark and light and take the
// hue of the card they sit in through --accent. What moves is SMIL and the Web
// Animations API (GlimStone, "Illustrations"); a still picture shows the end
// frame.
import { useEffect, type ReactNode, type RefObject, type SVGProps } from 'react';
import logoUrl from '../../../assets/logo.svg';
import { IconCheck, IconCopy, IconPaste } from '../../../lib/icons';
import { useStillPictures } from '../../../lib/motion';
import { TRAVEL } from '../../../components/pictures/scene';

const TILE = 'var(--stone-surface2)';
const RAISED = 'var(--stone-surface3)';
const INK = 'var(--stone-text)';
const LABEL = 'var(--stone-text-sub)';
const LINE = 'var(--stone-text-muted)';
const KEY = 'var(--accent)';
// A detail inside a filled shape is cut out in the surface behind the figure,
// so it holds under every accent and every rainbow position.
const CUT = 'var(--stone-surface)';
const OK = 'var(--status-ok-text)';
const OK_GROUND = 'var(--status-ok-bg)';

type Place = Pick<SVGProps<SVGSVGElement>, 'x' | 'y' | 'className'>;

function stroked(size: number, width: number, place: Place) {
  return {
    viewBox: '0 0 20 20',
    width: size,
    height: size,
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: width,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true as const,
    ...place,
  };
}

/** PhraseGlyph draws the two ways into a group and the arrows of the path to
 *  the button on the other instance. */
export function PhraseGlyph({ kind, size, ...place }: { kind: 'create' | 'enter' | 'arrow' | 'chevron'; size: number } & Place) {
  switch (kind) {
    case 'create':
      return (
        <svg {...stroked(size, 1.8, place)}>
          <rect x="3" y="3" width="14" height="14" rx="3.5" />
          <path d="M10 6.8v6.4M6.8 10h6.4" />
        </svg>
      );
    case 'enter':
      return (
        <svg {...stroked(size, 1.6, place)}>
          <rect x="2.5" y="5" width="15" height="10" rx="2.2" />
          <path d="M5.5 8.2h.01M8.5 8.2h.01M11.5 8.2h.01M14.5 8.2h.01M6.5 11.8h7" />
        </svg>
      );
    case 'arrow':
      return (
        <svg {...stroked(size, 2.4, place)}>
          <path d="M3.8 10h11.9M11.3 5.6 15.7 10l-4.4 4.4" />
        </svg>
      );
    case 'chevron':
      return (
        <svg {...stroked(size, 2.4, place)}>
          <path d="M7.5 4.2 13.3 10l-5.8 5.8" />
        </svg>
      );
  }
}

/** A sealed message. The small lock on it says the relay cannot read it. */
function Envelope() {
  return (
    <>
      <rect x="-9" y="-6.5" width="18" height="13" rx="2.5" fill={KEY} />
      <path d="M-6.8 -4.2 0 .8 6.8 -4.2" fill="none" stroke={CUT} strokeWidth="1.5" strokeLinejoin="round" strokeLinecap="round" />
      <g transform="translate(7.5 5)">
        <circle r="4.6" fill={RAISED} />
        <rect x="-2.1" y="-.7" width="4.2" height="3.4" rx=".8" fill={KEY} />
        <path d="M-1.3 -.7v-1a1.3 1.3 0 0 1 2.6 0v1" fill="none" stroke={KEY} strokeWidth="1" />
      </g>
    </>
  );
}

function LockBadge() {
  return (
    <>
      <circle r="9" fill={KEY} />
      <rect x="-4" y="-1.2" width="8" height="6.4" rx="1.4" fill={CUT} />
      <path d="M-2.4 -1.2v-1.9a2.4 2.4 0 0 1 4.8 0v1.9" fill="none" stroke={CUT} strokeWidth="1.5" />
    </>
  );
}

/** The app's own mark stands for an instance. */
function Instance({ x, y, faded = false }: { x: number; y: number; faded?: boolean }) {
  return <image href={logoUrl} x={x} y={y} width="56" height="56" className="kl-pic-lift" opacity={faded ? 0.45 : undefined} />;
}

const round = (t: number) => +t.toFixed(3);

/** SMIL takes key times and values as two parallel lists; the pairs keep each
 *  value next to its moment. */
function keyed(points: [number, number | string][]) {
  return { values: points.map((p) => p[1]).join(';'), keyTimes: points.map((p) => p[0]).join(';') };
}

// A translated label can be longer than its room in the drawing. The estimate
// counts a wide glyph as a whole em and anything else as a little over half.
function drawnWidth(text: string, size: number): number {
  let ems = 0;
  for (const ch of text) ems += /[ᄀ-ᇿ⺀-꓏가-힣豈-﫿＀-￯]/.test(ch) ? 1 : 0.56;
  return ems * size;
}

/** squeezed presses a label into its room where it would run past it. */
function squeezed(text: string, size: number, room: number) {
  return drawnWidth(text, size) > room ? { textLength: room, lengthAdjust: 'spacingAndGlyphs' as const } : {};
}

// The three step cards play one scene: the pointer generates and copies the
// phrase on the first instance, pastes it on the next, and the pair celebrates.
const STEP_LOOP_S = 12;
const STEP_LOOP = `${STEP_LOOP_S}s`;
/** When the phrase's envelope, which sets off at .72 of the loop, has crossed the 56 units between the two instances. */
const HANDED = round(0.72 + 56 / TRAVEL / STEP_LOOP_S);

// Words from the real list, so the scene shows what a phrase looks like.
const SAMPLE = ['orbit', 'wagon', 'lemon', 'crisp', 'absent', 'tunnel', 'galaxy', 'harbor', 'pencil', 'ribbon', 'velvet', 'yellow'];

const CONFETTI = [KEY, OK, '#78a9ff', '#ff7eb6'];

export interface StepLabels {
  create: string;
  enter: string;
  copy: string;
  copied: string;
  paste: string;
  words: string;
  paired: string;
}

/** StepPicture is the drawing on step card 1, 2 or 3. */
export function StepPicture({ step, labels }: { step: 1 | 2 | 3; labels: StepLabels }) {
  const calm = useStillPictures();
  const loop = { dur: STEP_LOOP, repeatCount: 'indefinite' };
  const anim = (attribute: string, points: [number, number | string][]) =>
    calm ? null : <animate attributeName={attribute} {...keyed(points)} {...loop} />;
  const appear = (t: number, until = 1) =>
    anim(
      'opacity',
      until < 1
        ? [[0, 0], [t, 0], [round(t + 0.012), 1], [until, 1], [round(until + 0.012), 0], [1, 0]]
        : [[0, 0], [t, 0], [round(t + 0.012), 1], [1, 1]],
    );
  const hidden = calm ? {} : { opacity: 0 };

  // The pointer's click darkens the control for a moment, before its result shows.
  const press = (x: number, y: number, w: number, h: number, rx: number, t: number, corner: string) =>
    calm ? null : (
      <rect className={corner} x={x} y={y} width={w} height={h} rx={rx} fill="#000" opacity="0">
        {anim('opacity', [[0, 0], [t, 0], [round(t + 0.008), 0.28], [round(t + 0.03), 0], [1, 0]])}
      </rect>
    );

  // The same choice the Phrase card shows, drawn small.
  const choice = (kind: 'create' | 'enter', title: string) => (
    <>
      <rect className="kl-pic-control" x="8" y="8" width="224" height="38" rx="9" fill={RAISED} />
      <rect className="kl-pic-control" x="14" y="14" width="26" height="26" rx="7" fill={KEY} />
      {/* Cut out of the tile rather than drawn in the accent's ink, which
          would change with every accent and rainbow position. */}
      <g color={CUT}>
        <PhraseGlyph kind={kind} size={20} x={17} y={17} />
      </g>
      <text x="48" y="30.5" fontSize="11" fontWeight="600" fill={INK} {...squeezed(title, 11, 176)}>
        {title}
      </text>
    </>
  );

  const button = (Glyph: typeof IconCopy, label: string, t: number, done?: string) => (
    <>
      <rect className="kl-pic-pill" x="152" y="104" width="80" height="20" rx="10" fill={RAISED} />
      <g>
        {done &&
          anim('opacity', [[0, 1], [round(t + 0.006), 1], [round(t + 0.008), 0], [round(t + 0.15), 0], [round(t + 0.152), 1], [1, 1]])}
        <g color={LABEL}>
          <Glyph x={160} y={109} width={10} height={10} />
        </g>
        <text x="174" y="117.5" fontSize="8.5" fontWeight="600" fill={INK} {...squeezed(label, 8.5, 52)}>
          {label}
        </text>
      </g>
      {done && !calm && (
        <g opacity="0">
          {appear(round(t + 0.008), round(t + 0.15))}
          <g color={OK}>
            <IconCheck x={160} y={109} width={10} height={10} />
          </g>
          <text x="174" y="117.5" fontSize="8.5" fontWeight="600" fill={OK} {...squeezed(done, 8.5, 52)}>
            {done}
          </text>
        </g>
      )}
      {press(152, 104, 80, 20, 10, t, 'kl-pic-pill')}
    </>
  );

  const words = (x0: number, y0: number, w: number, gap: number, from: number, each: number, fill: string) =>
    SAMPLE.map((word, k) => {
      const x = x0 + (k % 4) * (w + gap);
      const y = y0 + Math.floor(k / 4) * 15;
      return (
        <g key={word} {...hidden}>
          {appear(round(from + k * each))}
          <rect className="kl-pic-pill" x={x} y={y} width={w} height="12" rx="6" fill={fill} />
          <text x={x + w / 2} y={y + 8.5} textAnchor="middle" fontSize="6.8" fontWeight="600" fill={INK}>
            {word}
          </text>
        </g>
      );
    });

  let body: ReactNode;
  if (step === 1) {
    body = (
      <>
        {choice('create', labels.create)}
        {press(8, 8, 224, 38, 9, 0.09, 'kl-pic-control')}
        {words(8, 56, 50, 8.67, 0.11, 0.006, RAISED)}
        {button(IconCopy, labels.copy, 0.21, labels.copied)}
      </>
    );
  } else if (step === 2) {
    body = (
      <>
        {choice('enter', labels.enter)}
        {press(8, 8, 224, 38, 9, 0.43, 'kl-pic-control')}
        <rect
          className="kl-pic-control"
          x="8"
          y="52"
          width="224"
          height="48"
          rx="9"
          fill={RAISED}
          stroke={LINE}
          strokeOpacity=".5"
          strokeDasharray="3 4"
        />
        {!calm && (
          <>
            <rect className="kl-pic-control" x="8" y="52" width="224" height="48" rx="9" fill="none" stroke={KEY} strokeWidth="1.5" opacity="0">
              {appear(0.44)}
            </rect>
            <text x="120" y="80" textAnchor="middle" fontSize="8" fill={LINE} {...squeezed(labels.words, 8, 200)}>
              {labels.words}
              {anim('opacity', [[0, 1], [0.52, 1], [0.53, 0], [1, 0]])}
            </text>
          </>
        )}
        {words(14, 56, 48, 6, 0.525, 0.005, TILE)}
        {button(IconPaste, labels.paste, 0.51)}
      </>
    );
  } else {
    body = (
      <>
        <path d="M88 80 H152" stroke={LINE} strokeWidth="2.4" strokeLinecap="round" strokeDasharray="3 5" />
        <path d="M88 80 H152" stroke={KEY} strokeWidth="2.4" strokeLinecap="round" {...hidden}>
          {appear(0.7)}
        </path>
        <Instance x={28} y={52} />
        <Instance x={156} y={52} />
        <g transform="translate(120 80)">
          <g {...hidden}>
            <LockBadge />
            {appear(0.72)}
          </g>
        </g>
        {!calm && (
          <>
            <g opacity="0">
              <Envelope />
              <animateMotion path="M92 80 H148" calcMode="linear" keyPoints="0;0;1;1" keyTimes={`0;.72;${HANDED};1`} {...loop} />
              {anim('opacity', [[0, 0], [0.72, 0], [0.725, 1], [HANDED, 1], [round(HANDED + 0.003), 0], [1, 0]])}
            </g>
            <circle cx="120" cy="22" r="14" fill="none" stroke={OK} strokeWidth="2" opacity="0">
              {anim('r', [[0, 14], [0.79, 14], [0.86, 52], [1, 52]])}
              {anim('opacity', [[0, 0], [0.789, 0], [0.79, 0.7], [0.86, 0], [1, 0]])}
            </circle>
          </>
        )}
        <g transform="translate(120 22)">
          <g {...hidden}>
            {!calm && (
              <animateTransform attributeName="transform" type="scale" values=".4;.4;1.18;1;1" keyTimes="0;.79;.81;.83;1" {...loop} />
            )}
            {appear(0.79)}
            <rect className="kl-pic-pill" x="-50" y="-13" width="100" height="26" rx="13" fill={OK_GROUND} />
            <g color={OK}>
              <IconCheck x={-38} y={-6} width={12} height={12} />
            </g>
            <text x="7" y="4.5" textAnchor="middle" fontSize="12" fontWeight="700" fill={OK} {...squeezed(labels.paired, 12, 62)}>
              {labels.paired}
            </text>
          </g>
        </g>
        {/* A short burst of confetti from the badge that rises, spins and falls
            over the card. The still picture leaves it out. */}
        {!calm &&
          Array.from({ length: 28 }, (_, k) => {
            const dx = ((k * 37) % 220) - 110;
            const dy = 30 + ((k * 53) % 75);
            const spin = k % 2 ? 360 : -360;
            const peak = `${round(120 + dx / 2)} ${-4 - (k % 4) * 6}`;
            const rest = `${120 + dx} ${22 + dy}`;
            return (
              <g key={k} opacity="0">
                <animateTransform
                  attributeName="transform"
                  type="translate"
                  values={`120 22;120 22;${peak};${rest};${rest}`}
                  keyTimes="0;.79;.83;.93;1"
                  {...loop}
                />
                {anim('opacity', [[0, 0], [0.789, 0], [0.79, 1], [0.89, 1], [0.93, 0], [1, 0]])}
                <rect x="-2" y="-3.5" width="4" height="7" rx="1" fill={CONFETTI[k % 4]}>
                  <animateTransform attributeName="transform" type="rotate" values={`0;0;${spin};${spin}`} keyTimes="0;.79;.93;1" {...loop} />
                </rect>
              </g>
            );
          })}
      </>
    );
  }
  return (
    <svg
      key={String(calm)}
      viewBox="0 0 240 130"
      overflow="visible"
      aria-hidden="true"
      data-step={step}
      className="kl-pic mx-auto block h-auto w-full max-w-[230px]"
    >
      {body}
    </svg>
  );
}

// The spots the pointer visits, as [card, x, y] in that card's own picture.
const SCENE_STOPS = {
  generate: [0, 120, 26],
  copy: [0, 192, 114],
  enter: [1, 120, 26],
  paste: [1, 192, 114],
  hold: [2, 120, 80],
  done: [2, 168, 30],
} as const;

type Spot = [number, number];

/**
 * useStepScene walks one pointer over all three step pictures. It lives above
 * the grid, so its path is measured from the drawn pictures, and it restarts
 * with them when the page is redrawn or the window changes size. `redraw` is
 * whatever changes what the pictures show.
 */
export function useStepScene(
  grid: RefObject<HTMLElement | null>,
  pointer: RefObject<HTMLElement | null>,
  redraw: unknown,
): boolean {
  const calm = useStillPictures();
  useEffect(() => {
    const box = grid.current;
    const hand = pointer.current;
    // The test environment draws the pictures without a Web Animations API.
    if (calm || !box || !hand || typeof hand.animate !== 'function') return;
    const pictures = [...box.querySelectorAll<SVGSVGElement>('svg[data-step]')];
    let gone = false;
    let timer: number | undefined;

    const play = () => {
      if (gone) return;
      // The page slides in when it opens. Measured before it settles, the
      // pointer would aim beside the buttons.
      const settling = document.getAnimations().filter((a) => {
        const effect = a.effect;
        return (
          a.playState === 'running' &&
          effect instanceof KeyframeEffect &&
          !!effect.target?.contains(box) &&
          effect.getComputedTiming().iterations !== Infinity
        );
      });
      if (settling.length > 0) {
        pictures.forEach((svg) => svg.pauseAnimations());
        void Promise.allSettled(settling.map((a) => a.finished)).then(play);
        return;
      }
      const frame = box.getBoundingClientRect();
      const at = ([card, x, y]: readonly [number, number, number]): Spot => {
        const svg = pictures[card];
        const p = svg.createSVGPoint();
        p.x = x;
        p.y = y;
        const q = p.matrixTransform(svg.getScreenCTM()!);
        return [q.x - frame.left, q.y - frame.top];
      };
      const generate = at(SCENE_STOPS.generate);
      const copy = at(SCENE_STOPS.copy);
      const enter = at(SCENE_STOPS.enter);
      const paste = at(SCENE_STOPS.paste);
      const hold = at(SCENE_STOPS.hold);
      const done = at(SCENE_STOPS.done);
      const start: Spot = [generate[0] - 60, generate[1] + 40];
      const key = (offset: number, [x, y]: Spot, scale = 1, opacity = 1) => ({
        offset,
        transform: `translate(${x}px, ${y}px) scale(${scale})`,
        opacity,
        easing: 'ease-in-out',
      });
      const frames = [
        key(0, start, 1, 0),
        key(0.02, start),
        key(0.08, generate),
        key(0.09, generate, 0.8),
        key(0.105, generate),
        key(0.2, copy),
        key(0.21, copy, 0.8),
        key(0.225, copy),
        key(0.31, copy),
        key(0.42, enter),
        key(0.43, enter, 0.8),
        key(0.445, enter),
        key(0.5, paste),
        key(0.51, paste, 0.8),
        key(0.525, paste),
        key(0.62, paste),
        key(0.74, hold),
        key(0.8, done),
        key(0.95, done),
        key(1, done, 1, 0),
      ];
      pictures.forEach((svg) => {
        svg.setCurrentTime(0);
        svg.unpauseAnimations();
      });
      hand.getAnimations().forEach((a) => a.cancel());
      hand.animate(frames, { duration: STEP_LOOP_S * 1000, iterations: Infinity });
    };

    play();
    const moved = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(play, 200);
    };
    window.addEventListener('resize', moved);
    // A change of reading direction swaps the cards without resizing anything.
    const direction = new MutationObserver(moved);
    direction.observe(document.documentElement, { attributes: true, attributeFilter: ['dir'] });
    return () => {
      gone = true;
      window.clearTimeout(timer);
      window.removeEventListener('resize', moved);
      direction.disconnect();
      hand.getAnimations().forEach((a) => a.cancel());
    };
  }, [calm, grid, pointer, redraw]);
  return calm;
}

/** The pointer of the step scene. */
export function ScenePointer() {
  return (
    <svg viewBox="0 0 14 19" width="14" height="19" aria-hidden="true" className="block">
      <path d="M0 0v16l4.2-4 3 7 2.8-1.2-3-6.8H13z" fill="#fff" stroke="#161616" strokeWidth="1.2" strokeLinejoin="round" />
    </svg>
  );
}

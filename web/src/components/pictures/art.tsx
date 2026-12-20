// The layers of a picture, as GlimStone's motion engine reads them: the svg
// carries ART, and each Part comes in from its own depth, the higher its layer
// the nearer it stands. A part's payoff (glim-art-pop, -turn, -draw, -burst)
// sits on a group inside it, so the depth and the payoff never replace each
// other. At rest, and wherever motion is off, the picture is simply whole.
//
// The things a picture shows are drawn once, in kit/, as GlimStone's own
// pictures are: from the front, in flat fills of its picture palette, each body
// split on its diagonal into a lit and a shaded half. BombVault and ArrowLoop
// draw theirs in the same hand. Shapes drawn here in code take the split
// through Lit.
import { useId, type CSSProperties, type ReactNode } from 'react';

export const ART = 'glim-art glim-art-scene';

/** The nearest layer the engine knows. */
export const TOP_LAYER = 7;

export function Part({ name, layer = 0, className, children }: { name: string; layer?: number; className?: string; children: ReactNode }) {
  const classes = [layer ? `glim-art-l${layer}` : '', className ?? ''].join(' ').trim();
  return (
    <g data-part={name} className={classes || undefined}>
      {children}
    </g>
  );
}

const SOURCES = import.meta.glob<string>('./kit/*.svg', { query: '?raw', import: 'default', eager: true });

export type KitName =
  | 'bell'
  | 'bin'
  | 'box'
  | 'caption'
  | 'card'
  | 'chapters'
  | 'clipboard'
  | 'clock'
  | 'cloud'
  | 'computer'
  | 'container'
  | 'drive'
  | 'eye'
  | 'feed'
  | 'film'
  | 'folder'
  | 'funnel'
  | 'globe'
  | 'keyboard'
  | 'link'
  | 'magnifier'
  | 'note'
  | 'padlock'
  | 'phone'
  | 'picture'
  | 'play'
  | 'plug'
  | 'puzzle'
  | 'robot'
  | 'router'
  | 'script'
  | 'server'
  | 'sheet'
  | 'shield'
  | 'sprout'
  | 'tag'
  | 'tiles'
  | 'tray'
  | 'zip';

interface Piece {
  box: number[];
  inner: string;
}

const pieces = new Map<string, Piece>();

// A piece drawn whole, or only the named groups of it, such as a shield
// without its check. Defs stay, so the clips of what is left still hold.
function piece(name: KitName, only?: readonly string[]): Piece {
  const key = only ? `${name}:${only.join(',')}` : name;
  const known = pieces.get(key);
  if (known) return known;
  const doc = new DOMParser().parseFromString(SOURCES[`./kit/${name}.svg`], 'image/svg+xml');
  const svg = doc.documentElement;
  if (only) {
    for (const el of [...svg.querySelectorAll('[data-kit]')]) {
      if (!only.includes(el.getAttribute('data-kit') ?? '')) el.remove();
    }
  }
  const made = {
    box: svg.getAttribute('viewBox')!.split(' ').map(Number),
    inner: [...svg.children].map((el) => new XMLSerializer().serializeToString(el).replace(/ xmlns="[^"]*"/g, '')).join(''),
  };
  pieces.set(key, made);
  return made;
}

/** kitHeight is how tall a piece stands at `width`. */
export function kitHeight(name: KitName, width: number): number {
  const { box } = piece(name);
  return (box[3] * width) / box[2];
}

/** fitWidth is the width that stands a piece in a square `size` across. */
export function fitWidth(name: KitName, size: number): number {
  const { box } = piece(name);
  return box[2] >= box[3] ? size : (size * box[2]) / box[3];
}

/**
 * Kit draws a piece of the kit centred on x, y and `width` wide. Its ids take
 * a prefix of their own, since a picture drawn twice, for a wide and a narrow
 * card, would otherwise clip against its hidden copy.
 */
export function Kit({ name, x, y, width, only }: { name: KitName; x: number; y: number; width: number; only?: readonly string[] }) {
  const id = `k${useId().replace(/[^\w-]/g, '')}`;
  const { box, inner } = piece(name, only);
  const scale = width / box[2];
  const height = box[3] * scale;
  // A group rather than a nested svg: Firefox misplaces the box of a nested
  // svg, and a pop or a turn around the piece would swing about that box.
  return (
    <g
      transform={`translate(${n(x - width / 2)} ${n(y - height / 2)}) scale(${n(scale, 4)}) translate(${-box[0]} ${-box[1]})`}
      dangerouslySetInnerHTML={{ __html: inner.replaceAll('__ID__', id) }}
    />
  );
}

const n = (v: number, places = 2) => +v.toFixed(places);

export type Tone = 'accent' | 'stone' | 'ok';

// The lit half of a rounded rectangle: the part above its diagonal from the
// top right corner to the bottom left one, which crosses both corners' arcs.
export function litHalf(x: number, y: number, w: number, h: number, rx: number): string {
  const r = Math.min(rx, w / 2, h / 2);
  if (r <= 0) return `M${x} ${y}H${x + w}L${x} ${y + h}Z`;
  const t = (r * (w + h - Math.sqrt(2 * w * h))) / (w * w + h * h);
  return (
    `M${n(x + w - t * w)} ${n(y + t * h)}A${r} ${r} 0 0 0 ${n(x + w - r)} ${n(y)}H${n(x + r)}A${r} ${r} 0 0 0 ${n(x)} ${n(y + r)}` +
    `V${n(y + h - r)}A${r} ${r} 0 0 0 ${n(x + t * w)} ${n(y + h - t * h)}Z`
  );
}

type Shape = { x: number; y: number; width: number; height: number; rx?: number } | { cx: number; cy: number; r: number };

/**
 * Lit draws a rectangle or a circle in a colour of the picture palette as
 * GlimStone's pictures draw a body: flat, its upper left half in the colour
 * and the rest in the colour's shade.
 */
export function Lit({ tone, shape }: { tone: Tone; shape: Shape }) {
  let half: string;
  if ('r' in shape) {
    const k = shape.r / Math.SQRT2;
    half = `M${n(shape.cx - k)} ${n(shape.cy + k)}A${shape.r} ${shape.r} 0 0 1 ${n(shape.cx + k)} ${n(shape.cy - k)}Z`;
  } else {
    half = litHalf(shape.x, shape.y, shape.width, shape.height, shape.rx ?? 0);
  }
  const Body = 'r' in shape ? 'circle' : 'rect';
  return (
    <>
      <Body {...shape} className={`glim-art-fill-${tone}-shade`} />
      <path d={half} className={`glim-art-fill-${tone}`} />
    </>
  );
}

/** LitPath draws any outline as Lit draws a rectangle: in the colour's shade,
 *  and lit above the diagonal of its box from the top right to the bottom left. */
export function LitPath({ tone, d, box }: { tone: Tone; d: string; box: [x: number, y: number, width: number, height: number] }) {
  const clip = `lit${useId().replace(/[^\w-]/g, '')}`;
  const [x, y, w, h] = box;
  return (
    <>
      <clipPath id={clip}>
        <path d={d} />
      </clipPath>
      <path d={d} className={`glim-art-fill-${tone}-shade`} />
      <path d={`M${x} ${y}H${x + w}L${x} ${y + h}Z`} clipPath={`url(#${clip})`} className={`glim-art-fill-${tone}`} />
    </>
  );
}

/**
 * Seal is the green seal a picture ends on, as GlimStone's safe has it: the
 * disc pops, then its check draws itself. Two parts, so each plays on its own
 * layer.
 */
export function Seal({ x, y, r, layer, name = 'seal' }: { x: number; y: number; r: number; layer: number; name?: string }) {
  const k = r / 84;
  return (
    <>
      <Part name={name} layer={layer}>
        <Pop x={x} y={y}>
          <Lit tone="ok" shape={{ cx: 0, cy: 0, r }} />
        </Pop>
      </Part>
      <Part name={`${name}-check`} layer={Math.min(layer + 1, TOP_LAYER)}>
        <g className="glim-art-draw">
          <path
            d={`M${n(x - 36 * k)} ${n(y + 2 * k)}L${n(x - 10 * k)} ${n(y + 28 * k)}L${n(x + 38 * k)} ${n(y - 26 * k)}`}
            pathLength="1"
            fill="none"
            strokeWidth={n(18 * k)}
            strokeLinecap="round"
            strokeLinejoin="round"
            className="glim-art-stroke-cut"
          />
        </g>
      </Part>
    </>
  );
}

/**
 * Pop stands a payoff (glim-art-pop by default) on the point x, y, its
 * children drawn about 0, 0. Firefox places the middle of a fill-box far off
 * when the shapes inside stand far from the origin, so a part that grows or
 * circles is drawn about the origin and moved there from outside.
 */
export function Pop({ x, y, motion = 'glim-art-pop', children }: { x: number; y: number; motion?: string; children: ReactNode }) {
  return (
    <g transform={`translate(${n(x)} ${n(y)})`}>
      <g className={motion}>{children}</g>
    </g>
  );
}

/**
 * Glint is a small four-pointed sparkle, as GlimStone's safe lights its last
 * beat with. Once it has popped it keeps swelling and settling, `beat`
 * seconds of the engine's time out of step with the glints beside it.
 */
export function Glint({ x, y, size = 10, beat = 0 }: { x: number; y: number; size?: number; beat?: number }) {
  const s = n(size / 2);
  const q = n(s * 0.1);
  return (
    <g transform={`translate(${n(x)} ${n(y)})`}>
      <g className="glim-art-pop glim-art-twinkle" style={beat ? ({ '--art-twinkle-beat': `calc(var(--motion-art-dur) * ${beat})` } as CSSProperties) : undefined}>
        <path className="glim-art-fill-accent" d={`M0 ${-s}Q${q} ${-q} ${s} 0Q${q} ${q} 0 ${s}Q${-q} ${q} ${-s} 0Q${-q} ${-q} 0 ${-s}Z`} />
      </g>
    </g>
  );
}

/** Mote is a small accent ball, as GlimStone's empty pictures scatter them.
 *  Once it has popped it circles a point just below it at an even speed, as
 *  round sparks do. */
export function Mote({ x, y, r }: { x: number; y: number; r: number }) {
  return (
    <g transform={`translate(${n(x)} ${n(y)})`}>
      <g className="glim-art-pop">
        <g className="glim-art-orbit">
          <Lit tone="accent" shape={{ cx: 0, cy: 0, r }} />
        </g>
      </g>
    </g>
  );
}

// The pictures of an empty card, drawn as GlimStone draws its empty pictures:
// one thing from the front, standing on a flat plinth or on its own feet, and
// a yellow mark or two that keep drifting once they have landed. A plus stands
// where the card's way out is adding something. They sit in the empty state's
// picture slot (.glim-empty-art) and fill most of it.
import { ART, Kit, LitPath, Mote, Part, kitHeight, type KitName } from './art';

export type EmptyKind =
  | 'account'
  | 'captcha'
  | 'clock'
  | 'collector'
  | 'computer'
  | 'dashboard'
  | 'downloads'
  | 'drive'
  | 'events'
  | 'feed'
  | 'folder'
  | 'keyboard'
  | 'link'
  | 'log'
  | 'plug'
  | 'router'
  | 'rules'
  | 'script'
  | 'search'
  | 'seed'
  | 'server'
  | 'vpn';

interface Piece {
  name: KitName;
  only?: string[];
  /** The middle of the piece and its width, in the picture's 200 by 150. */
  x: number;
  y: number;
  width: number;
}

interface Drawing {
  /** The thing itself, then whatever stands in front of it. */
  pieces: Piece[];
  /** Whether the thing stands on its own feet rather than on a plinth. */
  feet?: boolean;
  /** Where the plus stands, for a card whose way out is adding something. */
  plus?: [number, number];
  mote: [number, number];
}

const FLOOR = 142;

/** stand places a piece `width` wide with its foot on the floor. */
function stand(name: KitName, width: number, x = 100, only?: string[]): Piece {
  return { name, only, x, y: FLOOR - kitHeight(name, width) / 2, width };
}

const DRAWINGS: Record<EmptyKind, () => Drawing> = {
  account: () => ({ pieces: [stand('card', 150)], plus: [168, 30], mote: [30, 34] }),
  captcha: () => ({ pieces: [stand('robot', 128)], plus: [168, 26], mote: [34, 30] }),
  clock: () => ({ pieces: [stand('clock', 124)], plus: [166, 24], mote: [36, 28] }),
  collector: () => ({ pieces: [stand('tray', 160)], mote: [176, 34] }),
  computer: () => ({ pieces: [stand('computer', 144)], mote: [174, 30] }),
  dashboard: () => ({ pieces: [stand('tiles', 156)], plus: [176, 24], mote: [24, 30] }),
  downloads: () => ({ pieces: [stand('box', 146)], mote: [176, 36] }),
  drive: () => ({ pieces: [stand('drive', 100)], mote: [166, 30] }),
  events: () => ({ pieces: [stand('bell', 116)], mote: [162, 34] }),
  feed: () => ({ pieces: [stand('feed', 118)], plus: [166, 24], mote: [34, 30] }),
  folder: () => ({ pieces: [stand('folder', 160)], mote: [178, 30] }),
  keyboard: () => ({ pieces: [stand('keyboard', 176)], mote: [176, 44] }),
  link: () => ({ pieces: [stand('link', 156)], plus: [168, 26], mote: [30, 40] }),
  log: () => ({ pieces: [stand('sheet', 98)], mote: [158, 34] }),
  plug: () => ({ pieces: [stand('plug', 176, 96)], mote: [170, 40] }),
  router: () => ({ pieces: [stand('router', 168)], feet: true, plus: [172, 30], mote: [28, 40] }),
  rules: () => ({ pieces: [stand('funnel', 116)], plus: [168, 26], mote: [32, 36] }),
  script: () => ({ pieces: [stand('script', 98)], plus: [160, 28], mote: [40, 32] }),
  search: () => ({
    pieces: [stand('sheet', 88, 84), { name: 'magnifier', x: 122, y: 92, width: 92 }],
    mote: [36, 30],
  }),
  seed: () => ({ pieces: [stand('sprout', 98)], mote: [158, 36] }),
  server: () => ({ pieces: [stand('server', 84)], feet: true, plus: [152, 28], mote: [44, 36] }),
  vpn: () => ({ pieces: [stand('shield', 104, 100, ['shield-body', 'shield-lock'])], plus: [162, 26], mote: [38, 32] }),
};

/** A plus 26 units across with arms 9 wide, by its middle, as GlimStone's empty server has it. */
function Plus({ x, y }: { x: number; y: number }) {
  const d = 'M-4.5 -13H4.5V-4.5H13V4.5H4.5V13H-4.5V4.5H-13V-4.5H-4.5Z';
  return (
    <g transform={`translate(${x} ${y})`}>
      <g className="glim-art-pop glim-art-idle">
        <LitPath tone="accent" d={d} box={[-13, -13, 26, 26]} />
      </g>
    </g>
  );
}

/** EmptyPicture is the picture of one kind of empty card. */
export function EmptyPicture({ kind }: { kind: EmptyKind }) {
  const { pieces, feet = false, plus, mote } = DRAWINGS[kind]();
  const [thing, ...front] = pieces;
  return (
    <svg viewBox="0 0 200 150" width="96" className={ART} aria-hidden="true" data-empty={kind}>
      {!feet && (
        <Part name="plinth">
          <rect x={thing.x - thing.width * 0.36} y={FLOOR + 1} width={thing.width * 0.82} height="7" rx="3.5" className="glim-art-fill-stone-shade" />
        </Part>
      )}
      <Part name="thing" layer={1}>
        <Kit {...thing} />
      </Part>
      {front.map((p, i) => (
        <Part key={p.name} name={p.name} layer={2 + i}>
          <Kit {...p} />
        </Part>
      ))}
      <Part name="mote" layer={4}>
        <Mote x={mote[0]} y={mote[1]} r={6} />
      </Part>
      {plus && (
        <Part name="plus" layer={5}>
          <Plus x={plus[0]} y={plus[1]} />
        </Part>
      )}
    </svg>
  );
}

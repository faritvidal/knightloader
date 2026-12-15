// The drawings of an empty card, the web interface's as they are
// (web/src/components/pictures/emptyArt.tsx): one thing from the front, free
// with nothing drawn under it, a mote in the accent, and a plus where the
// card's way out is adding something. check-empty-pictures.mjs holds the two
// copies to the same text, and EmptyPicture.tsx draws them.
import { KIT, type KitName } from './kit';

/** kitHeight is how tall a piece stands at `width`. */
export function kitHeight(name: KitName, width: number): number {
  const { box } = KIT[name];
  return (box[3] * width) / box[2];
}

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
  /** Where the plus stands, for a card whose way out is adding something. */
  plus?: [number, number];
  mote: [number, number];
}

const FLOOR = 142;

/** stand places a piece `width` wide with its foot on the floor. */
function stand(name: KitName, width: number, x = 100, only?: string[]): Piece {
  return { name, only, x, y: FLOOR - kitHeight(name, width) / 2, width };
}

export const DRAWINGS: Record<EmptyKind, () => Drawing> = {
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
  link: () => ({ pieces: [stand('link', 128)], plus: [168, 26], mote: [30, 40] }),
  log: () => ({ pieces: [stand('sheet', 98)], mote: [158, 34] }),
  plug: () => ({ pieces: [stand('plug', 176, 96, ['plug-body'])], mote: [170, 40] }),
  router: () => ({ pieces: [stand('router', 168)], plus: [172, 30], mote: [28, 40] }),
  rules: () => ({ pieces: [stand('funnel', 116)], plus: [168, 26], mote: [32, 36] }),
  script: () => ({ pieces: [stand('script', 98)], plus: [160, 28], mote: [40, 32] }),
  search: () => ({
    pieces: [stand('sheet', 88, 84), { name: 'magnifier', x: 122, y: 92, width: 92 }],
    mote: [36, 30],
  }),
  seed: () => ({ pieces: [stand('sprout', 98)], mote: [158, 36] }),
  server: () => ({ pieces: [stand('server', 84)], plus: [152, 28], mote: [44, 36] }),
  vpn: () => ({ pieces: [stand('shield', 104, 100, ['shield-body', 'shield-lock'])], plus: [162, 26], mote: [38, 32] }),
};

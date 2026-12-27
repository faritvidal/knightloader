// What stands in the picture over a window's question: a thing or two from the
// house kit, with a mark on a small disc for what happens to it. The phone app
// draws the same ones, so its windowDrawings.ts is this file.
import type { KitName } from './art';

export type WindowKind =
  | 'compact'
  | 'elsewhere'
  | 'failure'
  | 'gather'
  | 'importList'
  | 'indexer'
  | 'keys'
  | 'loop'
  | 'options'
  | 'quit'
  | 'removeArchives'
  | 'removeFiles'
  | 'removeLinks'
  | 'renameFile'
  | 'renameFolder'
  | 'restart'
  | 'restore'
  | 'run'
  | 'server'
  | 'signIn'
  | 'start'
  | 'stop'
  | 'variants'
  | 'view';

interface Piece {
  name: KitName;
  only?: string[];
  /** The middle of the piece and its width, in the picture's 120 by 96. */
  x: number;
  y: number;
  width: number;
  /** Degrees it leans about its middle. */
  lean?: number;
}

type Sign = 'bang' | 'cross' | 'minus' | 'pencil' | 'plus' | 'square';

interface Drawing {
  /** From the back to the front. */
  pieces: Piece[];
  /** The mark on its disc, quiet in stone or in the accent. */
  mark?: { sign: Sign; tone: 'stone' | 'accent'; x: number; y: number; r: number };
  /** Two arrows chasing each other round a point. */
  turn?: [x: number, y: number, r: number];
  sparks?: [x: number, y: number, size: number][];
}

export const DRAWINGS: Record<WindowKind, Drawing> = {
  compact: {
    pieces: [
      { name: 'box', x: 60, y: 62, width: 74 },
      { name: 'drive', x: 60, y: 24, width: 32 },
    ],
  },
  elsewhere: {
    pieces: [
      { name: 'computer', x: 34, y: 46, width: 58 },
      { name: 'computer', x: 86, y: 54, width: 58 },
    ],
    mark: { sign: 'bang', tone: 'accent', x: 60, y: 80, r: 13 },
  },
  failure: { pieces: [{ name: 'sheet', x: 54, y: 48, width: 56 }], mark: { sign: 'bang', tone: 'accent', x: 88, y: 70, r: 17 } },
  gather: {
    pieces: [
      { name: 'sheet', x: 42, y: 26, width: 28, lean: -10 },
      { name: 'sheet', x: 76, y: 24, width: 28, lean: 10 },
      { name: 'folder', x: 60, y: 58, width: 88 },
    ],
  },
  importList: { pieces: [{ name: 'clipboard', x: 54, y: 48, width: 62 }], mark: { sign: 'plus', tone: 'accent', x: 88, y: 70, r: 16 } },
  indexer: {
    pieces: [
      { name: 'sheet', x: 46, y: 46, width: 52 },
      { name: 'magnifier', x: 76, y: 60, width: 52 },
    ],
  },
  keys: { pieces: [{ name: 'keyboard', x: 60, y: 48, width: 108 }] },
  loop: {
    pieces: [
      { name: 'folder', x: 24, y: 70, width: 46 },
      { name: 'folder', x: 96, y: 70, width: 46 },
    ],
    turn: [60, 34, 20],
  },
  options: {
    pieces: [
      { name: 'folder', x: 52, y: 48, width: 88 },
      { name: 'padlock', x: 92, y: 66, width: 34 },
    ],
  },
  quit: { pieces: [{ name: 'computer', x: 56, y: 48, width: 78 }], mark: { sign: 'cross', tone: 'stone', x: 94, y: 72, r: 16 } },
  removeArchives: {
    pieces: [
      { name: 'folder', x: 78, y: 54, width: 70 },
      { name: 'zip', x: 38, y: 48, width: 54 },
    ],
    mark: { sign: 'cross', tone: 'stone', x: 58, y: 76, r: 15 },
  },
  removeFiles: {
    pieces: [
      { name: 'bin', x: 60, y: 54, width: 58, only: ['bin-body'] },
      { name: 'bin', x: 54, y: 46, width: 58, only: ['bin-lid'], lean: -12 },
    ],
    sparks: [
      [22, 44, 12],
      [90, 16, 16],
      [100, 44, 10],
    ],
  },
  removeLinks: { pieces: [{ name: 'link', x: 54, y: 48, width: 96 }], mark: { sign: 'minus', tone: 'stone', x: 80, y: 70, r: 15 } },
  renameFile: { pieces: [{ name: 'sheet', x: 54, y: 48, width: 58 }], mark: { sign: 'pencil', tone: 'accent', x: 88, y: 70, r: 17 } },
  renameFolder: { pieces: [{ name: 'folder', x: 54, y: 48, width: 92 }], mark: { sign: 'pencil', tone: 'accent', x: 94, y: 72, r: 17 } },
  restart: { pieces: [{ name: 'computer', x: 60, y: 48, width: 48 }], turn: [60, 48, 38] },
  restore: {
    pieces: [
      { name: 'box', x: 50, y: 58, width: 72 },
      { name: 'computer', x: 90, y: 32, width: 46 },
    ],
  },
  run: {
    pieces: [
      { name: 'script', x: 52, y: 48, width: 58 },
      { name: 'play', x: 84, y: 66, width: 38 },
    ],
  },
  server: {
    pieces: [
      { name: 'server', x: 48, y: 48, width: 58 },
      { name: 'padlock', x: 86, y: 66, width: 34 },
    ],
  },
  signIn: {
    pieces: [
      { name: 'globe', x: 52, y: 46, width: 76 },
      { name: 'padlock', x: 90, y: 66, width: 34 },
    ],
  },
  start: {
    pieces: [
      { name: 'tray', x: 54, y: 52, width: 90 },
      { name: 'play', x: 92, y: 66, width: 38 },
    ],
  },
  stop: { pieces: [{ name: 'box', x: 56, y: 48, width: 88 }], mark: { sign: 'square', tone: 'accent', x: 94, y: 70, r: 17 } },
  variants: {
    pieces: [
      { name: 'film', x: 52, y: 44, width: 84 },
      { name: 'note', x: 92, y: 64, width: 32 },
    ],
  },
  view: { pieces: [{ name: 'funnel', x: 54, y: 48, width: 74 }], mark: { sign: 'plus', tone: 'accent', x: 90, y: 70, r: 16 } },
};

export const WINDOW_KINDS = Object.keys(DRAWINGS) as WindowKind[];

/** The mark in a disc of radius 1, as strokes. */
export const SIGNS: Record<Exclude<Sign, 'square'>, string> = {
  bang: 'M0 -.46V.08M0 .4V.41',
  cross: 'M-.34 -.34L.34 .34M.34 -.34L-.34 .34',
  minus: 'M-.42 0H.42',
  pencil: 'M-.4 .4L-.3 .1L.2 -.4L.4 -.2L-.1 .3Z',
  plus: 'M-.42 0H.42M0 -.42V.42',
};

/** Two arrows chasing each other round a circle of radius r, as outlines. */
export function arcs(r: number): string[] {
  const at = (deg: number, q: number) => {
    const a = (deg * Math.PI) / 180;
    return `${(q * Math.cos(a)).toFixed(2)} ${(q * Math.sin(a)).toFixed(2)}`;
  };
  const w = r * 0.13;
  return [200, 20].map((from) => {
    const to = from + 116;
    return (
      `M${at(from, r + w)}A${r + w} ${r + w} 0 0 1 ${at(to, r + w)}L${at(to, r + w * 2.4)}L${at(to + 26, r)}` +
      `L${at(to, r - w * 2.4)}L${at(to, r - w)}A${r - w} ${r - w} 0 0 0 ${at(from, r - w)}Z`
    );
  });
}

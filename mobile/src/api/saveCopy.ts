// Copying a task's file onto the phone piece by piece, apart from the file
// system and the transport so check-save.mjs runs it in node. It imports
// nothing at run time.

import type { Task, TorrentFileView } from './types';

/** The most one call to the range route sends, over the relay as on the local network. */
export const SAVE_PIECE = 4 << 20;

// How long a copy waits before it asks again for a piece that did not come.
// Together they outlast a phone moving from one network to another.
const PAUSES_MS = [1000, 3000, 10_000, 30_000];

/** Where the copy goes: a file opened for writing at its end. */
export interface SaveTarget {
  write(bytes: Uint8Array): Promise<void>;
  close(): void;
  remove(): void;
}

/** A copy somebody called off. */
export class SaveStopped extends Error {
  constructor() {
    super('saving was stopped');
  }
}

/**
 * Whether a row offers to save what it downloaded: one that has finished.
 * Until the link is resolved its name is the link. A torrent of several files saves
 * them all, in a folder of its name.
 */
export function canSave(task: Task): boolean {
  return task.status === 'done' && task.name !== '' && task.name !== task.url;
}

/** Whether a task is a torrent of several files, saved as a set. */
export const isFileSet = (task: Task): boolean => (task.torrentFileCount ?? 0) > 1;

/** Whether one file of a finished torrent can be saved: one it fetched, all of it. */
export const canSaveTorrentFile = (task: Task, f: TorrentFileView): boolean =>
  canSave(task) && f.selected && (f.done === undefined || f.done >= f.size);

/** One file a save writes: which file of the task, as the range route's
 *  `file` names it, the folders and name it gets under the picked folder,
 *  its length and its type. */
export interface SaveItem {
  file: string;
  path: string[];
  size: number;
  type: string;
}

const parts = (path: string): string[] => path.split('/').filter((p) => p && p !== '.' && p !== '..');

/**
 * What saving a torrent's files writes: the file at `only`, or every file it
 * fetched under a folder of the torrent's name, each in the folders it has
 * inside the torrent. A file is known to the range route by its place in the
 * list.
 */
export function torrentItems(task: Task, files: TorrentFileView[], only?: number): SaveItem[] {
  return files.flatMap((f, i) => {
    if (only !== undefined ? i !== only : !canSaveTorrentFile(task, f)) return [];
    const inside = parts(f.path);
    const path = only !== undefined ? inside.slice(-1) : [saveName(task), ...inside];
    return [{ file: String(i), path, size: f.size, type: '' }];
  });
}

/** The name the file gets on the phone: the last part of the task's own. */
export const saveName = (task: Task): string => task.name.split('/').filter(Boolean).at(-1) ?? task.name;

/** The type the file is saved as, without its parameters. */
export const saveType = (type: string): string => type.split(';')[0].trim() || 'application/octet-stream';

// The instance answered and refused, which asking again does not change.
const refused = (e: unknown): boolean => {
  const status = (e as { status?: unknown } | null)?.status;
  return typeof status === 'number' && status < 500;
};

/** pause waits ms, or until signal is aborted. */
const pause = (ms: number, signal: AbortSignal): Promise<void> =>
  new Promise((resolve) => {
    if (signal.aborted) return resolve();
    const done = () => {
      clearTimeout(timer);
      signal.removeEventListener('abort', done);
      resolve();
    };
    const timer = setTimeout(done, ms);
    signal.addEventListener('abort', done);
  });

/** patiently calls read until it answers, with a pause after each failure. */
async function patiently<T>(read: () => Promise<T>, pauses: number[], signal: AbortSignal): Promise<T> {
  for (const ms of pauses) {
    try {
      return await read();
    } catch (e) {
      if (refused(e)) throw e;
    }
    await pause(ms, signal);
    if (signal.aborted) throw new SaveStopped();
  }
  return read();
}

/**
 * copyFile writes a file of size bytes from read into target, from start on,
 * the next piece already on its way while one is written, so only two pieces
 * are ever held. A copy that is stopped removes the file. One that fails
 * leaves what arrived, for a later copy to start after.
 */
export async function copyFile(o: {
  size: number;
  start?: number;
  read: (from: number, length: number) => Promise<Uint8Array>;
  target: SaveTarget;
  signal: AbortSignal;
  onProgress: (done: number) => void;
  piece?: number;
  pauses?: number[];
}): Promise<void> {
  const piece = o.piece ?? SAVE_PIECE;
  const ask = (from: number) => {
    const read = () => o.read(from, Math.min(piece, o.size - from));
    const p = patiently(read, o.pauses ?? PAUSES_MS, o.signal);
    // A piece asked for ahead can fail after the copy stopped for another reason.
    p.catch(() => {});
    return p;
  };
  // A piece can take many seconds over the relay, and a stop does not wait for it.
  const stopped = new Promise<never>((_, reject) => {
    o.signal.addEventListener('abort', () => reject(new SaveStopped()));
  });
  stopped.catch(() => {});
  let done = o.start ?? 0;
  if (done > 0) o.onProgress(done);
  let next = done < o.size ? ask(done) : null;
  try {
    while (next) {
      if (o.signal.aborted) throw new SaveStopped();
      const bytes = await Promise.race([next, stopped]);
      if (bytes.length === 0) throw new Error('the instance sent no bytes');
      done += bytes.length;
      next = done < o.size ? ask(done) : null;
      await o.target.write(bytes);
      o.onProgress(done);
    }
  } catch (e) {
    o.target.close();
    if (e instanceof SaveStopped) o.target.remove();
    throw e;
  }
  o.target.close();
}

/**
 * copyAll copies each item in turn into the target `open` makes for it, after
 * the `start` bytes an earlier copy left there, and says how far it has got
 * over all of them.
 */
export async function copyAll(o: {
  items: SaveItem[];
  read: (item: SaveItem, from: number, length: number) => Promise<Uint8Array>;
  open: (item: SaveItem) => { target: SaveTarget; start: number };
  signal: AbortSignal;
  onProgress: (done: number, total: number) => void;
  piece?: number;
}): Promise<void> {
  const total = o.items.reduce((n, i) => n + i.size, 0);
  let before = 0;
  for (const item of o.items) {
    if (o.signal.aborted) throw new SaveStopped();
    await copyFile({
      size: item.size,
      ...o.open(item),
      read: (from, length) => o.read(item, from, length),
      signal: o.signal,
      onProgress: (done) => o.onProgress(before + done, total),
      piece: o.piece,
    });
    before += item.size;
    o.onProgress(before, total);
  }
}

/** A save that failed on the way: the folders and files it had made, each by
 *  its path under the picked folder, which is ''. */
export interface Unfinished {
  key: string;
  folders: Record<string, string>;
  files: Record<string, string>;
}

// A save nobody goes on with stays in the list, so it holds only so many.
const UNFINISHED_KEPT = 20;

/** unfinishedKey tells one save from another, by the instance and task it
 *  copies from and by which files of what length it copies. */
export const unfinishedKey = (instance: string, base: string, task: string, items: SaveItem[]): string =>
  JSON.stringify([instance, base, task, items.length, items[0]?.file, items.reduce((n, i) => n + i.size, 0)]);

/** keepUnfinished puts u at the head of list, in place of an older state of the same save. */
export const keepUnfinished = (list: Unfinished[], u: Unfinished): Unfinished[] =>
  [u, ...list.filter((x) => x.key !== u.key)].slice(0, UNFINISHED_KEPT);

type Read = (from: number, length: number) => Promise<Uint8Array>;

// How long a copy leaves the local network alone after it failed there. Each
// try on a network the instance is not on costs a timeout, so a further
// failure doubles the rest.
const DIRECT_REST_MS = 60_000;
const DIRECT_REST_MAX_MS = 10 * 60_000;

/**
 * preferDirect reads over the local network, and through the relay what does
 * not come that way. After a failure the relay carries everything for a while,
 * or for good with `once`. A direct read that is only `busy` is asked again
 * for the next piece.
 */
export function preferDirect(o: {
  direct: Read;
  relayed: Read;
  busy?: (e: unknown) => boolean;
  once?: boolean;
  now?: () => number;
}): Read {
  const now = o.now ?? Date.now;
  let rest = DIRECT_REST_MS;
  let until = 0;
  return async (from, length) => {
    if (now() >= until) {
      try {
        const bytes = await o.direct(from, length);
        rest = DIRECT_REST_MS;
        return bytes;
      } catch (e) {
        if (!o.busy?.(e)) {
          until = o.once ? Infinity : now() + rest;
          rest = Math.min(rest * 2, DIRECT_REST_MAX_MS);
        }
      }
    }
    return o.relayed(from, length);
  };
}

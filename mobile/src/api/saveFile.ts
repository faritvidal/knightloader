import AsyncStorage from '@react-native-async-storage/async-storage';
import { Directory, File, FileMode } from 'expo-file-system';
import { keepAwake } from '../play/serving';
import { fetchPlayable, fetchTorrentFiles } from './client';
import { fileReader } from './play';
import type { RangeReader } from '../play/direct';
import {
  SaveStopped,
  copyAll,
  isFileSet,
  keepUnfinished,
  saveName,
  saveType,
  torrentItems,
  unfinishedKey,
  type SaveItem,
  type SaveTarget,
  type Unfinished,
} from './saveCopy';
import type { ServerConnection, Task, TorrentFileView } from './types';

// The folder picked last, which the picker opens at next time. A preference
// rather than a secret, so AsyncStorage.
const FOLDER_KEY = 'knightloader-save-folder';

// The saves that failed on the way, whose folders the app may still write to.
const UNFINISHED_KEY = 'knightloader-unfinished-saves';

/** What a save reports while it copies, and once it has. */
export interface SaveProgress {
  name: string;
  size: number;
  done: number;
}

type OnProgress = (p: SaveProgress) => void;

/**
 * saveTask copies what task downloaded into a folder somebody picks in
 * Android's own picker, which grants the app that folder alone, so it needs no
 * storage permission: its file, or every file of a torrent of several in a
 * folder of its name. False when the picker was closed without a folder. The
 * bytes come through the range route a piece at a time, straight from the
 * instance on its own network, so a large file never sits in memory whole. A
 * save that failed before goes on in the folder it was in, without the picker.
 */
export async function saveTask(
  conn: ServerConnection,
  task: Task,
  title: string,
  signal: AbortSignal,
  onProgress: OnProgress,
  base = '/api',
): Promise<boolean> {
  if (isFileSet(task)) {
    const items = torrentItems(task, await fetchTorrentFiles(conn, task.id, base));
    return saveItems(conn, task, saveName(task), items, title, signal, onProgress, base);
  }
  const playable = await fetchPlayable(conn, task.id, base);
  const item = { file: playable.file, path: [saveName(task)], size: playable.size, type: playable.type };
  return saveItems(conn, task, saveName(task), [item], title, signal, onProgress, base);
}

/** saveTorrentFile copies the file at `index` of a torrent's list, as saveTask does. */
export async function saveTorrentFile(
  conn: ServerConnection,
  task: Task,
  files: TorrentFileView[],
  index: number,
  title: string,
  signal: AbortSignal,
  onProgress: OnProgress,
  base = '/api',
): Promise<boolean> {
  const items = torrentItems(task, files, index);
  return saveItems(conn, task, items[0]?.path.at(-1) ?? saveName(task), items, title, signal, onProgress, base);
}

async function saveItems(
  conn: ServerConnection,
  task: Task,
  name: string,
  items: SaveItem[],
  title: string,
  signal: AbortSignal,
  onProgress: OnProgress,
  base: string,
): Promise<boolean> {
  if (items.length === 0) throw new Error('there is no finished file to save');
  const key = unfinishedKey(conn.instanceId, base, task.id, items);
  let left = (await readUnfinished()).find((u) => u.key === key && stillThere(u));
  if (!left) {
    const picked = await pickFolder();
    if (!picked) return false;
    left = { key, folders: { '': picked.uri }, files: {} };
  }
  const { folders, files } = left;
  const folderFor = (path: string[]): Directory => {
    let at = new Directory(folders['']);
    for (let i = 0; i < path.length - 1; i++) {
      const under = path.slice(0, i + 1).join('/');
      if (folders[under]) {
        at = new Directory(folders[under]);
      } else {
        at = at.createDirectory(path[i]);
        folders[under] = at.uri;
      }
    }
    return at;
  };
  const open = (item: SaveItem): { target: SaveTarget; start: number } => {
    const at = item.path.join('/');
    let file = files[at] ? new File(files[at]) : null;
    if (!file?.exists) {
      file = folderFor(item.path).createFile(item.path.at(-1)!, saveType(item.type));
      files[at] = file.uri;
      // Written before the first byte, so a copy goes on after the app was killed too.
      void changeUnfinished((list) => keepUnfinished(list, { key, folders: { ...folders }, files: { ...files } }));
    }
    const has = file.size ?? 0;
    const start = has <= item.size ? has : 0;
    const handle = file.open(start > 0 ? FileMode.Append : FileMode.Truncate);
    const made = file;
    return {
      target: {
        write: (bytes) => handle.writeBytes(bytes),
        close: () => handle.close(),
        remove: () => quietly(() => made.delete()),
      },
      start,
    };
  };
  const readers = new Map<string, RangeReader>();
  const readerFor = async (file: string) => {
    let r = readers.get(file);
    if (!r) {
      r = await fileReader(conn, task.id, file, base, true);
      readers.set(file, r);
    }
    return r;
  };
  const total = items.reduce((n, i) => n + i.size, 0);
  let done = 0;
  onProgress({ name, size: total, done });
  // A copy outlives the app going to the background, where Android would
  // freeze it halfway without a foreground service.
  const release = keepAwake(title, name);
  try {
    await copyAll({
      items,
      read: async (item, from, length) => (await readerFor(item.file))(from, length),
      open,
      signal,
      onProgress: (n) => {
        done = n;
        onProgress({ name, size: total, done });
      },
    });
  } catch (e) {
    if (done > 0 && !(e instanceof SaveStopped)) throw new SaveUnfinished(e);
    // The folder made for the set holds every file of it.
    const set = items[0].path.length > 1 ? folders[items[0].path[0]] : undefined;
    if (set) quietly(() => new Directory(set).delete());
    else for (const uri of Object.values(files)) quietly(() => new File(uri).delete());
    await changeUnfinished((list) => list.filter((u) => u.key !== key));
    throw e;
  } finally {
    release();
  }
  await changeUnfinished((list) => list.filter((u) => u.key !== key));
  return true;
}

/** A copy that failed with part of it on the phone, which saving the same task again goes on with. */
export class SaveUnfinished extends Error {
  /** What ended the copy. */
  why: unknown;

  constructor(why: unknown) {
    super('the copy is not finished');
    this.why = why;
  }
}

/** stillThere is whether u's folder and the file it stopped in can be written to again. */
function stillThere(u: Unfinished): boolean {
  const last = Object.values(u.files).at(-1);
  try {
    return new Directory(u.folders['']).exists && !!last && new File(last).exists;
  } catch {
    return false;
  }
}

async function readUnfinished(): Promise<Unfinished[]> {
  try {
    return JSON.parse((await AsyncStorage.getItem(UNFINISHED_KEY)) ?? '[]') as Unfinished[];
  } catch {
    return [];
  }
}

// One change after the other, or the later one would write back what the
// earlier one took out.
let changing: Promise<void> = Promise.resolve();
function changeUnfinished(change: (list: Unfinished[]) => Unfinished[]): Promise<void> {
  changing = changing
    .then(async () => AsyncStorage.setItem(UNFINISHED_KEY, JSON.stringify(change(await readUnfinished()))))
    .catch(() => {});
  return changing;
}

// The provider may refuse to delete, and the error that stopped the copy is
// the one worth showing.
function quietly(f: () => void): void {
  try {
    f();
  } catch {}
}

export async function pickFolder(): Promise<Directory | null> {
  const last = (await AsyncStorage.getItem(FOLDER_KEY).catch(() => null)) ?? undefined;
  try {
    const folder = await Directory.pickDirectoryAsync(last);
    await AsyncStorage.setItem(FOLDER_KEY, folder.uri).catch(() => {});
    return folder;
  } catch (e) {
    if ((e as { code?: string }).code === 'ERR_PICKER_CANCELLED') return null;
    throw e;
  }
}

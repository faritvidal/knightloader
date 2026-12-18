// The overview's history: what finished, and what failed, sorted into days.

import type { HistoryEntry, Task } from './api';
import { goTimeMs } from './countdown';

/** What a line of the history has to say. A plain download went as it should. */
export type HistoryNote = 'failed' | 'checksum' | 'unpackFailed' | 'password' | 'unpacked' | 'plain';

/** One package, or one file outside any, on its day. */
export interface HistoryItem {
  key: string;
  name: string;
  files: number;
  size: number;
  /** The newest finish or failure among its files, in epoch milliseconds. */
  at: number;
  note: HistoryNote;
  /** The first of its failed downloads, which says why. */
  failed?: Task;
}

export interface HistoryDay {
  /** The reader's calendar day, YYYY-MM-DD. */
  key: string;
  /** How many downloads the day holds, each file counted. */
  files: number;
  /** Newest first. */
  items: HistoryItem[];
}

// When the files of one package disagree, the line names the worst of them.
const WEIGHT: Record<HistoryNote, number> = { plain: 0, unpacked: 1, password: 2, unpackFailed: 3, checksum: 4, failed: 5 };

export const dayKey = (d: Date): string =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

export const fromDayKey = (key: string): Date => {
  const [y, m, d] = key.split('-').map(Number);
  return new Date(y, m - 1, d);
};

/** When a failed download last changed, which is when it failed. */
export const failedAt = (t: Task): number | null => goTimeMs(t.changedAt) ?? goTimeMs(t.createdAt);

function noteOf(e: HistoryEntry): HistoryNote {
  if (e.checksum === 'failed') return 'checksum';
  if (e.unpack === 'error') return 'unpackFailed';
  if (e.unpack === 'password') return 'password';
  return e.unpack === 'done' ? 'unpacked' : 'plain';
}

/**
 * historyDays sorts the finished downloads and the failed ones into days,
 * newest first, a package standing as one line. The failed downloads of a
 * package get a line of their own beside the files of it that finished.
 */
export function historyDays(entries: readonly HistoryEntry[], failed: readonly Task[]): HistoryDay[] {
  const days = new Map<string, Map<string, HistoryItem>>();
  const add = (at: number, key: string, name: string, size: number, note: HistoryNote, task?: Task) => {
    const day = dayKey(new Date(at));
    let items = days.get(day);
    if (!items) days.set(day, (items = new Map()));
    const item = items.get(key);
    if (!item) {
      items.set(key, { key, name, files: 1, size, at, note, failed: task });
      return;
    }
    item.files++;
    item.size += size;
    item.at = Math.max(item.at, at);
    if (WEIGHT[note] > WEIGHT[item.note]) item.note = note;
  };

  for (const e of entries) {
    const at = goTimeMs(e.finishedAt);
    if (at === null) continue;
    add(at, e.package ? `p:${e.package}` : `t:${e.taskId}`, e.package || e.name || e.url, e.size, noteOf(e));
  }
  for (const t of failed) {
    const at = failedAt(t);
    if (at === null) continue;
    add(at, t.package ? `f:p:${t.package}` : `f:t:${t.id}`, t.package || t.name || t.url, t.size, 'failed', t);
  }

  return [...days.entries()]
    .sort(([a], [b]) => (a < b ? 1 : -1))
    .map(([key, items]) => {
      const list = [...items.values()].sort((a, b) => b.at - a.at);
      return { key, files: list.reduce((sum, item) => sum + item.files, 0), items: list };
    });
}

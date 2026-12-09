import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { type Task, apiBase, fetchTasks, connectWS } from './api';

/**
 * How long changes from the socket gather before the list applies them. The
 * server sends one message per task, so starting a few hundred links would
 * otherwise draw the list a few hundred times while its rows leave one by one.
 * A timer rather than an animation frame, which a hidden tab never runs, and
 * the tab's title counts progress.
 */
const GATHER_MS = 50;

type Change = { removed: false; task: Task } | { removed: true; id: string };

const NONE: Record<string, Task> = {};

// This instance's tasks, shared over one socket by every page and count that
// shows them, so a page that opens shows at once what is already known instead
// of waiting for a snapshot of its own, which with thousands of links takes
// seconds.
let tasks = NONE;
const listeners = new Set<() => void>();
let close: (() => void) | undefined;
let pending: Change[] = [];
let timer: ReturnType<typeof setTimeout> | undefined;

function publish(next: Record<string, Task>) {
  tasks = next;
  for (const l of listeners) l();
}

function flush() {
  timer = undefined;
  const batch = pending;
  pending = [];
  const n = { ...tasks };
  for (const c of batch) {
    if (c.removed) delete n[c.id];
    else n[c.task.id] = c.task;
  }
  publish(n);
}

function queue(c: Change) {
  pending.push(c);
  timer ??= setTimeout(flush, GATHER_MS);
}

// While the socket has no snapshot, before the first one and after a drop, the
// list comes over HTTP. Firefox holds a new socket back for up to a minute
// after attempts at the same host failed, as they do while the server restarts
// for an update, and the list would stand empty or frozen all that time.
const POLL_MS = 2000;
let poll: ReturnType<typeof setInterval> | undefined;

function stopPolling() {
  clearInterval(poll);
  poll = undefined;
}

function startPolling() {
  if (poll !== undefined) return;
  // An answer that comes after the snapshot is older than it and goes unused.
  const load = () =>
    fetchTasks().then(
      (l) => poll !== undefined && publish(Object.fromEntries(l.map((t) => [t.id, t]))),
      () => {},
    );
  poll = setInterval(load, POLL_MS);
  load();
}

function open() {
  startPolling();
  // The snapshot is a direct send and arrives without being in kinds.
  close = connectWS(
    (type, data) => {
      if (type === 'snapshot') {
        stopPolling();
        // It holds every change gathered so far.
        pending = [];
        clearTimeout(timer);
        timer = undefined;
        publish(Object.fromEntries((data ?? []).map((t: Task) => [t.id, t])));
      } else if (type === 'task') queue({ removed: false, task: data });
      else if (type === 'removed') queue({ removed: true, id: data.id });
    },
    ['task', 'removed'],
    false,
    startPolling,
  );
}

function subscribeLocal(listener: () => void) {
  listeners.add(listener);
  if (!close) open();
  return () => {
    listeners.delete(listener);
    if (listeners.size > 0) return;
    close?.();
    close = undefined;
    stopPolling();
    clearTimeout(timer);
    timer = undefined;
    pending = [];
    tasks = NONE;
  };
}

const readLocal = () => tasks;
const subscribeNone = () => () => {};
const readNone = () => NONE;

export interface TaskList {
  tasks: Record<string, Task>;
  /** The peer did not answer the last time it was asked, so tasks is empty rather than stale. */
  unreachable: boolean;
}

const NO_PEER: TaskList = { tasks: NONE, unreachable: false };

// useTaskList streams the task list for an instance ('' = this instance, live
// over the WebSocket; a named peer is polled every 2s).
export function useTaskList(instance: string): TaskList {
  const local = useSyncExternalStore(instance ? subscribeNone : subscribeLocal, instance ? readNone : readLocal);
  const [peer, setPeer] = useState<TaskList>(NO_PEER);
  useEffect(() => {
    setPeer(NO_PEER);
    if (!instance) return;
    // An answer for the peer shown before must not land under this one, and
    // polls overlap on a slow relay, so an answer older than one already
    // shown is dropped too.
    let live = true;
    let sent = 0;
    let shown = 0;
    const base = apiBase(instance);
    const load = () => {
      const n = ++sent;
      const show = (next: TaskList) => {
        if (!live || n < shown) return;
        shown = n;
        setPeer(next);
      };
      return fetchTasks(base).then(
        (l) => show({ tasks: Object.fromEntries((l ?? []).map((t) => [t.id, t])), unreachable: false }),
        () => show({ tasks: NONE, unreachable: true }),
      );
    };
    load();
    const iv = setInterval(load, 2000);
    return () => {
      live = false;
      clearInterval(iv);
    };
  }, [instance]);
  return useMemo(() => (instance ? peer : { tasks: local, unreachable: false }), [instance, peer, local]);
}

/** useTasks is useTaskList's tasks alone. */
export function useTasks(instance: string): Record<string, Task> {
  return useTaskList(instance).tasks;
}

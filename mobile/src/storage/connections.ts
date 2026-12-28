import * as SecureStore from 'expo-secure-store';
import type { ServerConnection } from '../api/types';
import { closeAllRelayClients, closeRelayClient } from '../api/relayClient';
import { offersPeerAuth, splitSaved } from '../api/savedConnections';
import { DEFAULT_RELAY_URL } from '../api/seedphrase';
import { followMove, type PairingKeys } from '../api/moved';
import { forgetIdentity } from './relayIdentity';

// Every saved connection carries its group's relay key, a secret, so the whole
// list goes in the OS keychain (SecureStore) rather than AsyncStorage. The
// active-connection pointer is no secret on its own, but it lives here too
// rather than in a second storage mechanism, being meaningless without the list
// it points into.
const LIST_KEY = 'knightloader-connections';
const ACTIVE_KEY = 'knightloader-active-connection';
const DEFAULT_KEY = 'knightloader-default-connection';
// The group's instances this phone was told to leave off its list. The overview
// adds every instance of the group on its own, so a removal has to be kept.
const DISMISSED_KEY = 'knightloader-dismissed-instances';
// The instances of each group this phone counts as approved in it, by
// sameGroupKey. They decide who is added to the list and whose word moves the
// phone or ends its membership.
const APPROVED_KEY = 'knightloader-approved-instances';
// Set once the app has offered to scan the phrase again, so it offers once.
const PEER_AUTH_OFFERED_KEY = 'knightloader-peer-auth-offered';

// Every change reads the whole list and writes it back, so two at once would
// lose one of them: a scan of the phrase saving an instance while the
// overview's round follows the group, for one.
let changing: Promise<unknown> = Promise.resolve();

function oneAtATime<T>(change: () => Promise<T>): Promise<T> {
  const run = changing.then(change, change);
  changing = run.catch(() => {});
  return run;
}

export function newConnectionId(): string {
  return `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

async function readList(): Promise<unknown> {
  const raw = await SecureStore.getItemAsync(LIST_KEY);
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

export async function listConnections(): Promise<ServerConnection[]> {
  return splitSaved(await readList(), DEFAULT_RELAY_URL).kept;
}

/**
 * offerPeerAuthOnce is true the one time the app should offer to scan the
 * phrase again, for connections paired before it kept the key of the local
 * network.
 */
export async function offerPeerAuthOnce(): Promise<boolean> {
  if (await SecureStore.getItemAsync(PEER_AUTH_OFFERED_KEY)) return false;
  if (!offersPeerAuth(await listConnections())) return false;
  await SecureStore.setItemAsync(PEER_AUTH_OFFERED_KEY, '1');
  return true;
}

/**
 * dropAddressConnections takes the connections an older build saved by their
 * address off the list for good and returns their names, so the app can say
 * once that those instances are added again with the phrase.
 */
export function dropAddressConnections(): Promise<string[]> {
  return oneAtATime(async () => {
    const { kept, dropped } = splitSaved(await readList(), DEFAULT_RELAY_URL);
    if (dropped.length === 0) return [];
    await saveList(kept);
    const active = await getActiveConnectionId();
    if (active && !kept.some((c) => c.id === active)) await setActiveConnectionId(null);
    return dropped;
  });
}

async function saveList(list: ServerConnection[]): Promise<void> {
  await SecureStore.setItemAsync(LIST_KEY, JSON.stringify(list));
  const approved = await readApproved();
  const groups = new Set(list.map(sameGroupKey));
  if (Object.keys(approved).every((g) => groups.has(g))) return;
  await writeApproved(Object.fromEntries(Object.entries(approved).filter(([g]) => groups.has(g))));
}

type Group = Pick<ServerConnection, 'relayUrl' | 'relayKey'>;

const sameGroupKey = (g: Group) => JSON.stringify([g.relayUrl, g.relayKey]);

async function readApproved(): Promise<Record<string, string[]>> {
  try {
    return JSON.parse((await SecureStore.getItemAsync(APPROVED_KEY)) ?? '{}') as Record<string, string[]>;
  } catch {
    return {};
  }
}

const writeApproved = (approved: Record<string, string[]>) => SecureStore.setItemAsync(APPROVED_KEY, JSON.stringify(approved));

/**
 * knownInstances are the instances of group this phone counts as approved, or
 * null before the first were settled. The instance somebody marked with the
 * star stands for the group until then.
 */
export async function knownInstances(group: Group): Promise<string[] | null> {
  const kept = (await readApproved())[sameGroupKey(group)];
  if (kept) return kept;
  const [list, id] = await Promise.all([listConnections(), getDefaultConnectionId()]);
  const chosen = list.find((c) => c.id === id && sameGroupKey(c) === sameGroupKey(group));
  return chosen ? [chosen.instanceId] : null;
}

/** saveKnownInstances keeps next for group, unless the phone left the group or
 *  an instance was marked with the star since `was` was read. */
export function saveKnownInstances(group: Group, was: string[] | null, next: string[]): Promise<void> {
  return oneAtATime(async () => {
    if (!(await listConnections()).some((c) => sameGroupKey(c) === sameGroupKey(group))) return;
    if (JSON.stringify(await knownInstances(group)) !== JSON.stringify(was)) return;
    await writeApproved({ ...(await readApproved()), [sameGroupKey(group)]: next });
  });
}

/** vouchFor counts an instance as approved in group, for one that showed this phone its pairing code. */
export function vouchFor(group: Group, instanceId: string): Promise<void> {
  return oneAtATime(async () => {
    const known = (await knownInstances(group)) ?? [];
    if (known.includes(instanceId)) return;
    await writeApproved({ ...(await readApproved()), [sameGroupKey(group)]: [...known, instanceId] });
  });
}

export function addConnection(conn: ServerConnection): Promise<void> {
  return oneAtATime(async () => {
    const list = await listConnections();
    await saveList([...list.filter((c) => c.id !== conn.id && !sameInstance(c, conn)), conn]);
    // Saving an instance by hand, by joining with the phrase again, takes back
    // its removal.
    const dismissed = await listDismissed();
    if (dismissed.includes(conn.instanceId)) await saveDismissed(dismissed.filter((id) => id !== conn.instanceId));
  });
}

const sameInstance = (a: ServerConnection, b: ServerConnection) =>
  a.relayUrl === b.relayUrl && a.relayKey === b.relayKey && a.instanceId === b.instanceId;

export async function listDismissed(): Promise<string[]> {
  try {
    const parsed = JSON.parse((await SecureStore.getItemAsync(DISMISSED_KEY)) ?? '[]');
    return Array.isArray(parsed) ? parsed.filter((id): id is string => typeof id === 'string') : [];
  } catch {
    return [];
  }
}

async function saveDismissed(ids: string[]): Promise<void> {
  if (ids.length > 0) await SecureStore.setItemAsync(DISMISSED_KEY, JSON.stringify(ids));
  else await SecureStore.deleteItemAsync(DISMISSED_KEY);
}

/** dismissConnection removes a connection somebody removed on this phone, and
 *  keeps its instance off the list while it stays in the group. */
export function dismissConnection(id: string): Promise<void> {
  return oneAtATime(async () => {
    const conn = await remove(id);
    if (!conn) return;
    const dismissed = await listDismissed();
    if (!dismissed.includes(conn.instanceId)) await saveDismissed([...dismissed, conn.instanceId]);
  });
}

/** followGroupChange saves the instances a group gained, drops the
 *  connections of those it lost and renames the rest, in one write. An
 *  instance saved since the caller read the list is not saved again. */
export function followGroupChange(
  added: ServerConnection[],
  dropped: string[],
  renamed: Map<string, string>,
): Promise<void> {
  return oneAtATime(async () => {
    const list = await listConnections();
    const kept = list.filter((c) => !dropped.includes(c.id)).map((c) => ({ ...c, name: renamed.get(c.id) ?? c.name }));
    await saveList([...kept, ...added.filter((a) => !kept.some((c) => sameInstance(c, a)))]);
    const active = await getActiveConnectionId();
    if (active && dropped.includes(active)) await setActiveConnectionId(null);
  });
}

/**
 * followConnections puts every connection into from's group on the keys the
 * group moved into a fortress with, and reports whether that changed anything.
 */
export function followConnections(from: ServerConnection, keys: PairingKeys): Promise<boolean> {
  return oneAtATime(async () => {
    const next = followMove(await listConnections(), from, keys);
    if (!next) return false;
    const { [sameGroupKey(from)]: known, ...others } = await readApproved();
    if (known) await writeApproved({ ...others, [sameGroupKey({ ...from, ...keys })]: known });
    await saveList(next);
    return true;
  });
}

export function removeConnection(id: string): Promise<void> {
  return oneAtATime(async () => void (await remove(id)));
}

async function remove(id: string): Promise<ServerConnection | undefined> {
  const list = await listConnections();
  const remaining = list.filter((c) => c.id !== id);
  await saveList(remaining);
  const gone = list.find((c) => c.id === id);
  releaseRelayFor(gone, remaining);
  const active = await getActiveConnectionId();
  if (active === id) await setActiveConnectionId(null);
  return gone;
}

// A removed relay connection's socket goes too, once nothing else needs it.
// One relay client is shared by every connection through the same relay and key
// (see api/relayClient.ts), so removing one of two instances behind one relay
// has to leave the transport the other uses open.
function releaseRelayFor(removed: ServerConnection | undefined, remaining: ServerConnection[]): void {
  if (!removed) return;
  const stillUsed = remaining.some(
    (c) => c.relayUrl === removed.relayUrl && c.relayKey === removed.relayKey,
  );
  if (!stillUsed) closeRelayClient(removed.relayUrl, removed.relayKey);
}

// removeGroupConnections drops every connection into one group, which an
// instance ends when it takes this phone out of the group.
export function removeGroupConnections(relayUrl: string, relayKey: string): Promise<void> {
  return oneAtATime(async () => {
    const list = await listConnections();
    const inGroup = (c: ServerConnection) => c.relayUrl === relayUrl && c.relayKey === relayKey;
    await saveList(list.filter((c) => !inGroup(c)));
    closeRelayClient(relayUrl, relayKey);
    const active = await getActiveConnectionId();
    if (active && list.some((c) => c.id === active && inGroup(c))) await setActiveConnectionId(null);
  });
}

// removeAllConnections is Settings' start-over action: every saved key gone
// from this device in one step, the one its groups approved included.
export function removeAllConnections(): Promise<void> {
  return oneAtATime(async () => {
    await saveList([]);
    await saveDismissed([]);
    await setActiveConnectionId(null);
    // Nothing is left to keep a relay socket open for. Without this, removing
    // every connection would leave sockets retrying against relays whose keys
    // this device no longer stores.
    closeAllRelayClients();
    await forgetIdentity();
  });
}

/** replaceConnections puts a restored list in place of every saved
 *  connection, with its default and the instances kept off the list. */
export function replaceConnections(list: ServerConnection[], defaultId: string | null, dismissed: string[]): Promise<void> {
  return oneAtATime(async () => {
    closeAllRelayClients();
    await saveList(list);
    await saveDismissed(dismissed);
    await setActiveConnectionId(null);
    if (defaultId && list.some((c) => c.id === defaultId)) await SecureStore.setItemAsync(DEFAULT_KEY, defaultId);
    else await SecureStore.deleteItemAsync(DEFAULT_KEY);
  });
}

export async function getActiveConnectionId(): Promise<string | null> {
  return (await SecureStore.getItemAsync(ACTIVE_KEY)) || null;
}

export async function setActiveConnectionId(id: string | null): Promise<void> {
  if (id) await SecureStore.setItemAsync(ACTIVE_KEY, id);
  else await SecureStore.deleteItemAsync(ACTIVE_KEY);
}

export async function getDefaultConnectionId(): Promise<string | null> {
  return (await SecureStore.getItemAsync(DEFAULT_KEY)) || null;
}

/** makeDefault marks a connection with the star, which also counts its
 *  instance as one of its group's. */
export function makeDefault(conn: ServerConnection): Promise<void> {
  return oneAtATime(async () => {
    await SecureStore.setItemAsync(DEFAULT_KEY, conn.id);
    const approved = await readApproved();
    const known = approved[sameGroupKey(conn)];
    if (known && !known.includes(conn.instanceId)) {
      await writeApproved({ ...approved, [sameGroupKey(conn)]: [...known, conn.instanceId] });
    }
  });
}

/**
 * loadDefaultConnection is the instance the app opens on and takes its look
 * from: the one marked with the star, or the first in the list while none is,
 * so removing the default hands the role to the next one.
 */
export async function loadDefaultConnection(): Promise<ServerConnection | null> {
  const [list, id] = await Promise.all([listConnections(), getDefaultConnectionId()]);
  return list.find((c) => c.id === id) ?? list[0] ?? null;
}

// loadActiveConnection resolves the saved pointer against the current list in
// one call. A pointer into a connection removed elsewhere sends the user to the
// connections list rather than crashing.
export async function loadActiveConnection(): Promise<ServerConnection | null> {
  const [list, activeId] = await Promise.all([listConnections(), getActiveConnectionId()]);
  if (!activeId) return null;
  return list.find((c) => c.id === activeId) ?? null;
}

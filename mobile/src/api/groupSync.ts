import { approvedAfter, contradicted } from './approved';
import { leaveGroup, relayClientOf } from './client';
import { currentConnection } from './moved';
import { followGroup, type AwayInstance, type BehindDevice, type Route } from './away';
import { fetchApproved, fetchGroupRoster, type GroupApp, type GroupRoster } from './groupApps';
import type { ServerConnection } from './types';
import {
  followGroupChange,
  knownInstances,
  listConnections,
  listDismissed,
  newConnectionId,
  saveKnownInstances,
} from '../storage/connections';

/** How the phone sees an instance from another one of its group, which opens its window. */
export interface Reach {
  opener: ServerConnection;
  route: Route;
}

export interface GroupsView {
  apps: GroupApp[];
  away: AwayInstance[];
  behind: BehindDevice[];
  /** By instance id, for every instance another one of its group reaches. */
  reach: Record<string, Reach>;
  /** The ids of the connections whose group is not settled, since its
   *  instances leave each other out. The star settles it. */
  unsettled: string[];
  /** Whether the saved list changed. */
  changed: boolean;
}

const groupOf = (c: ServerConnection) => JSON.stringify([c.relayUrl, c.relayKey]);

/** How long an instance may take to say who is in the group before the others are heard without it. */
const APPROVED_WAIT_MS = 4000;
/** How long the phone goes by the last answer while the same instances are there. */
const APPROVED_CHECK_MS = 60 * 1000;
const checked = new Map<string, { at: number; online: string }>();

/**
 * settleGroup brings the phone's own list of a group's approved instances up
 * to date with what the known ones say, and returns it, null while it is not
 * settled. `online` are those there now, and `saved` those of the group the
 * phone has a connection for.
 */
async function settleGroup(
  mine: ServerConnection,
  saved: string[],
  online: string[],
  all: boolean,
): Promise<{ known: string[] | null; contradicted: boolean }> {
  const known = await knownInstances(mine);
  const last = checked.get(groupOf(mine));
  if (known?.length && last?.online === online.join() && Date.now() - last.at < APPROVED_CHECK_MS) {
    return { known, contradicted: false };
  }
  const lists = new Map<string, Set<string>>();
  let turnedAway = 0;
  const ask = (ids: string[]) =>
    Promise.all(
      ids.map(async (instanceId) => {
        const says = await fetchApproved({ ...mine, instanceId }, APPROVED_WAIT_MS);
        if (says === 'removed') turnedAway++;
        else if (says) lists.set(instanceId, says);
      }),
    );
  await ask(known?.length ? online.filter((id) => known.includes(id)) : online);
  if (known?.length) {
    const named = new Set([...lists.values()].flatMap((l) => [...l]));
    await ask(online.filter((id) => !known.includes(id) && named.has(id)));
  } else if (all && online.length > 0 && turnedAway === online.length) {
    await leaveGroup(mine);
    return { known: null, contradicted: false };
  }
  // Before the relay named everyone, a silent instance could be the one that
  // disagrees. Without a saved one there, strangers holding the words could
  // settle the group among themselves.
  const next = known || (all && online.some((id) => saved.includes(id))) ? approvedAfter(known, online, lists) : null;
  if (next && JSON.stringify(next) !== JSON.stringify(known)) await saveKnownInstances(mine, known, next);
  checked.set(groupOf(mine), { at: Date.now(), online: online.join() });
  return { known: next?.length ? next : null, contradicted: !next?.length && contradicted(online, lists) };
}

/**
 * followGroups reads every group the saved connections belong to and brings
 * the saved list in line with it, the way the web UI lists the group: an
 * instance that joined later, or was away while this phone joined, appears on
 * its own once the instances this phone knows list it, and one taken out of
 * the group goes. Until the group is settled (settleGroup) the list stays as
 * it is. `reachable` comes default first, and the phones and extensions shown
 * are those the first of it lists.
 *
 * A group whose connections left the list since the caller read it is not
 * followed: dialling it would open its relay again, under a new id if it
 * took this phone out, with no connection left to close it.
 */
export async function followGroups(read: ServerConnection[], answering: ServerConnection[]): Promise<GroupsView> {
  const still = new Set((await listConnections()).map((c) => groupOf(currentConnection(c))));
  // A group that moved while the caller read the list is followed where it went.
  const saved = read.map(currentConnection).filter((c) => still.has(groupOf(c)));
  const reachable = answering.map(currentConnection).filter((c) => still.has(groupOf(c)));
  const first = await fetchGroupRoster(reachable);
  const groups = new Map<string, ServerConnection[]>();
  for (const c of saved) {
    groups.set(groupOf(c), [...(groups.get(groupOf(c)) ?? []), c]);
  }
  const unsettled: string[] = [];
  const dismissed = await listDismissed();
  const away: AwayInstance[] = [];
  const behind: BehindDevice[] = [];
  const reach: Record<string, Reach> = {};
  const added: ServerConnection[] = [];
  const dropped: string[] = [];
  const renamed = new Map<string, string>();
  for (const [key, mine] of groups) {
    const keyed = mine.find((c) => c.relayFrameKey);
    if (!keyed?.relayFrameKey) continue;
    const peerAuthKey = mine.find((c) => c.peerAuthKey)?.peerAuthKey;
    const client = await relayClientOf(keyed, keyed.relayFrameKey);
    const settled = client.settled();
    // An announce that did not open names nothing anybody can vouch for.
    const sealed = client.siblings().filter((s) => s.sealed);
    const there = reachable.filter((c) => groupOf(c) === key);
    const online = [...new Set([...sealed, ...there].map((s) => s.instanceId))].sort();
    const group = await settleGroup(keyed, mine.map((c) => c.instanceId), online, settled);
    const known = group.known;
    if (group.contradicted) unsettled.push(...mine.map((c) => c.id));
    const counts = (id: string) => !!known?.includes(id);
    const heard = known ? there.filter((c) => counts(c.instanceId)) : there;
    const roster: GroupRoster =
      first.from && heard.some((c) => c.id === first.from?.id) ? first : await fetchGroupRoster(heard);
    away.push(...(roster.away ?? []));
    behind.push(...roster.behind);
    if (!known) continue;
    // The opener sees what is typed into the window, so only an approved one is asked.
    const opener = roster.from;
    if (opener) for (const [id, route] of Object.entries(roster.routes)) reach[id] = { opener, route };
    const change = followGroup({
      saved: mine,
      live: [...sealed, ...(roster.members ?? [])].filter((s) => counts(s.instanceId)),
      away: roster.away?.filter((m) => counts(m.id)) ?? null,
      behind: roster.behind.map((b) => b.id),
      answered: heard.map((c) => c.instanceId),
      settled,
      dismissed,
    });
    for (const f of change.add) {
      added.push({
        kind: 'relay',
        id: newConnectionId(),
        name: f.name,
        relayUrl: keyed.relayUrl,
        relayKey: keyed.relayKey,
        relayFrameKey: keyed.relayFrameKey,
        ...(peerAuthKey ? { peerAuthKey } : {}),
        instanceId: f.instanceId,
      });
    }
    dropped.push(...change.drop);
    for (const r of change.rename) renamed.set(r.id, r.name);
  }
  const changed = added.length > 0 || dropped.length > 0 || renamed.size > 0;
  if (changed) await followGroupChange(added, dropped, renamed);
  return { apps: first.apps, away, behind, reach, unsettled, changed };
}

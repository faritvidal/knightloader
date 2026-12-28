import { ApiError, request } from './client';
import { awayList, behindList, memberList, routesOf, type AwayInstance, type BehindDevice, type Route } from './away';
import type { RelaySibling } from './relayClient';
import type { ServerConnection } from './types';

/** A phone or browser extension in the group, as an instance lists it. */
export interface GroupApp {
  id: string;
  name: string;
  deployment: 'mobile' | 'extension';
  connected: boolean;
  approved: boolean;
  /** Unix seconds, 0 for a device no instance has seen yet. */
  lastSeen: number;
  /** A phone's app version and Android, absent where it did not say them. */
  version?: string;
  system?: string;
}

/** The group's phones and extensions, and the instances approved in it that are away. */
export interface GroupRoster {
  apps: GroupApp[];
  /** null from an instance from before the away list, or when none answered. */
  away: AwayInstance[] | null;
  /** The other instances there now as the instance that answered sees them,
   *  on the relay or on its network; null where it does not send them. */
  members: RelaySibling[] | null;
  /** The devices that did not follow the group into its fortress. */
  behind: BehindDevice[];
  /** How the instance that answered reaches each of those, by id. */
  routes: Record<string, Route>;
  /** The connection that answered. */
  from?: ServerConnection;
}

function isApp(a: unknown): a is GroupApp {
  const o = a as Partial<GroupApp> | null;
  return !!o && typeof o.id === 'string' && (o.deployment === 'mobile' || o.deployment === 'extension');
}

/**
 * fetchApproved asks conn's instance which instances its group approved and
 * resolves with their ids, 'removed' where it took this phone out, or null
 * where it does not say within wait.
 */
export async function fetchApproved(conn: ServerConnection, wait: number): Promise<Set<string> | 'removed' | null> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const late = new Promise<null>((resolve) => {
    timer = setTimeout(resolve, wait, null);
  });
  const asked = request<{ members?: unknown; away?: unknown; behind?: unknown } | undefined>(conn, '/api', '/group/apps').then(
    (r) =>
      new Set([
        ...(memberList(r?.members) ?? []).map((m) => m.instanceId),
        ...(awayList(r?.away) ?? []).map((m) => m.id),
        ...behindList(r?.behind).flatMap((b) => (b.kind === 'instance' ? [b.id] : [])),
      ]),
    (e: unknown) => (e instanceof ApiError && e.status === 410 && e.message === 'removed' ? ('removed' as const) : null),
  );
  try {
    return await Promise.race([asked, late]);
  } finally {
    clearTimeout(timer);
  }
}

const NOBODY: GroupRoster = { apps: [], away: null, members: null, behind: [], routes: {} };

/**
 * fetchGroupRoster reads the group from the first of conns that answers, so
 * the caller passes the default instance first. An instance too old for
 * GET /api/group/apps answers 404, or refuses with ownLoginNeeded, and either
 * means no device cards rather than an error on the overview. One from before
 * the away list sends none.
 */
export async function fetchGroupRoster(conns: ServerConnection[]): Promise<GroupRoster> {
  for (const conn of conns) {
    try {
      const r = await request<{ apps?: unknown; away?: unknown; members?: unknown; behind?: unknown } | undefined>(
        conn,
        '/api',
        '/group/apps',
      );
      return {
        apps: Array.isArray(r?.apps) ? r.apps.filter(isApp) : [],
        away: awayList(r?.away),
        members: memberList(r?.members),
        behind: behindList(r?.behind),
        routes: routesOf(r?.members),
        from: conn,
      };
    } catch (e) {
      if (e instanceof ApiError && (e.status === 404 || e.code === 'ownLoginNeeded')) return NOBODY;
    }
  }
  return NOBODY;
}

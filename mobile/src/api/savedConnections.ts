import type { ServerConnection } from './types';

// The project relay's earlier names, which it still answers under. A group
// saved under one and joined again under the current name would get two
// sockets under one id, and the relay lets each replace the other.
const RETIRED_RELAYS = ['wss://relay.knightloader.app/relay/connect', 'wss://relay.halleluja.design/relay/connect'];

/** currentRelay is url, or projectRelay where url is one of its earlier names. */
export function currentRelay(url: string, projectRelay: string): string {
  return RETIRED_RELAYS.includes(url.trim()) ? projectRelay : url;
}

/**
 * splitSaved reads the stored connection list into the connections this app
 * keeps, every one reached with the twelve words, and the names of those an
 * older build saved by their address, which this one cannot reach.
 */
export function splitSaved(raw: unknown, projectRelay: string): { kept: ServerConnection[]; dropped: string[] } {
  const kept: ServerConnection[] = [];
  const dropped: string[] = [];
  if (!Array.isArray(raw)) return { kept, dropped };
  for (const c of raw) {
    if (!c || typeof c !== 'object') continue;
    const entry = c as { kind?: unknown; name?: unknown };
    if (entry.kind === 'relay') {
      const conn = c as ServerConnection;
      kept.push({ ...conn, relayUrl: currentRelay(conn.relayUrl, projectRelay) });
    }
    else dropped.push(typeof entry.name === 'string' ? entry.name : '');
  }
  return { kept, dropped: dropped.filter((name) => name !== '') };
}

/**
 * offersPeerAuth reports whether a saved connection lacks the key of the local
 * network, paired before the app kept it. Scanning the phrase again gives it,
 * and files then play at home straight from the instance.
 */
export function offersPeerAuth(list: ServerConnection[]): boolean {
  return list.some((c) => c.relayFrameKey && !c.peerAuthKey);
}

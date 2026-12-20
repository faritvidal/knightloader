/**
 * Time in the background before the lock closes again. Locking at once would
 * ask for the screen lock after every glance at a message.
 */
export const AWAY_MS = 60 * 1000;

export interface Return {
  enabled: boolean;
  /** True while the phone's own unlock dialog is up, which sends the app to the background itself. */
  asking: boolean;
  /** When the app went to the background, or null if it did not. */
  leftAt: number | null;
  now: number;
}

/** shouldLockOnReturn says whether the app has to ask again on coming back to the front. */
export function shouldLockOnReturn({ enabled, asking, leftAt, now }: Return): boolean {
  return enabled && !asking && leftAt !== null && now - leftAt > AWAY_MS;
}

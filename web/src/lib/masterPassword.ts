// The desktop app's master password: internal/api/masterlock.go.

import { json, ok } from './api';

/** MasterStatus mirrors masterkey.Status. */
export interface MasterStatus {
  available: boolean;
  set: boolean;
  locked: boolean;
  lockAfterMinutes: number;
  restart: boolean;
  minPassword: number;
}

const PATH = '/api/masterpassword';

const send = (method: string, path: string, body?: unknown) =>
  fetch(PATH + path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });

/** The idle times the settings offer, in minutes; zero never locks. */
export const LOCK_AFTER_CHOICES = [0, 5, 15, 60, 240] as const;

/** fetchMasterStatus is null where there is no master password at all, as on a server. */
export async function fetchMasterStatus(): Promise<MasterStatus | null> {
  try {
    const r = await fetch(PATH);
    if (!r.ok || !r.headers.get('Content-Type')?.includes('application/json')) return null;
    return (await r.json()) as MasterStatus;
  } catch {
    return null;
  }
}

export async function unlock(password: string): Promise<void> {
  await ok(await send('POST', '/unlock', { password }));
}

export async function lockNow(): Promise<void> {
  await ok(await send('POST', '/lock'));
}

export async function noteActivity(): Promise<void> {
  await send('POST', '/activity').catch(() => undefined);
}

export async function setMasterPassword(current: string, password: string): Promise<MasterStatus> {
  return json<MasterStatus>(await send('PUT', '', { current, password }));
}

export async function removeMasterPassword(current: string): Promise<MasterStatus> {
  return json<MasterStatus>(await send('DELETE', '', { current }));
}

export async function setLockAfter(minutes: number): Promise<MasterStatus> {
  return json<MasterStatus>(await send('PUT', '/lockafter', { minutes }));
}

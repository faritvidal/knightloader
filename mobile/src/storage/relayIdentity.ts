import * as SecureStore from 'expo-secure-store';
import { getRandomBytes } from 'expo-crypto';
import { fromHex } from '../api/sha256';
import { fingerprint, memberId, memberPublicKey } from '../api/memberKey';
import type { Identity } from '../backup/settingsFile';

// This device's own id on a relay, and the member key it signs its calls with.
//
// The id is made from the key (member.ID): "phone-" and the hex of the
// key's SHA-256. An instance takes a call under that id only with a signature
// by that key, so nobody else can speak for this phone, and the relay can
// tell a reconnecting phone from somebody announcing its id. The key's seed
// lives in the keychain, and the id follows from it on every launch.
const MEMBER_KEY = 'knightloader-member-key';
// The groups that took this phone out while another group kept it, each with a
// key of its own from then on, by relay key. The device key stays with the
// groups that approved it.
const GROUP_KEYS = 'knightloader-group-member-keys';

export interface RelayIdentity {
  id: string;
  /** The 32-byte seed of the member key, or null where the keychain cannot
   *  hold one; the phone then calls unsigned, and every instance refuses it
   *  with a reason. */
  seed: Uint8Array | null;
}

let cached: RelayIdentity | null = null;
let inFlight: Promise<RelayIdentity> | null = null;
let groups: Promise<Map<string, RelayIdentity>> | null = null;

const toHex = (b: Uint8Array): string => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
const identityOf = (seed: Uint8Array): RelayIdentity => ({ id: memberId('mobile', memberPublicKey(seed)), seed });

/**
 * Returns this device's relay id and member key, making the key on first use.
 *
 * Concurrent callers share one generation rather than racing to write
 * different keys: api/client.ts calls this on every relay request, and several
 * screens fire their first request at once.
 */
function deviceIdentity(): Promise<RelayIdentity> {
  if (cached) return Promise.resolve(cached);
  if (inFlight) return inFlight;
  inFlight = (async () => {
    let seed: Uint8Array | null = null;
    try {
      const kept = JSON.parse((await SecureStore.getItemAsync(MEMBER_KEY)) ?? 'null') as { seed?: string } | null;
      if (kept?.seed && kept.seed.length === 64) seed = fromHex(kept.seed);
      if (!seed) {
        const fresh = getRandomBytes(32);
        await SecureStore.setItemAsync(MEMBER_KEY, JSON.stringify({ seed: toHex(fresh) }));
        seed = fresh;
      }
    } catch {
      seed = null;
    }
    // Without a key there is nothing to make an id from, so this launch goes
    // by a random one of the same shape.
    cached = seed ? identityOf(seed) : { id: `phone-${toHex(getRandomBytes(32))}`, seed };
    return cached;
  })().finally(() => {
    inFlight = null;
  });
  return inFlight;
}

async function storedGroupSeeds(): Promise<Record<string, string>> {
  try {
    const kept = JSON.parse((await SecureStore.getItemAsync(GROUP_KEYS)) ?? '{}') as unknown;
    return kept && typeof kept === 'object' ? (kept as Record<string, string>) : {};
  } catch {
    return {};
  }
}

function groupIdentities(): Promise<Map<string, RelayIdentity>> {
  groups ??= storedGroupSeeds().then(
    (kept) =>
      new Map(
        Object.entries(kept)
          .filter(([, hex]) => typeof hex === 'string' && hex.length === 64)
          .map(([key, hex]) => [key, identityOf(fromHex(hex))]),
      ),
  );
  return groups;
}

/** Returns the relay id and member key this device uses in the group with
 *  relayKey, or the device's own where no group is named. */
export async function relayIdentity(relayKey?: string): Promise<RelayIdentity> {
  const own = relayKey ? (await groupIdentities()).get(relayKey) : undefined;
  return own ?? deviceIdentity();
}

/**
 * Forgets the member key the group with relayKey revoked when it took this
 * phone out, so scanning its phrase again brings the phone back as a new one.
 * While another group still holds the phone, that group keeps the device key
 * it approved and only this group gets a fresh key. Out of every group, the
 * device key itself starts over.
 */
export async function leaveGroupIdentity(relayKey: string, inOtherGroups: boolean): Promise<void> {
  try {
    if (inOtherGroups) {
      const fresh = getRandomBytes(32);
      await SecureStore.setItemAsync(GROUP_KEYS, JSON.stringify({ ...(await storedGroupSeeds()), [relayKey]: toHex(fresh) }));
      (await groupIdentities()).set(relayKey, identityOf(fresh));
      return;
    }
    await forgetIdentity();
  } catch {
    // A key that could not be forgotten keeps its revoked id; the phone is out
    // of the group either way and is told so on its next call.
  }
}

/** Forgets every member key, so the phone joins its next group as a new one. */
export async function forgetIdentity(): Promise<void> {
  cached = null;
  groups = null;
  await SecureStore.deleteItemAsync(GROUP_KEYS);
  await SecureStore.deleteItemAsync(MEMBER_KEY);
}

/** storedIdentity is the member keys the keychain holds, for a backup. */
export async function storedIdentity(): Promise<Identity> {
  const { seed } = await deviceIdentity();
  return { memberKey: seed ? toHex(seed) : null, groupKeys: await storedGroupSeeds() };
}

/**
 * restoreIdentity takes on the member keys of a backup, so every instance
 * that approved the phone they came from knows this one. Without a device
 * key in the backup this phone keeps its own.
 */
export async function restoreIdentity(identity: Identity): Promise<void> {
  const seed = identity.memberKey;
  if (seed && /^[0-9a-f]{64}$/.test(seed)) await SecureStore.setItemAsync(MEMBER_KEY, JSON.stringify({ seed }));
  if (Object.keys(identity.groupKeys).length > 0) {
    await SecureStore.setItemAsync(GROUP_KEYS, JSON.stringify(identity.groupKeys));
  } else {
    await SecureStore.deleteItemAsync(GROUP_KEYS);
  }
  cached = null;
  groups = null;
}

/** This device's identity in the group with relayKey, in the shape
 *  RelayClientOptions takes it. */
export async function memberOptions(relayKey?: string): Promise<{ selfId: string; memberSeed: Uint8Array | null }> {
  const { id, seed } = await relayIdentity(relayKey);
  return { selfId: id, memberSeed: seed };
}

/** The fingerprint of this device's member key, which an instance shows beside
 *  it while it waits for approval; null where the keychain holds no key. */
export async function ownFingerprint(): Promise<string | null> {
  const { seed } = await deviceIdentity();
  return seed ? fingerprint(memberPublicKey(seed)) : null;
}

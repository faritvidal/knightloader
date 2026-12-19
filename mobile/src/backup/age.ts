import { chacha20poly1305 } from '@noble/ciphers/chacha.js';
import { concatBytes, equalBytes, utf8ToBytes } from '@noble/ciphers/utils.js';
import { hkdf } from '@noble/hashes/hkdf.js';
import { hmac } from '@noble/hashes/hmac.js';
import { scryptAsync } from '@noble/hashes/scrypt.js';
import { sha256 } from '@noble/hashes/sha2.js';
import { base64Decode, base64Encode } from '../api/base64';

// The password form of age (age-encryption.org/v1), as filippo.io/age writes
// it for a scrypt recipient: a header with one scrypt stanza and a MAC, then
// the text in sealed chunks of 64 KiB. A file either side writes, the other
// opens.

const VERSION = 'age-encryption.org/v1';
const CHUNK = 64 * 1024;
const TAG = 16;

/** WORK_FACTOR is what the app locks at, the same as ArrowLoop and BombVault.
 *  Each step doubles the time and the memory scrypt takes, 64 MiB at 16. */
export const WORK_FACTOR = 16;

/** MAX_WORK_FACTOR is the most a file may ask for. A file names its own cost,
 *  and one asking for more could hold the phone for gigabytes. */
export const MAX_WORK_FACTOR = 18;

export class WrongPassword extends Error {
  constructor() {
    super('the password does not open this file');
  }
}

export class DamagedAge extends Error {
  constructor(why: string) {
    super(`this is not an age file the app can open: ${why}`);
  }
}

// age writes base64 without padding and refuses any other spelling of the
// same bytes.
const unpadded = (b: Uint8Array) => base64Encode(Array.from(b)).replace(/=+$/, '');

function decoded(text: string, what: string): Uint8Array {
  const bytes = Uint8Array.from(base64Decode(text));
  if (!/^[A-Za-z0-9+/]*$/.test(text) || unpadded(bytes) !== text) throw new DamagedAge(`${what} is not base64`);
  return bytes;
}

function wrappingKey(password: string, salt: Uint8Array, workFactor: number): Promise<Uint8Array> {
  return scryptAsync(utf8ToBytes(password), concatBytes(utf8ToBytes('age-encryption.org/v1/scrypt'), salt), {
    N: 2 ** workFactor,
    r: 8,
    p: 1,
    dkLen: 32,
  });
}

const headerMac = (fileKey: Uint8Array, header: string) =>
  hmac(sha256, hkdf(sha256, fileKey, undefined, utf8ToBytes('header'), 32), utf8ToBytes(header));

const payloadKey = (fileKey: Uint8Array, nonce: Uint8Array) => hkdf(sha256, fileKey, nonce, utf8ToBytes('payload'), 32);

// An 11-byte counter and a last-chunk flag, so no chunk can be moved, dropped
// or cut off unseen.
function chunkNonce(index: number, last: boolean): Uint8Array {
  const nonce = new Uint8Array(12);
  new DataView(nonce.buffer).setUint32(7, index);
  nonce[11] = last ? 1 : 0;
  return nonce;
}

/** lockAge locks plain to password in age's format, at workFactor. */
export async function lockAge(
  plain: Uint8Array,
  password: string,
  random: (n: number) => Uint8Array,
  workFactor = WORK_FACTOR,
): Promise<Uint8Array> {
  const fileKey = random(16);
  const salt = random(16);
  const wrapped = chacha20poly1305(await wrappingKey(password, salt, workFactor), new Uint8Array(12)).encrypt(fileKey);
  // Sixteen bytes of key and a tag of sixteen make one body line of 43 columns.
  const header = `${VERSION}\n-> scrypt ${unpadded(salt)} ${workFactor}\n${unpadded(wrapped)}\n---`;
  const nonce = random(16);
  const key = payloadKey(fileKey, nonce);
  const count = Math.max(1, Math.ceil(plain.length / CHUNK));
  const chunks = Array.from({ length: count }, (_, i) =>
    chacha20poly1305(key, chunkNonce(i, i === count - 1)).encrypt(plain.subarray(i * CHUNK, (i + 1) * CHUNK)),
  );
  return concatBytes(utf8ToBytes(`${header} ${unpadded(headerMac(fileKey, header))}\n`), nonce, ...chunks);
}

type Header = { workFactor: number; salt: Uint8Array; wrapped: Uint8Array; macStart: number; macLine: string; at: number };

/**
 * readHeader reads the header of a password-locked age file without spending
 * any work on it, and throws DamagedAge for anything openAge would refuse
 * before the password counts, a work factor above MAX_WORK_FACTOR included.
 */
export function readHeader(file: Uint8Array): Header {
  let at = 0;
  const line = (): string => {
    const end = file.indexOf(10, at);
    if (end < 0) throw new DamagedAge('the header ends early');
    const text = String.fromCharCode(...file.subarray(at, end));
    at = end + 1;
    return text;
  };
  if (line() !== VERSION) throw new DamagedAge('the first line is not age');
  const stanza = line().match(/^-> scrypt ([A-Za-z0-9+/]{22}) ([1-9][0-9]?)$/);
  if (!stanza) throw new DamagedAge('the file is not locked with a password alone');
  let body = '';
  for (let part = line(); ; part = line()) {
    body += part;
    if (part.length < 64) break;
  }
  const macStart = at;
  const macLine = line();
  if (!macLine.startsWith('--- ')) throw new DamagedAge('the file is not locked with a password alone');
  const workFactor = Number(stanza[2]);
  if (workFactor > MAX_WORK_FACTOR) throw new DamagedAge(`work factor ${workFactor} is more than ${MAX_WORK_FACTOR}`);
  const salt = decoded(stanza[1], 'the salt');
  const wrapped = decoded(body, 'the key');
  if (wrapped.length !== 32) throw new DamagedAge('the key has the wrong length');
  return { workFactor, salt, wrapped, macStart, macLine, at };
}

/**
 * openAge opens a file lockAge or age wrote with password. It throws
 * WrongPassword when the password does not fit, and DamagedAge for anything
 * else, a file that asks for more work than MAX_WORK_FACTOR included.
 */
export async function openAge(file: Uint8Array, password: string): Promise<Uint8Array> {
  const { workFactor, salt, wrapped, macStart, macLine, at } = readHeader(file);
  const unwrap = chacha20poly1305(await wrappingKey(password, salt, workFactor), new Uint8Array(12));
  let fileKey: Uint8Array;
  try {
    fileKey = unwrap.decrypt(wrapped);
  } catch {
    throw new WrongPassword();
  }
  const header = String.fromCharCode(...file.subarray(0, macStart + 3));
  if (!equalBytes(headerMac(fileKey, header), decoded(macLine.slice(4), 'the mac'))) {
    throw new DamagedAge('the header was changed');
  }

  const nonce = file.subarray(at, at + 16);
  const sealed = file.subarray(at + 16);
  if (nonce.length < 16 || sealed.length < TAG) throw new DamagedAge('the text ends early');
  const key = payloadKey(fileKey, nonce);
  const count = Math.ceil(sealed.length / (CHUNK + TAG));
  const chunks: Uint8Array[] = [];
  for (let i = 0; i < count; i++) {
    const last = i === count - 1;
    const chunk = sealed.subarray(i * (CHUNK + TAG), (i + 1) * (CHUNK + TAG));
    let plain: Uint8Array;
    try {
      plain = chacha20poly1305(key, chunkNonce(i, last)).decrypt(chunk);
    } catch {
      throw new DamagedAge(`chunk ${i} was changed`);
    }
    // age ends on an empty chunk only when the whole text is empty.
    if (last && plain.length === 0 && i > 0) throw new DamagedAge('the text ends on an empty chunk');
    chunks.push(plain);
  }
  return concatBytes(...chunks);
}

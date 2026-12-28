import {
  AESEncryptionKey,
  AESSealedData,
  CryptoDigestAlgorithm,
  aesDecryptAsync,
  digest,
  getRandomBytes,
} from 'expo-crypto';
import TcpSocket from 'react-native-tcp-socket';
import { base64Decode, utf8ToBytes } from '../api/base64';
import { KnightWatch } from '../../modules/watch';
import { request } from '../api/client';
import { currentConnection } from '../api/moved';
import { sealSignedCall } from '../api/relayFrame';
import { fromHex } from '../api/sha256';
import { privateIPv4 } from '../net/localHost';
import type { ServerConnection } from '../api/types';
import { memberOptions } from '../storage/relayIdentity';
import { DialBack } from './dialBack';
import { STREAM_PREFIX, directSignature, readAnswer, type StreamCrypto } from './directStream';

// Where an instance takes direct calls, and where it says which address that
// is (kit/group's DirectPath and hello).
const DIRECT_PATH = '/api/group/call';
const HELLO_PATH = '/kit/group/v1/hello';

// Where an instance is asked to connect to this phone.
const DIAL_PATH = '/connect/dial';

// A piece on the local network comes in well under this, and an address that
// stopped answering should hand the playback to the relay soon.
const CALL_TIMEOUT_MS = 15_000;

// An answer is the bytes asked for, their seals and its heads, and a refusal
// is a sentence in base64 twice over.
const ANSWER_EXTRA = 64 << 10;

// Connecting takes milliseconds there. A container names an address of its own
// that nobody outside its computer reaches, and that should not hold a file up.
const CONNECT_TIMEOUT_MS = 4000;

// The pieces of a stream are opened by Android's own AES-GCM and SHA-256. In
// JavaScript the same work held a film to under 1 MiB/s.
let keyOf: { raw: Uint8Array; key: ReturnType<typeof AESEncryptionKey.import> } | null = null;
const nativeCrypto: StreamCrypto = {
  async open(raw, nonce, aad, sealed) {
    if (keyOf?.raw !== raw) keyOf = { raw, key: AESEncryptionKey.import(raw) };
    return aesDecryptAsync(AESSealedData.fromParts(nonce, sealed, 16), await keyOf.key, { additionalData: aad });
  },
  async sha256(data) {
    return new Uint8Array(await digest(CryptoDigestAlgorithm.SHA256, data));
  },
};

/**
 * StreamBusy is an instance sending as many streams as it may. The piece goes
 * through the relay, and the next one tries the network again.
 */
export class StreamBusy extends Error {}

/** A reader of a file's bytes, from and length as the range route takes them. */
export type RangeReader = (from: number, length: number) => Promise<Uint8Array>;

// One port per instance, however many files it sends.
const dialBacks = new Map<string, DialBack>();

/**
 * directReaders read ranges of task id's file as streams from the instance on
 * this phone's network, the first to be tried first: at the address the
 * instance names, and on a connection the instance makes to this phone, for
 * the desktop app, which takes none. There are none for a connection paired
 * before it kept the peer-auth key and for a peer behind the instance.
 *
 * The call goes over a socket of its own rather than fetch, which Android
 * holds to the app's no-cleartext rule. What travels is sealed and signed as
 * on the relay, so the plain connection shows nobody on the network more than
 * the relay would.
 */
export async function directReaders(saved: ServerConnection, id: string, file: string, base: string): Promise<RangeReader[]> {
  const conn = currentConnection(saved);
  if (base !== '/api' || !conn.peerAuthKey || !conn.relayFrameKey) return [];
  const hello = await request<{ url?: string }>(conn, '', HELLO_PATH).catch(() => null);
  // An instance served under a base path takes direct calls under it too.
  const at = /^http:\/\/([\d.]+)(?::(\d+))?((?:\/[\w.~%-]+)*\/?)$/.exec(hello?.url ?? '');
  const { selfId, memberSeed } = await memberOptions(conn.relayKey);
  if (!memberSeed) return [];
  const frameKey = fromHex(conn.relayFrameKey);
  const peerAuth = fromHex(conn.peerAuthKey);
  const target = conn.instanceId;

  const over = (path: string, host: string, connect: Connect): RangeReader => async (from, length) => {
    const q = new URLSearchParams({ from: String(from), length: String(length) });
    if (file) q.set('file', file);
    const asked = `${STREAM_PREFIX}/api/tasks/${encodeURIComponent(id)}/range?${q.toString()}`;
    const requestId = Array.from(getRandomBytes(16), (b) => b.toString(16).padStart(2, '0')).join('');
    const sealed = sealSignedCall(frameKey, memberSeed, requestId, target, { method: 'GET', path: asked, from: selfId });
    const body = new Uint8Array(utf8ToBytes(JSON.stringify({ requestId, target, sealed })));
    const unix = String(Math.floor(Date.now() / 1000));
    const head =
      `POST ${path} HTTP/1.0\r\nHost: ${host}\r\nContent-Type: application/json\r\n` +
      `Content-Length: ${body.length}\r\nX-Knightloader-Peer: ${selfId}\r\nX-Knightloader-Target: ${target}\r\n` +
      `X-Knightloader-Time: ${unix}\r\nX-Knightloader-Signature: ${directSignature(peerAuth, selfId, unix, body)}\r\n\r\n`;
    const raw = await exchange(connect, head, body, 2 * length + ANSWER_EXTRA);
    if (/^HTTP\/1\.\d 503 /.test(String.fromCharCode(...raw.subarray(0, 16)))) throw new StreamBusy();
    const answer = await readAnswer(raw, { frameKey, requestId, target, sealedCall: base64Decode(sealed) }, nativeCrypto);
    if (answer.status === 503) throw new StreamBusy();
    if (answer.status !== 200) throw new Error(`the instance refused the stream with ${answer.status}`);
    return answer.bytes;
  };

  const readers: RangeReader[] = [];
  if (at && privateIPv4(at[1])) {
    const [, host, port = '80', under] = at;
    readers.push(over(under.replace(/\/$/, '') + DIRECT_PATH, `${host}:${port}`, () => connectTo(host, Number(port))));
  }
  const back = dialBacks.get(target) ?? new DialBack(() => KnightWatch?.lanAddress() ?? null);
  dialBacks.set(target, back);
  const ask = (address: string, token: string) =>
    request(conn, '/api', DIAL_PATH, { method: 'POST', body: JSON.stringify({ address, token }) });
  readers.push(over(DIRECT_PATH, 'phone', () => back.take(ask)));
  return readers;
}

type Socket = ReturnType<typeof TcpSocket.createConnection>;
type Connect = () => Promise<Socket>;

function connectTo(host: string, port: number): Promise<Socket> {
  return new Promise((resolve, reject) => {
    const slow = setTimeout(() => {
      socket.destroy();
      reject(new Error('the instance does not answer on the local network'));
    }, CONNECT_TIMEOUT_MS);
    const socket = TcpSocket.createConnection({ host, port }, () => {
      clearTimeout(slow);
      resolve(socket);
    });
    socket.on('error', (err) => {
      clearTimeout(slow);
      reject(err);
    });
  });
}

/**
 * exchange sends one HTTP/1.0 request and reads the answer until the instance
 * closes. Who sends it shows only in the whole answer, so one longer than most
 * bytes is given up on.
 */
async function exchange(connect: Connect, head: string, body: Uint8Array, most: number): Promise<Uint8Array> {
  const socket = await connect();
  return new Promise((resolve, reject) => {
    const chunks: Uint8Array[] = [];
    let got = 0;
    let timer: ReturnType<typeof setTimeout>;
    const quiet = () => {
      clearTimeout(timer);
      timer = setTimeout(() => {
        socket.destroy();
        reject(new Error('the instance stopped answering on the local network'));
      }, CALL_TIMEOUT_MS);
    };
    quiet();
    socket.on('data', (chunk) => {
      const bytes = typeof chunk === 'string' ? new Uint8Array(utf8ToBytes(chunk)) : new Uint8Array(chunk);
      got += bytes.length;
      if (got > most) {
        clearTimeout(timer);
        socket.destroy();
        reject(new Error('the answer on the local network is longer than what was asked for'));
        return;
      }
      chunks.push(bytes);
      quiet();
    });
    socket.on('error', (err) => {
      clearTimeout(timer);
      reject(err);
    });
    socket.on('close', () => {
      clearTimeout(timer);
      const out = new Uint8Array(got);
      let at = 0;
      for (const c of chunks) {
        out.set(c, at);
        at += c.length;
      }
      resolve(out);
    });
    socket.write(head, 'latin1');
    socket.write(body);
  });
}

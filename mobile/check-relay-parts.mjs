// A relay call takes its answer in parts and waits for each part afresh, a
// late answer on a socket that keeps carrying frames closes nothing, and a
// call its caller gives up on ends there.
//
// A piece of a film over a slow upload takes longer than one call may wait, so
// the phone asks for the answer in parts the way kit/relay's Go client does.
// A call that does run out of time while the socket is plainly alive fails on
// its own instead of taking every other call on that relay down with it, and
// the background watch's limit on one look has to reach the call to mean
// anything.
// src/api/relayClient.ts runs here on a stand-in WebSocket and a clock this
// check moves by hand.
//
// Run by hand and by CI, from mobile/: `node check-relay-parts.mjs`
import { randomBytes } from 'node:crypto';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

let now = 0;
const timers = new Map();
let nextTimer = 0;
const realSetTimeout = globalThis.setTimeout;
globalThis.setTimeout = (f, ms = 0) => {
  timers.set(++nextTimer, { at: now + ms, f });
  return nextTimer;
};
globalThis.clearTimeout = (id) => timers.delete(id);
Date.now = () => now;
const flush = () => new Promise((r) => setImmediate(r));
const advance = async (ms) => {
  const end = now + ms;
  for (;;) {
    const due = [...timers].filter(([, t]) => t.at <= end).sort((a, b) => a[1].at - b[1].at)[0];
    if (!due) break;
    timers.delete(due[0]);
    now = due[1].at;
    due[1].f();
    await flush();
  }
  now = end;
  await flush();
};

const sockets = [];
globalThis.WebSocket = class {
  constructor(url) {
    this.url = url;
    this.sent = [];
    this.closed = false;
    sockets.push(this);
  }
  send(data) {
    this.sent.push(JSON.parse(data));
  }
  close() {
    this.closed = true;
  }
};

const b64 = (bytes) => Buffer.from(bytes).toString('base64');
const { RelayClient } = compile(join(here, 'src', 'api', 'relayClient.ts'), {
  './base64': {
    base64Decode: (s) => [...Buffer.from(s, 'base64')],
    base64Encode: b64,
    bytesToUtf8: (b) => Buffer.from(b).toString('utf8'),
    encodeBody: (s) => Buffer.from(s).toString('base64'),
  },
  'expo-crypto': { getRandomBytes: (n) => new Uint8Array(randomBytes(n)) },
  './memberKey': { memberPublicKey: () => new Uint8Array(32), proveId: () => new Uint8Array(64), verifyResult: () => true },
  './relayFrame': {
    sealCall: () => b64([1]),
    sealSignedCall: () => b64([1]),
    sealIdentity: () => b64([2]),
    sealResult: () => b64([3]),
    openCall: () => null,
    openIdentity: () => null,
    openResult: (_key, _id, sealed) => {
      try {
        return JSON.parse(Buffer.from(sealed, 'base64').toString('utf8'));
      } catch {
        return null;
      }
    },
  },
});

const client = new RelayClient({
  url: 'wss://relay.example/relay/connect',
  key: 'k'.repeat(32),
  frameKey: new Uint8Array(32),
  selfId: 'phone-1',
  memberSeed: null,
  selfName: () => 'Phone',
});
client.start();
const socket = sockets[0];
socket.onopen();
socket.onmessage({ data: JSON.stringify({ type: 'challenge', data: { nonce: b64(new Uint8Array(32)) } }) });
await flush();

const sealedAnswer = (status, body) =>
  Buffer.from(JSON.stringify({ status, body: b64(Buffer.from(body)) }));
const deliver = (data) => socket.onmessage({ data: JSON.stringify({ type: 'proxy-response', data }) });

const film = 'x'.repeat(3000);
const piece = client.proxy('instance-1', 'GET', '/api/tasks/1/file').then(
  (r) => [r.status, r.body.length],
  (e) => e.message,
);
await flush();
const asked = socket.sent.findLast((f) => f.type === 'proxy-request');
expect('the call asks for its answer in parts', asked.data.framing, 1);

const whole = sealedAnswer(206, film);
const cut = [whole.subarray(0, 1500), whole.subarray(1500, 3000), whole.subarray(3000)];
for (const [i, part] of cut.entries()) {
  await advance(10_000);
  deliver({ requestId: asked.data.requestId, sealed: b64(part), part: i, parts: cut.length });
}
expect('an answer in parts slower than one wait is read whole', await piece, [206, film.length]);
expect('and the socket stays open', [socket.closed, client.isConnected()], [false, true]);

const mixed = client.proxy('instance-1', 'GET', '/api/tasks').then(() => 'answered', () => 'failed');
await flush();
const second = socket.sent.findLast((f) => f.type === 'proxy-request');
deliver({ requestId: second.data.requestId, sealed: b64(cut[1]), part: 1, parts: 3 });
expect('a part out of order fails the call', await mixed, 'failed');

let late = null;
client.proxy('instance-2', 'GET', '/api/tasks').catch((e) => (late = e.message));
await flush();
await advance(5_000);
socket.onmessage({ data: JSON.stringify({ type: 'presence', data: { instanceId: 'instance-3', online: true } }) });
await advance(10_000);
expect('a call nobody answers still fails', typeof late, 'string');
expect('but a socket that carried frames meanwhile stays open', [socket.closed, client.isConnected()], [false, true]);

const giveUp = new AbortController();
let dropped = null;
client.proxy('instance-2', 'GET', '/api/speed', undefined, giveUp.signal).catch((e) => (dropped = e.message));
await flush();
await advance(5_000);
giveUp.abort();
await flush();
expect('a call its caller gives up on fails at once', typeof dropped, 'string');
expect('without closing the socket', [socket.closed, client.isConnected()], [false, true]);
const already = new AbortController();
already.abort();
const before = socket.sent.length;
const refused = await client.proxy('instance-2', 'GET', '/api/speed', undefined, already.signal).then(() => 'sent', () => 'refused');
expect('a call given up before it went out is never sent', [refused, socket.sent.length], ['refused', before]);

client.close();
globalThis.setTimeout = realSetTimeout;

if (problems.length) {
  console.error('A relay answer in parts:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('Relay parts: an answer in parts is read whole, each part waits afresh, a live socket outlasts a late call, and a call given up on ends.');

/**
 * Where the relay socket lives (relay-offscreen.js, offscreen.js,
 * relay-socket.js).
 *
 *   1. In Chromium's service worker a session never opens a WebSocket itself.
 *      The socket runs in a worker of the offscreen document, and frames pass
 *      through a port both ways.
 *   2. The offscreen document is created for the socket and closed again once
 *      the session ends and the clipboard watch does not need it.
 *   3. A socket that fails before it opens ends the session as unreachable,
 *      and the document still closes.
 *   4. Pages and Firefox's event page open the WebSocket directly.
 *   5. The document hands each port to its own worker, ends the worker when
 *      the port goes, and reads the clipboard only while the watch is on.
 *   6. The worker turns socket events into messages and messages into sends.
 *
 * Run by CI and by hand: `node extension/check-relay-socket.mjs`.
 */
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const source = (f) => readFileSync(join(here, 'src', f), 'utf8');
const problems = [];
const fail = (why) => problems.push(why);
const tick = () => new Promise((r) => setTimeout(r, 0));
const until = async (what, ok) => {
  for (let i = 0; i < 200; i++) {
    if (ok()) return true;
    await new Promise((r) => setTimeout(r, 5));
  }
  fail(`timed out waiting for ${what}`);
  return false;
};

/** A port pair end, the way chrome.runtime.Port behaves between contexts. */
function portPair(name) {
  // Like a real port, what arrives before the first listener waits for it.
  const make = () => ({ name, msg: [], disc: [], peer: null, gone: false, queued: [] });
  const a = make();
  const b = make();
  a.peer = b;
  b.peer = a;
  const api = (end) => ({
    name,
    postMessage(m) {
      if (end.gone) throw new Error('Attempting to use a disconnected port object');
      const copy = structuredClone(m);
      queueMicrotask(() => (end.peer.msg.length ? end.peer.msg.forEach((f) => f(copy)) : end.peer.queued.push(copy)));
    },
    disconnect() {
      if (end.gone) return;
      end.gone = true;
      end.peer.gone = true;
      queueMicrotask(() => end.peer.disc.forEach((f) => f()));
    },
    onMessage: {
      addListener: (f) => {
        end.msg.push(f);
        for (const m of end.queued.splice(0)) f(m);
      },
    },
    onDisconnect: { addListener: (f) => end.disc.push(f) },
  });
  return [api(a), api(b), a, b];
}

/** A Chromium service worker with relay.js and relay-offscreen.js loaded. The
 *  test plays the offscreen document's side of every port. */
function serviceWorker({ clipOn = false } = {}) {
  const docs = { created: 0, closed: 0, open: false, reasons: null };
  const ports = [];
  const ctx = vm.createContext({
    console,
    setTimeout,
    clearTimeout,
    queueMicrotask,
    structuredClone,
    crypto: globalThis.crypto,
    TextEncoder,
    TextDecoder,
    btoa,
    atob,
    WebSocket: class {
      constructor() {
        fail('the service worker opened a WebSocket itself');
        throw new Error('no WebSocket here');
      }
    },
    clipState: async () => ({ on: clipOn }),
    chrome: {
      offscreen: {
        async createDocument(opts) {
          if (docs.open) throw new Error('Only a single offscreen document may be created.');
          docs.open = true;
          docs.created++;
          docs.reasons = opts.reasons;
        },
        async closeDocument() {
          if (!docs.open) throw new Error('No current offscreen document.');
          docs.open = false;
          docs.closed++;
        },
      },
      runtime: {
        connect({ name }) {
          const [mine, theirs] = portPair(name);
          ports.push({ name, port: theirs, docOpen: docs.open });
          return mine;
        },
      },
    },
  });
  for (const f of ['relay.js', 'relay-offscreen.js']) vm.runInContext(source(f), ctx, { filename: f });
  return { ctx, docs, ports };
}

// 1 and 2: a session in the service worker goes through the document.
{
  const { ctx, docs, ports } = serviceWorker();
  if (vm.runInContext('typeof relaySocketBridge', ctx) !== 'function') fail('relay-offscreen.js does not define relaySocketBridge in a service worker with offscreen');
  const key = crypto.getRandomValues(new Uint8Array(32));
  const frameKey = crypto.getRandomValues(new Uint8Array(32));
  const sent = [];
  const session = vm.runInContext('relaySession', ctx)(
    { url: 'wss://relay.example/relay/connect', key, frameKey, selfId: 'browser-1', selfName: 'Test' },
    async ({ siblings }) => `done with ${siblings.length}`,
  );
  let outcome;
  session.then((v) => (outcome = { v }), (e) => (outcome = { e }));
  await until('the port to the document', () => ports.length === 1);
  const doc = ports[0];
  if (doc && !doc.docOpen) fail('the port was opened before the offscreen document existed');
  if (doc && doc.name !== 'knightloader-relay-socket') fail(`port name ${doc.name}`);
  if (docs.reasons && !docs.reasons.includes('WORKERS')) fail(`document reasons ${JSON.stringify(docs.reasons)} leave out WORKERS`);
  let asked = null;
  let disconnected = false;
  doc?.port.onMessage.addListener((m) => {
    if (m.url) asked = m.url;
    if (typeof m.send === 'string') sent.push(JSON.parse(m.send));
  });
  doc?.port.onDisconnect.addListener(() => (disconnected = true));
  await until('the socket address', () => asked);
  if (asked !== 'wss://relay.example/relay/connect') fail(`the document was asked for ${asked}`);
  doc?.port.postMessage({ open: true });
  await until('the hello frame', () => sent.some((f) => f.type === 'hello'));
  await until('the session to end', () => outcome);
  if (outcome?.e) fail(`the session failed: ${outcome.e.message}`);
  else if (outcome?.v !== 'done with 0') fail(`the session returned ${outcome?.v}`);
  await until('the port to close', () => disconnected);
  await until('the document to close', () => docs.closed === 1);
  if (docs.created !== 1) fail(`the document was created ${docs.created} times`);
}

// 2: the clipboard watch keeps the document.
{
  const { ctx, docs, ports } = serviceWorker({ clipOn: true });
  const socket = vm.runInContext('relaySocketBridge', ctx)('wss://relay.example/relay/connect');
  await until('the port to the document', () => ports.length === 1);
  socket.close();
  await tick();
  await new Promise((r) => setTimeout(r, 20));
  if (docs.closed) fail('the document closed while the clipboard watch needs it');
}

// 3: a socket that fails before it opens.
{
  const { ctx, docs, ports } = serviceWorker();
  const key = crypto.getRandomValues(new Uint8Array(32));
  const frameKey = crypto.getRandomValues(new Uint8Array(32));
  let outcome;
  vm.runInContext('relaySession', ctx)({ url: 'wss://relay.example/relay/connect', key, frameKey, selfId: 'b', selfName: 'T' }, async () => 'never')
    .then((v) => (outcome = { v }), (e) => (outcome = { e }));
  await until('the port to the document', () => ports.length === 1);
  ports[0]?.port.postMessage({ closed: true, error: true });
  await until('the session to end', () => outcome);
  if (!outcome?.e) fail('a socket that failed before opening still ran the session');
  else if (outcome.e.code !== 'relay-unreachable') fail(`a failed socket ended with code ${outcome.e.code}`);
  await until('the document to close', () => docs.closed === 1);
}

// 4: pages and Firefox open the socket themselves.
{
  const opened = [];
  const ctx = vm.createContext({
    setTimeout,
    clearTimeout,
    crypto: globalThis.crypto,
    TextEncoder,
    TextDecoder,
    btoa,
    atob,
    WebSocket: class {
      constructor(url) {
        opened.push(url);
        queueMicrotask(() => this.onerror?.());
      }
      close() {}
    },
    chrome: { runtime: {} },
  });
  for (const f of ['relay.js', 'relay-offscreen.js']) vm.runInContext(source(f), ctx, { filename: f });
  const key = crypto.getRandomValues(new Uint8Array(32));
  await vm
    .runInContext('relaySession', ctx)({ url: 'wss://relay.example/relay/connect', key, frameKey: null, selfId: 'b', selfName: 'T' }, async () => null)
    .catch(() => {});
  if (opened.join() !== 'wss://relay.example/relay/connect') fail(`without offscreen the page opened ${JSON.stringify(opened)}`);
}

// 5: the document's side.
{
  const workers = [];
  const connects = [];
  const messages = [];
  const polls = { started: 0, stopped: 0 };
  let ready = null;
  const ctx = vm.createContext({
    queueMicrotask,
    structuredClone,
    Worker: class {
      constructor(url) {
        this.url = url;
        this.got = [];
        this.terminated = false;
        workers.push(this);
      }
      postMessage(m) {
        this.got.push(structuredClone(m));
      }
      terminate() {
        this.terminated = true;
      }
    },
    startClipPoller: () => {
      polls.started++;
      return () => polls.stopped++;
    },
    chrome: {
      runtime: {
        onConnect: { addListener: (f) => connects.push(f) },
        onMessage: { addListener: (f) => messages.push(f) },
        sendMessage: async (m) => {
          ready = m;
          return { clip: false };
        },
      },
    },
  });
  vm.runInContext(source('offscreen.js'), ctx, { filename: 'offscreen.js' });
  await tick();
  if (ready?.type !== 'knightloader-offscreen-ready') fail(`the document announced itself with ${JSON.stringify(ready)}`);
  if (polls.started) fail('the document read the clipboard while the watch is off');
  messages.forEach((f) => f({ type: 'knightloader-clip-switch', on: true }, { id: 'test' }, () => {}));
  if (polls.started !== 1) fail('the clipboard switch did not start the reader');
  messages.forEach((f) => f({ type: 'knightloader-clip-switch', on: false }, { id: 'test' }, () => {}));
  if (polls.stopped !== 1) fail('the clipboard switch did not stop the reader');

  const [sw, doc] = portPair('knightloader-relay-socket');
  const back = [];
  sw.onMessage.addListener((m) => back.push(m));
  connects.forEach((f) => f(doc));
  sw.postMessage({ url: 'wss://relay.example/relay/connect' });
  await tick();
  const w = workers[0];
  if (!w) fail('no worker for the socket');
  else {
    if (!/relay-socket\.js$/.test(w.url)) fail(`the worker runs ${w.url}`);
    if (w.got[0]?.url !== 'wss://relay.example/relay/connect') fail(`the worker was told ${JSON.stringify(w.got[0])}`);
    w.onmessage?.({ data: { open: true } });
    await tick();
    if (!back.some((m) => m.open)) fail('the opened socket did not reach the service worker');
    sw.postMessage({ send: '{"type":"hello"}' });
    await tick();
    if (w.got[1]?.send !== '{"type":"hello"}') fail('a frame from the service worker did not reach the worker');
    sw.disconnect();
    await tick();
    if (!w.terminated) fail('the worker outlived its port');
  }
  const [, other] = portPair('something-else');
  connects.forEach((f) => f(other));
  if (workers.length !== 1) fail('the document took a port that is not a relay socket');
}

// 6: the worker.
{
  const posted = [];
  const sockets = [];
  const ctx = vm.createContext({
    postMessage: (m) => posted.push(m),
    WebSocket: class {
      constructor(url) {
        this.url = url;
        this.sent = [];
        sockets.push(this);
      }
      send(d) {
        this.sent.push(d);
      }
      close() {}
    },
  });
  vm.runInContext(source('relay-socket.js'), ctx, { filename: 'relay-socket.js' });
  const onmessage = vm.runInContext('onmessage', ctx);
  onmessage({ data: { url: 'wss://relay.example/relay/connect' } });
  const ws = sockets[0];
  if (ws?.url !== 'wss://relay.example/relay/connect') fail('the worker did not open the socket');
  else {
    ws.onopen?.();
    ws.onmessage?.({ data: 'frame' });
    onmessage({ data: { send: 'out' } });
    ws.onerror?.();
    ws.onclose?.();
    if (!posted.some((m) => m.open)) fail('the worker did not report the open socket');
    if (!posted.some((m) => m.message === 'frame')) fail('the worker did not pass a frame on');
    if (ws.sent[0] !== 'out') fail('the worker did not send a frame');
    if (!posted.some((m) => m.closed && m.error)) fail('the worker did not report the failed socket');
  }
}

if (problems.length) {
  console.error(problems.map((p) => `- ${p}`).join('\n'));
  process.exit(1);
}
console.log('relay socket: ok');

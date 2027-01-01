/**
 * The clipboard watch (src/clipwatch.js and its part of background.js).
 *
 *   1. The link rule is the web interface's (LOOKS_LIKE_A_LINK in
 *      web/src/lib/clipboardWatch.ts), so a copied text counts as a link in
 *      both places or in neither.
 *   2. Only the links of a copied text are handed on, never the rest of it.
 *   3. The poller treats what is on the clipboard when it starts as old, sends
 *      a changed text once, ignores text without links, and stops after three
 *      failed reads in a row.
 *   4. The background sends links only from an extension page, pulls them out
 *      of the message again, sends them to the default instance, puts the
 *      links it holds back to the user in the popup, and switches the watch
 *      off when a renewal says another device asked it to stop.
 *   5. A new start of the background leaves the renewal alarm as it runs.
 *   6. Click'n'Load and the popup's collector take the links the watch takes.
 *      Click'n'Load leaves magnets out, splits on control bytes and starts a
 *      link at its scheme, as splitLinks in internal/cnl does.
 *
 * Run by CI and by hand: `node extension/check-clipwatch.mjs`.
 */
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];
const fail = (why) => problems.push(why);
const source = (f) => readFileSync(join(here, 'src', f), 'utf8');

function context(extra = {}) {
  const ctx = vm.createContext({ setTimeout, clearTimeout, console, crypto: globalThis.crypto, ...extra });
  vm.runInContext(source('clipwatch.js'), ctx, { filename: 'clipwatch.js' });
  return ctx;
}

// 1. One rule in both places.
{
  const web = readFileSync(join(here, '..', 'web', 'src', 'lib', 'clipboardWatch.ts'), 'utf8');
  const webRule = web.match(/const LOOKS_LIKE_A_LINK = (\/.*\/[a-z]*);/)?.[1];
  const extRule = source('clipwatch.js').match(/const CLIP_LINK_RULE = (\/.*\/[a-z]*);/)?.[1];
  if (!webRule || !extRule) fail('could not find the link rule in clipboardWatch.ts or clipwatch.js');
  else if (webRule !== extRule) fail(`the extension's link rule ${extRule} differs from the web interface's ${webRule}`);
}

// 2. Only the links.
{
  const ctx = context();
  const clipLinks = vm.runInContext('clipLinks', ctx);
  const cases = [
    ['my password is hunter2', ''],
    ['https://files.example/a.zip', 'https://files.example/a.zip'],
    ['see https://files.example/a.zip and\nmagnet:?xt=urn:btih:abc too', 'https://files.example/a.zip\nmagnet:?xt=urn:btih:abc'],
    ['notes ftp://host/file secret words', 'ftp://host/file'],
    ['xhttps://glued.example', ''],
  ];
  for (const [text, want] of cases) {
    const got = clipLinks(text);
    if (got !== want) fail(`clipLinks(${JSON.stringify(text)}) = ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
  }
}

// 3. The poller.
{
  const ctx = context();
  const start = vm.runInContext('startClipPoller', ctx);
  const reads = ['https://old.example/x', 'https://old.example/x', 'just words', 'https://new.example/y', 'https://new.example/y'];
  const sent = [];
  let refused = false;
  const queue = [...reads];
  const stop = start({
    remembered: null,
    onLinks: (l) => sent.push(l),
    onSeen: () => {},
    onRefused: () => (refused = true),
    read: async () => {
      if (queue.length) return queue.shift();
      throw new Error('denied');
    },
  });
  // Five reads and three refusals take about ten seconds at the poller's pace.
  const deadline = Date.now() + 15000;
  while (!refused && Date.now() < deadline) await new Promise((r) => setTimeout(r, 100));
  stop();
  if (sent.join('|') !== 'https://new.example/y') fail(`the poller sent ${JSON.stringify(sent)}, want only the new link, once`);
  if (!refused) fail('three failed reads in a row did not end the watch');
}

// A remembered hash makes a text copied while the reader was gone count as new.
{
  const ctx = context();
  const start = vm.runInContext('startClipPoller', ctx);
  const hash = vm.runInContext('clipHash', ctx);
  const sent = [];
  const stop = start({
    remembered: hash('older text'),
    onLinks: (l) => sent.push(l),
    onSeen: () => {},
    onRefused: () => {},
    read: async () => 'https://while-asleep.example/z',
  });
  await new Promise((r) => setTimeout(r, 50));
  stop();
  if (sent.join('|') !== 'https://while-asleep.example/z') fail(`after a restart the poller sent ${JSON.stringify(sent)}, want the link copied in between`);
}

// 4. The background.
function event() {
  const listeners = [];
  return { addListener: (f) => listeners.push(f), listeners };
}

const TARGET = 'a'.repeat(40);

function background({ stopAnswer = false, answer = '[]', alarms = new Map(), firefox = false } = {}) {
  const store = { clipWatch: true, clipWatcherId: 'ext-test' };
  const session = {};
  const calls = [];
  const chrome = {
    runtime: { onInstalled: event(), onMessage: event(), onStartup: event(), onConnect: event(), getURL: (p) => `chrome-extension://test/${p}`, getManifest: () => ({}), sendMessage: async () => {} },
    storage: {
      onChanged: event(),
      local: {
        get: async (keys) => {
          const list = Array.isArray(keys) ? keys : [keys];
          return Object.fromEntries(list.filter((k) => k in store).map((k) => [k, store[k]]));
        },
        set: async (o) => Object.assign(store, o),
        remove: async () => {},
      },
      session: {
        get: async (k) => Object.fromEntries([].concat(k).filter((x) => x in session).map((x) => [x, session[x]])),
        set: async (o) => void Object.assign(session, o),
        remove: async (k) => { for (const x of [].concat(k)) delete session[x]; },
      },
    },
    permissions: { onAdded: event(), onRemoved: event(), contains: async (p) => !!p?.permissions?.includes('clipboardRead') },
    action: { setBadgeText() {}, setBadgeBackgroundColor() {}, setTitle() {} },
    scripting: { getRegisteredContentScripts: async () => [], registerContentScripts: async () => {}, unregisterContentScripts: async () => {} },
    declarativeNetRequest: { updateEnabledRulesets: async () => {} },
    offscreen: { createDocument: async () => {}, closeDocument: async () => {} },
    alarms: {
      get: async (name) => alarms.get(name),
      create: (name, info) => alarms.set(name, { name, ...info, created: (alarms.get(name)?.created ?? 0) + 1 }),
      clear: async (name) => alarms.delete(name),
      onAlarm: event(),
    },
  };
  const ctx = vm.createContext({
    chrome, setTimeout, clearTimeout, console: { log() {}, warn() {}, error() {} }, crypto: globalThis.crypto,
    TextEncoder, TextDecoder, URL, navigator: { language: 'en', languages: ['en'], userAgent: 'Mozilla/5.0 (Windows NT 10.0) Firefox/140.0' },
    btoa: (s) => Buffer.from(s, 'binary').toString('base64'), atob: (s) => Buffer.from(s, 'base64').toString('binary'),
    indexedDB: {}, WebSocket: class {},
  });
  if (firefox) delete chrome.offscreen;
  const manifest = JSON.parse(source('manifest.json'));
  for (const f of manifest.background.scripts) vm.runInContext(source(f), ctx, { filename: f });
  // The relay is replaced by one instance that records what it is asked.
  ctx.withGroup = async (work) =>
    work({
      siblings: [{ instanceId: TARGET, name: 'NAS' }],
      call: async (target, method, path, body) => {
        calls.push({ target, method, path, body });
        if (method === 'PUT') return { status: 200, body: JSON.stringify({ stop: stopAnswer }) };
        return { status: 200, body: answer };
      },
    });
  ctx.readDefaultTarget = async () => '';
  return { ctx, chrome, store, session, calls };
}

{
  const { chrome, calls } = background();
  const send = (msg, url) => {
    for (const f of chrome.runtime.onMessage.listeners) f(msg, { url }, () => {});
  };
  send({ type: 'knightloader-clip', links: 'https://files.example/a' }, 'https://evil.example/');
  await new Promise((r) => setTimeout(r, 30));
  if (calls.some((c) => c.path === '/api/links')) fail('a website could make the extension send links as if they were copied');

  send({ type: 'knightloader-clip', links: 'top secret https://files.example/a more secrets' }, 'chrome-extension://test/offscreen.html');
  await new Promise((r) => setTimeout(r, 30));
  const sent = calls.find((c) => c.path === '/api/links');
  if (!sent) fail('links from the offscreen document were not sent');
  else {
    if (sent.target !== TARGET) fail(`copied links went to ${sent.target}, want the default instance`);
    const body = JSON.parse(sent.body);
    if (body.links !== 'https://files.example/a') fail(`the instance received ${JSON.stringify(body.links)}, want the link alone`);
    if (body.clipboard !== true) fail('the instance is not told that nobody was asked about the copied link');
  }
}

// Links the instance holds back wait in the popup, and a yes sends them as the
// user's own.
{
  const magnet = 'magnet:?xt=urn:btih:abc';
  const { ctx, chrome, session, calls } = background({ answer: JSON.stringify({ tasks: [], listed: [], opening: [], held: [magnet] }) });
  let opened = 0;
  let raised = 0;
  chrome.action.openPopup = async () => {
    opened++;
    throw new Error('no focused window');
  };
  chrome.windows = { getAll: async () => [], update: async () => raised++ };
  await vm.runInContext('deliverClip', ctx)(magnet);
  const parked = session.pendingSend;
  if (parked?.origin !== 'clip' || parked.payload.text !== magnet || parked.siblings?.[0]?.instanceId !== TARGET) fail(`a link held back was parked as ${JSON.stringify(parked)}`);
  if (opened !== 1 || raised !== 0) fail(`the popup was opened ${opened} times and a window raised ${raised} times, want the popup tried once and no window raised`);
  await vm.runInContext('deliver', ctx)(TARGET, parked?.payload ?? {});
  const body = JSON.parse(calls.at(-1)?.body ?? '{}');
  if (body.links !== magnet || body.clipboard || body.origin) fail(`after a yes the instance received ${JSON.stringify(body)}, want the link as the user's own paste`);
}

// The offscreen document asks on load whether to read the clipboard, since it
// may have been opened for a relay socket alone.
{
  const { chrome, store } = background();
  const ask = () =>
    new Promise((resolve) => {
      for (const f of chrome.runtime.onMessage.listeners) f({ type: 'knightloader-offscreen-ready' }, { url: 'chrome-extension://test/offscreen.html' }, resolve);
      setTimeout(() => resolve('no answer'), 50);
    });
  store.clipWatch = false;
  const off = await ask();
  store.clipWatch = true;
  const on = await ask();
  if (off?.clip !== false || on?.clip !== true) fail(`the offscreen document was told ${JSON.stringify(off)} with the watch off and ${JSON.stringify(on)} with it on`);
}

{
  const { ctx, store, calls } = background({ stopAnswer: true });
  await vm.runInContext('renewClipLease', ctx)();
  const put = calls.find((c) => c.method === 'PUT');
  if (!put || put.path !== '/api/clipboard-watchers/ext-test') fail(`the lease was renewed at ${put?.path}, want /api/clipboard-watchers/ext-test`);
  else if (JSON.parse(put.body).kind !== 'extension' || JSON.parse(put.body).name !== 'Firefox, Windows') fail(`the lease says ${put.body}, want kind extension and name "Firefox, Windows"`);
  if (store.clipWatch !== false || store.clipNotice !== 'stopped') fail('a renewal answered with stop left the watch on or did not say why');
}


// In Firefox the event page reads the clipboard itself. Switched off and on
// again, the watch treats what is on the clipboard then as old, as a first
// start does, so nothing copied while it was off is sent.
{
  const { ctx, store } = background({ firefox: true });
  ctx.document = {};
  const starts = [];
  ctx.startClipPoller = (opts) => {
    starts.push(opts);
    return () => {};
  };
  const apply = vm.runInContext('applyClip', ctx);
  await apply();
  starts.at(-1)?.onSeen('hash-of-a-link-copied-while-on');
  await new Promise((r) => setTimeout(r, 10));
  store.clipWatch = false;
  await apply();
  store.clipWatch = true;
  await apply();
  if (starts.length !== 2) fail(`switching the watch off and on started the Firefox reader ${starts.length} times, want twice`);
  else if (starts[1].remembered !== null) fail(`switched on again, the Firefox reader remembers ${JSON.stringify(starts[1].remembered)} from before it went off, so a link copied in between is sent`);
}

// Leaving the group, or being removed from it, ends the watch with it, so no
// copied link fails against a group that is gone or goes to the next one
// joined without the check switching it on makes.
{
  const { ctx, store } = background();
  await vm.runInContext('forgetGroup', ctx)();
  if (store.clipWatch !== false) fail('the clipboard watch stays on after the browser left its group');
  if (store.clipNotice !== 'noGroup') fail(`after leaving the group the watch's notice reads ${JSON.stringify(store.clipNotice)}, want "noGroup"`);
}

// Switched off, the watch gives the clipboard back to the browser.
{
  const { chrome, store } = background();
  const removed = [];
  chrome.permissions.remove = async (p) => void removed.push(...(p.permissions ?? []));
  store.clipWatch = false;
  for (const f of chrome.storage.onChanged.listeners) f({ clipWatch: { newValue: false } }, 'local');
  await new Promise((r) => setTimeout(r, 10));
  if (removed.join() !== 'clipboardRead') fail(`switching the watch off gave back ${JSON.stringify(removed)}, want clipboardRead`);
}

// A browser can hold the clipboard with the watch off. An update gives it back
// there, and leaves it to a watch that is on.
for (const on of [false, true]) {
  const { chrome, store } = background();
  const removed = [];
  chrome.permissions.remove = async (p) => void removed.push(...(p.permissions ?? []));
  Object.assign(store, { clipWatch: on, cnlEnabled: false });
  for (const f of chrome.runtime.onInstalled.listeners) f({ reason: 'update' });
  await new Promise((r) => setTimeout(r, 10));
  if (removed.join() !== (on ? '' : 'clipboardRead')) fail(`an update with the watch ${on ? 'on' : 'off'} gave back ${JSON.stringify(removed)}`);
}

// The browser starts the background again and again, often more than once a
// minute. Each start must leave the renewal alarm running, not set it back.
{
  const alarms = new Map();
  for (let start = 0; start < 3; start++) {
    background({ alarms });
    await new Promise((r) => setTimeout(r, 30));
  }
  const made = alarms.get('knightloader-clip')?.created ?? 0;
  if (made !== 1) fail(`three starts of the background created the renewal alarm ${made} times, want once`);
}

// 6. Click'n'Load and the popup's collector.
{
  const ctx = context();
  vm.runInContext(source('cnl.js'), ctx, { filename: 'cnl.js' });
  const popup = source('popup.js');
  const linksIn = popup.match(/function linksIn\([\s\S]*?\n}\n/)?.[0];
  if (!linksIn) fail('could not find linksIn in popup.js');
  else vm.runInContext(linksIn, ctx, { filename: 'popup.js' });
  const own = ['https://a.example/1', 'ftp://h/2', 'ftps://h/3', 'sftp://h/4', 'webdav://h/5', 'webdavs://h/6', 'HTTP://h/7'];
  const magnet = 'magnet:?xt=urn:btih:abc';
  const text = `${own.slice(0, 3).join(' ')}\n${own.slice(3).join('\t')} ${magnet} notes xhttps://glued.example ftp://h/2`;
  const cnl = vm.runInContext('splitCnlLinks', ctx)(text);
  const cnlWant = [...own, 'https://glued.example', 'ftp://h/2'];
  if (cnl.join('|') !== cnlWant.join('|')) fail(`splitCnlLinks kept ${JSON.stringify(cnl)}, want ${JSON.stringify(cnlWant)}`);
  // The instance ends a link at a character no address holds and finds a magnet behind it.
  const glued = 'https://h.example/x"magnet:?xt=urn:btih:abc https://h.example/y|zmagnet:?xt=urn:btih:abc https://h.example/?u=magnet:?xt=1 https://h.example/a|b';
  const cut = vm.runInContext('splitCnlLinks', ctx)(glued);
  if (cut.join(' ') !== 'https://h.example/x https://h.example/y https://h.example/?u=magnet:?xt=1 https://h.example/a|b') fail(`splitCnlLinks kept ${JSON.stringify(cut)} of links with a magnet glued behind them`);
  const parts = ['https://h.example/f.part1.rar', 'https://h.example/f.part2.rar', 'https://h.example/f.part3.rar'];
  const noisy = `éQ7�œk${parts[0]}\r\n${parts[1]}`;
  const fromNoise = vm.runInContext('splitCnlLinks', ctx)(noisy);
  if (fromNoise.join('|') !== parts.slice(0, 2).join('|')) fail(`splitCnlLinks kept ${JSON.stringify(fromNoise)} from a plaintext led by an IV block, want ${JSON.stringify(parts.slice(0, 2))}`);
  const padded = `\x00\x00\x00${parts[0]}\r\n\x01${parts[1]}\x00\x1f${parts[2]}`;
  const split = vm.runInContext('splitCnlLinks', ctx)(padded);
  if (split.join('|') !== parts.join('|')) fail(`splitCnlLinks kept ${JSON.stringify(split)} from links set apart by control bytes, want ${JSON.stringify(parts)}`);
  if (linksIn) {
    const got = vm.runInContext('linksIn', ctx)(text);
    const want = [...own, magnet];
    if (got.join('|') !== want.join('|')) fail(`the collector kept ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
  }
}

if (problems.length) {
  for (const p of problems) console.error(`- ${p}`);
  console.error(`${problems.length} problem(s)`);
  process.exit(1);
}
console.log("ok: one link rule in both places, only links leave, the poller sends each new link once and gives up after refusals, only extension pages can send, a stop from elsewhere switches the watch off, a restart of the background keeps the renewal alarm, Click'n'Load and the collector take the watch's links");

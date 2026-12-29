/**
 * Runs the background scripts against a stubbed `chrome`.
 *
 *   1. Without the context-menu API (Firefox for Android has none) the scripts
 *      still load, register their listeners and survive install and a
 *      language change. A top-level contextMenus call would stop the file
 *      before the message listener and lose every popup send.
 *   2. The jdcheck.js ruleset follows the Click'n'Load scripts both ways and
 *      goes off when the scripting call fails, so a site never shows a button
 *      nothing catches. An update or a browser start applies the stored state
 *      again, since an update resets a ruleset's state.
 *   3. The phrase stays out of storage.local, which content scripts can read:
 *      it is written to the extension's IndexedDB, one found in storage.local
 *      moves there, and leaving the group deletes it. Every relay session
 *      joins under an id of its own, so two at once do not knock each other
 *      off, while the group knows the browser by one member id until it
 *      leaves. Only an extension page can pick a send's target. A browser
 *      that refuses the extension IndexedDB, or lets it be read but not
 *      written, keeps the phrase and the member key in storage.local instead,
 *      so the group still works there.
 *   4. Click'n'Load runs only with the optional site access: wanted without it
 *      stays off, granting or withdrawing it switches the scripts, the grant
 *      and the stored switch arriving together register nothing twice, and an
 *      update that finds the access missing opens the page that asks for it.
 *   5. When a site's helper window holds the focus, the popup opens in the
 *      browser window showing the same site, not in the helper.
 *   6. A group that moved into a fortress takes the browser along: the
 *      instance it sends to hands over the keys of the pairing there, which
 *      take the place of the words, and words entered later take theirs.
 */
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const manifest = JSON.parse(readFileSync(join(here, 'src', 'manifest.json'), 'utf8'));
const problems = [];
const fail = (why) => problems.push(why);

function event() {
  const listeners = [];
  return { addListener: (f) => listeners.push(f), listeners };
}

/**
 * fakeIndexedDB holds object stores in memory and answers the part of the API
 * group.js uses: open with an upgrade, one store per transaction, get, put and
 * delete. Transactions run one after another, as two over the same store do in
 * a browser, and one completes once its last request, including any made from
 * an onsuccess, has run.
 */
function fakeIndexedDB({ refuseWrites = false } = {}) {
  const stores = new Map();
  const later = (f) => setTimeout(f, 0);
  let previous = Promise.resolve();
  const indexedDB = {
    open() {
      const req = {};
      later(() => {
        const db = {
          createObjectStore: (name) => stores.set(name, new Map()),
          transaction: (name, mode) => {
            if (refuseWrites && mode === 'readwrite') {
              throw new DOMException('A mutation operation was attempted on a database that did not allow mutations.', 'InvalidStateError');
            }
            const data = stores.get(name);
            const tx = {};
            const start = previous;
            let finish;
            previous = new Promise((r) => (finish = r));
            let pending = 0;
            const run = (fn) => {
              const r = {};
              pending++;
              start.then(() =>
                later(() => {
                  r.result = fn();
                  r.onsuccess?.();
                  if (--pending === 0) {
                    later(() => {
                      finish();
                      tx.oncomplete?.();
                    });
                  }
                }),
              );
              return r;
            };
            tx.objectStore = () => ({
              get: (k) => run(() => data.get(k)),
              put: (v, k) => run(() => data.set(k, v)),
              delete: (k) => run(() => data.delete(k)),
            });
            return tx;
          },
          close() {},
        };
        req.result = db;
        if (stores.size === 0) req.onupgradeneeded?.();
        req.onsuccess?.();
      });
      return req;
    },
  };
  return { indexedDB, stores };
}

function makeChrome({ withMenus, scriptingThrows = false, granted = true }) {
  const calls = { dnr: [], registered: [], unregistered: [], removed: [], openedOptions: 0, menuCreates: 0 };
  const store = {};
  const access = { granted };
  // Registrations are kept, and a second one under a taken id throws as the
  // browser does.
  const live = new Map();
  const chrome = {
    runtime: {
      onInstalled: event(),
      onMessage: event(),
      onConnect: event(),
      onStartup: event(),
      openOptionsPage: () => { calls.openedOptions++; },
      getManifest: () => manifest,
      getURL: (p) => `chrome-extension://test/${p}`,
    },
    storage: {
      onChanged: event(),
      local: {
        get: async (keys) => {
          if (keys == null) return { ...store };
          const list = Array.isArray(keys) ? keys : typeof keys === 'string' ? [keys] : Object.keys(keys);
          return Object.fromEntries(list.filter((k) => k in store).map((k) => [k, store[k]]));
        },
        set: async (o) => { Object.assign(store, o); },
        remove: async (k) => { const list = Array.isArray(k) ? k : [k]; calls.removed.push(...list); for (const x of list) delete store[x]; },
      },
      session: { get: async () => ({}), set: async () => {}, remove: async () => {} },
    },
    permissions: {
      onAdded: event(),
      onRemoved: event(),
      contains: async (p) => access.granted && p?.origins?.includes('<all_urls>'),
      remove: async () => true,
    },
    action: {
      getUserSettings: async () => ({ isOnToolbar: true }),
      setBadgeText: () => {}, setBadgeBackgroundColor: () => {}, setTitle: () => {}, openPopup: async () => {},
    },
    scripting: {
      getRegisteredContentScripts: async () => {
        if (scriptingThrows) throw new Error('no host permission');
        // Answered a tick later with what was there when asked, so two
        // overlapping syncs both read before either writes.
        const now = [...live.values()];
        await new Promise((r) => setTimeout(r, 1));
        return now;
      },
      registerContentScripts: async (s) => {
        for (const x of s) if (live.has(x.id)) throw new Error(`Duplicate script ID '${x.id}'`);
        for (const x of s) live.set(x.id, x);
        calls.registered.push(...s.map((x) => x.id));
      },
      unregisterContentScripts: async ({ ids }) => { for (const id of ids) live.delete(id); calls.unregistered.push(...ids); },
    },
    declarativeNetRequest: {
      updateEnabledRulesets: async (o) => { calls.dnr.push(o); },
      getEnabledRulesets: async () => ['cnl'],
    },
  };
  if (withMenus) {
    chrome.contextMenus = { create: () => { calls.menuCreates++; }, update: () => {}, onClicked: event() };
  }
  return { chrome, calls, store, access, live };
}

function load(chrome, idb = fakeIndexedDB()) {
  const ctx = vm.createContext({
    chrome, indexedDB: idb.indexedDB, console: { log() {}, warn() {}, error() {} }, setTimeout, clearTimeout,
    crypto: globalThis.crypto, TextEncoder, TextDecoder, URL, navigator: { language: 'en-US', languages: ['en-US'] },
    btoa: (s) => Buffer.from(s, 'binary').toString('base64'), atob: (s) => Buffer.from(s, 'base64').toString('binary'),
    WebSocket: class {},
  });
  // The order Firefox loads them in (manifest background.scripts). Chrome's
  // importScripts in background.js is skipped here because the context has none.
  for (const f of manifest.background.scripts) {
    try {
      vm.runInContext(readFileSync(join(here, 'src', f), 'utf8'), ctx, { filename: f });
    } catch (e) {
      return { ctx, error: `${f}: ${e.message}` };
    }
  }
  return { ctx, error: null };
}

/** Lets listeners that return no promise finish their work. */
const settle = () => new Promise((r) => setTimeout(r, 30));
/** A promise's value or error, or `hung` once it has not settled for a second. */
const settled = (p) => Promise.race([p.then((v) => ({ v }), (e) => ({ e })), new Promise((r) => setTimeout(() => r({ hung: true }), 1000))]);
const lastRuleset = (calls) => {
  const o = calls.dnr.at(-1);
  if (!o) return 'untouched';
  return o.enableRulesetIds?.includes('cnl') ? 'on' : o.disableRulesetIds?.includes('cnl') ? 'off' : 'untouched';
};

// 1. No context-menu API.
{
  const { chrome, calls } = makeChrome({ withMenus: false });
  const { error } = load(chrome);
  if (error) fail(`without chrome.contextMenus the background scripts stop loading: ${error}`);
  if (chrome.runtime.onMessage.listeners.length === 0) fail('without chrome.contextMenus no runtime.onMessage listener is registered, so every popup send is lost');
  if (chrome.runtime.onStartup.listeners.length === 0) fail('without chrome.contextMenus no runtime.onStartup listener is registered');
  for (const f of chrome.runtime.onInstalled.listeners) {
    try { await f({ reason: 'install' }); } catch (e) { fail(`without chrome.contextMenus the install handler throws: ${e.message}`); }
  }
  if (calls.registered.length === 0 && !calls.dnr.length) fail('without chrome.contextMenus the install handler never reaches the Click\'n\'Load sync');
  if (calls.openedOptions === 0) fail('without chrome.contextMenus the install handler never opens the options page');
  for (const f of chrome.storage.onChanged.listeners) {
    try { await f({ language: { newValue: 'de' } }, 'local'); } catch (e) { fail(`without chrome.contextMenus a language change throws: ${e.message}`); }
  }
}

// With the API present the menus are still built.
{
  const { chrome, calls } = makeChrome({ withMenus: true });
  const { error } = load(chrome);
  if (error) fail(`the background scripts do not load: ${error}`);
  for (const f of chrome.runtime.onInstalled.listeners) await f({ reason: 'install' });
  if (calls.menuCreates !== 4) fail(`with chrome.contextMenus present the install handler created ${calls.menuCreates} menu entries, want 4`);
  if (chrome.contextMenus.onClicked.listeners.length !== 1) fail('with chrome.contextMenus present no onClicked listener is registered');
}

// 2. The jdcheck.js ruleset follows the scripts.
for (const scriptingThrows of [false, true]) {
  for (const on of [false, true]) {
    const { chrome, calls } = makeChrome({ withMenus: true, scriptingThrows });
    const { ctx, error } = load(chrome);
    if (error) { fail(error); continue; }
    await vm.runInContext('syncCnlScripts', ctx)(on);
    const want = on && !scriptingThrows ? 'on' : 'off';
    if (lastRuleset(calls) !== want) {
      fail(`syncCnlScripts(${on})${scriptingThrows ? ' with the scripting API failing' : ''} left the 'cnl' ruleset ${lastRuleset(calls)}, want ${want}`);
    }
  }
}

// 2b. An update and a browser start apply the stored state again, since Chrome
//     resets a static ruleset to its manifest default on every update.
for (const stored of [false, undefined]) {
  for (const path of ['update', 'startup']) {
    const { chrome, calls, store } = makeChrome({ withMenus: true });
    if (stored !== undefined) store.cnlEnabled = stored;
    const { error } = load(chrome);
    if (error) { fail(error); continue; }
    if (path === 'update') for (const f of chrome.runtime.onInstalled.listeners) await f({ reason: 'update' });
    else for (const f of chrome.runtime.onStartup.listeners) f();
    await settle();
    const want = stored === false ? 'off' : 'on';
    if (lastRuleset(calls) !== want) fail(`on ${path} with cnlEnabled ${stored === undefined ? 'not stored' : stored} the 'cnl' ruleset was left ${lastRuleset(calls)}, want ${want}`);
  }
}

// 3. The phrase is kept where content scripts cannot read it.
{
  const PHRASE = 'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
  const { chrome, calls, store } = makeChrome({ withMenus: true });
  const idb = fakeIndexedDB();
  const { ctx, error } = load(chrome, idb);
  if (error) fail(error);
  else {
    const run = (name) => vm.runInContext(name, ctx);
    await run('writePhrase')(` ${PHRASE.toUpperCase()} `);
    if ('phrase' in store) fail('writePhrase() puts the phrase into storage.local, which every content script can read');
    if ((await run('readPhrase')()) !== PHRASE) fail('readPhrase() does not return the phrase writePhrase() stored');

    await run('forgetGroup')();
    if ((await run('readPhrase')()) !== '') fail('forgetGroup() leaves the phrase readable');
    if (!calls.removed.includes('defaultInstance')) fail("forgetGroup() does not remove 'defaultInstance'");

    store.phrase = PHRASE;
    if ((await run('readPhrase')()) !== PHRASE) fail('readPhrase() loses a phrase found in storage.local');
    if ('phrase' in store) fail('readPhrase() leaves a phrase found in storage.local where content scripts can read it');
    if (idb.stores.get('secrets')?.get('phrase') !== PHRASE) fail('readPhrase() does not move a phrase found in storage.local into IndexedDB');

    // Content scripts can write storage.local too, so words found there do not
    // replace the keys of a group that moved into a fortress.
    const secrets = idb.stores.get('secrets');
    secrets.delete('phrase');
    secrets.set('keys', { groupKey: '1'.repeat(64), frameKey: '2'.repeat(64), peerAuthKey: '3'.repeat(64) });
    store.phrase = PHRASE;
    if ((await run('readPhrase')()) !== '' || !(await run('readMovedKeys')())) fail('words written into storage.local take the place of the group the browser is in');
    if ('phrase' in store) fail('words that nobody entered stay in storage.local');
    secrets.delete('keys');
    secrets.set('phrase', PHRASE);

    const ids = [run('sessionInstanceId')(), run('sessionInstanceId')()];
    if (!ids.every((id) => /^[0-9a-f]{40}$/.test(id))) fail(`a relay session joins under ${JSON.stringify(ids)}, want 40 hex characters`);
    if (ids[0] === ids[1]) fail('two relay sessions join under the same id, so the relay drops the first one');

    // The group knows the browser by one member id, made from its member key,
    // or every session leaves a card of its own and removing the browser never
    // reaches it.
    const members = (await Promise.all([run('readMember')(), run('readMember')()])).map((m) => m?.id);
    if (!/^browser-[0-9a-f]{64}$/.test(members[0])) fail(`the browser's member id is ${JSON.stringify(members[0])}, want "browser-" and 64 hex characters`);
    if (members[0] !== members[1]) fail('two sessions starting together get different member ids');
    if ((await run('readMember')())?.id !== members[0]) fail('the member id changes from one session to the next');
    if ('member' in store || 'memberKey' in store) fail('the member key is kept in storage.local, which every content script can read');
    await run('forgetGroup')();
    if ((await run('readMember')())?.id === members[0]) fail('a browser that left the group comes back under its old member id');

    await run('writePhrase')(PHRASE);
    const opened = [];
    ctx.record = (o) => opened.push(o);
    vm.runInContext('relaySession = (opts, work) => { record(opts); return work({ siblings: [], call: async () => null }); }', ctx);
    await run('groupInstances')();
    await run('groupInstances')();
    if (opened.length !== 2 || !opened[0].memberId || opened[0].memberId !== opened[1].memberId) {
      fail(`two sessions announce the member ids ${JSON.stringify(opened.map((o) => o.memberId))}, want one lasting id`);
    } else if (opened[0].selfId === opened[0].memberId) {
      fail('a session routes under the member id, so two at once knock each other off the relay');
    }

    let answered = false;
    const message = { type: 'knightloader-send-to', target: 'a'.repeat(40), payload: { url: 'https://files.example/a' } };
    for (const f of chrome.runtime.onMessage.listeners) f(message, { url: 'https://evil.example/' }, () => { answered = true; });
    if (answered) fail('a content script on a website can pick the target of a send');
  }
}

// 3b. A browser that refuses the extension IndexedDB, as Firefox does when it
// always browses privately, keeps the group in storage.local instead.
{
  const PHRASE = 'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
  const { chrome, store } = makeChrome({ withMenus: true });
  const refusing = {
    indexedDB: {
      open() {
        const req = {};
        setTimeout(() => {
          req.error = new Error('A mutation operation was attempted on a database that did not allow mutations.');
          req.onerror?.();
        }, 0);
        return req;
      },
    },
  };
  const { ctx, error } = load(chrome, refusing);
  if (error) fail(error);
  else {
    const run = (name) => vm.runInContext(name, ctx);
    let r = await settled(run('writePhrase')(PHRASE));
    if (r.e || r.hung) fail(`without IndexedDB writePhrase() ${r.hung ? 'never settles' : `throws ${r.e?.message}`}, want the phrase kept in storage.local`);
    r = await settled(run('readPhrase')());
    if (r.v !== PHRASE) fail(`without IndexedDB readPhrase() gives ${r.hung ? 'nothing, it never settles' : r.e ? `the error ${r.e.message}` : JSON.stringify(r.v)}, want the phrase`);
    const members = [];
    for (let i = 0; i < 2; i++) {
      r = await settled(run('readMember')());
      members.push(r.v?.id);
    }
    if (!/^browser-[0-9a-f]{64}$/.test(members[0] ?? '')) fail(`without IndexedDB the member id is ${JSON.stringify(members[0])}, want "browser-" and 64 hex characters`);
    else if (members[0] !== members[1]) fail('without IndexedDB the member id changes from one session to the next, so every session waits for approval again');
    r = await settled(run('forgetGroup')());
    if (r.e || r.hung) fail(`without IndexedDB forgetGroup() ${r.hung ? 'never settles' : `throws ${r.e?.message}`}`);
    if ('phrase' in store || 'memberKey' in store) fail('without IndexedDB forgetGroup() leaves the phrase or the member key behind');
  }
}

// 3c. A browser that lets the extension read its IndexedDB but not write to it
// keeps the group in storage.local as well, and every later read finds it.
{
  const PHRASE = 'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
  const { chrome, store } = makeChrome({ withMenus: true });
  const { ctx, error } = load(chrome, fakeIndexedDB({ refuseWrites: true }));
  if (error) fail(error);
  else {
    const run = (name) => vm.runInContext(name, ctx);
    let r = await settled(run('writePhrase')(PHRASE));
    if (r.e || r.hung) fail(`with a read-only IndexedDB writePhrase() ${r.hung ? 'never settles' : `throws ${r.e?.message}`}, want the phrase kept in storage.local`);
    for (const round of ['first', 'second']) {
      r = await settled(run('readPhrase')());
      if (r.v !== PHRASE) fail(`with a read-only IndexedDB the ${round} readPhrase() gives ${r.hung ? 'nothing, it never settles' : r.e ? `the error ${r.e.message}` : JSON.stringify(r.v)}, want the phrase`);
    }
    if (store.phrase !== PHRASE) fail('with a read-only IndexedDB reading the phrase takes it out of storage.local, the one place that holds it');
    const members = [];
    for (let i = 0; i < 2; i++) {
      r = await settled(run('readMember')());
      members.push(r.v?.id);
    }
    if (!/^browser-[0-9a-f]{64}$/.test(members[0] ?? '')) fail(`with a read-only IndexedDB the member id is ${JSON.stringify(members[0])}, want "browser-" and 64 hex characters`);
    else if (members[0] !== members[1]) fail('with a read-only IndexedDB the member id changes from one session to the next');
  }
}

// 4. The site access decides. The video button on all other sites runs on
// the same access, so its script comes and goes with Click'n'Load's two.
const cnlScripts = (live) => [...live.keys()].filter((id) => id !== 'video-button').length;
{
  // A fresh install wants the feature but has no access yet.
  const { chrome, calls, live, store } = makeChrome({ withMenus: true, granted: false });
  const { error } = load(chrome);
  if (error) fail(error);
  else {
    for (const f of chrome.runtime.onInstalled.listeners) await f({ reason: 'install' });
    if (store.cnlEnabled !== true) fail('a fresh install does not store Click\'n\'Load as wanted');
    if (live.size || lastRuleset(calls) !== 'off') fail('a fresh install without the site access registered scripts or left the ruleset on');
  }
}
{
  // Granted and withdrawn through the browser.
  const { chrome, calls, live, access } = makeChrome({ withMenus: true, granted: false });
  const { error } = load(chrome);
  if (error) fail(error);
  else {
    access.granted = true;
    for (const f of chrome.permissions.onAdded.listeners) f({ origins: ['<all_urls>'] });
    await settle();
    if (cnlScripts(live) !== 2 || lastRuleset(calls) !== 'on') fail(`granting the access left ${cnlScripts(live)} Click'n'Load script(s) and the ruleset ${lastRuleset(calls)}, want 2 and on`);
    if (!live.has('video-button')) fail('granting the access to all websites does not bring the video button to all other sites');
    access.granted = false;
    for (const f of chrome.permissions.onRemoved.listeners) f({ origins: ['<all_urls>'] });
    await settle();
    if (live.size !== 0 || lastRuleset(calls) !== 'off') fail(`withdrawing the access left ${live.size} script(s) and the ruleset ${lastRuleset(calls)}, want 0 and off`);
  }
}
{
  // The options page grants and stores the switch in one go, which reaches the
  // worker as two events at once.
  const { chrome, calls, live, access, store } = makeChrome({ withMenus: true, granted: false });
  store.cnlEnabled = false;
  const { error } = load(chrome);
  if (error) fail(error);
  else {
    access.granted = true;
    store.cnlEnabled = true;
    for (const f of chrome.permissions.onAdded.listeners) f({ origins: ['<all_urls>'] });
    for (const f of chrome.storage.onChanged.listeners) f({ cnlEnabled: { newValue: true } }, 'local');
    await settle();
    if (cnlScripts(live) !== 2 || lastRuleset(calls) !== 'on') {
      fail(`a grant and the stored switch arriving together left ${cnlScripts(live)} Click'n'Load script(s) and the ruleset ${lastRuleset(calls)}; overlapping syncs register the same id twice`);
    }
  }
}
for (const granted of [true, false]) {
  const { chrome, calls, store } = makeChrome({ withMenus: true, granted });
  store.cnlEnabled = true;
  store.phrase = 'twelve words';
  const { error } = load(chrome);
  if (error) { fail(error); continue; }
  for (const f of chrome.runtime.onInstalled.listeners) await f({ reason: 'update' });
  const opened = calls.openedOptions > 0;
  if (opened === granted) {
    fail(granted ? 'an update with the access in place opens the options page' : 'an update that finds the access gone does not open the options page that asks for it');
  }
}

// 5. A helper window that holds the focus cannot show the popup.
{
  const { chrome } = makeChrome({ withMenus: true });
  const opened = [];
  let focused = null;
  chrome.action.openPopup = async (o) => {
    if (o?.windowId === undefined) throw new Error('Browser window has no toolbar.');
    if (o.windowId !== focused) throw new Error('Cannot show popup for an inactive window, only for the currently focused window.');
    opened.push(o.windowId);
  };
  chrome.windows = {
    getAll: async () => [
      { id: 1, type: 'normal', tabs: [{ active: true, url: 'https://example.org/' }] },
      { id: 2, type: 'normal', tabs: [{ active: false, url: 'https://filecrypt.cc/a' }, { active: true, url: 'https://filecrypt.cc/Container/X.html' }] },
      { id: 3, type: 'popup', tabs: [{ active: true, url: 'https://filecrypt.cc/helper.html' }] },
    ],
    update: async (id, o) => { if (o.focused) focused = id; },
  };
  const { ctx, error } = load(chrome);
  if (error) fail(error);
  else {
    const show = vm.runInContext('showPopupOrMark', ctx);
    await show('https://filecrypt.cc/helper.html?1');
    if (opened.join() !== '2') fail(`a Click'n'Load from filecrypt's helper window opened the popup in window(s) [${opened}], want the browser window showing filecrypt (2)`);
    opened.length = 0;
    await show('https://elsewhere.example/');
    if (opened.join() !== '1') fail(`with no browser window on the sending site the popup opened in [${opened}], want the first browser window (1)`);
  }
}

// 6. The browser follows its group into a fortress: the instance it sends to
//    hands over the keys of the pairing there, which take the place of the
//    words. Every load below is a page opened afresh over the same storage.
{
  const PHRASE = 'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
  const MOVED = '/kit/fortress/v1/moved';
  const { chrome, store } = makeChrome({ withMenus: true });
  const idb = fakeIndexedDB();
  const page = () => {
    const { ctx, error } = load(chrome, idb);
    if (error) throw new Error(error);
    const opened = [];
    const asked = [];
    ctx.answers = { [MOVED]: { status: 404, body: '{"code":"notMoved"}' } };
    ctx.record = (o) => opened.push(o);
    ctx.ask = (target, method, path) => {
      asked.push({ target, method, path });
      return ctx.answers[path] ?? { status: 200, body: '[]' };
    };
    vm.runInContext(
      "relaySession = (opts, work) => { record(opts); return work({ siblings: [{ instanceId: 'a'.repeat(40) }, { instanceId: 'b'.repeat(40) }], call: async (t, m, p) => ask(t, m, p) }); }",
      ctx,
    );
    return { ctx, opened, asked, run: (name) => vm.runInContext(name, ctx) };
  };
  const hex = (b) => Buffer.from(b).toString('hex');
  const movedAsks = (asked) => asked.filter((a) => a.path === MOVED);
  const moved = { groupKey: '1a'.repeat(32), frameKey: '2b'.repeat(32), peerAuthKey: '3c'.repeat(32) };
  // As kit/fortress's Moved answers: the group key in hex, the two others as
  // Go marshals a []byte.
  const b64 = (h) => Buffer.from(h, 'hex').toString('base64');
  const answer = (k) => JSON.stringify({ group: k.groupKey, frame: b64(k.frameKey), peerAuth: b64(k.peerAuthKey) });

  try {
    let p = page();
    await p.run('writePhrase')(PHRASE);
    const words = await p.run('keysFromPhrase')(PHRASE);
    store.defaultInstance = 'b'.repeat(40);

    await p.run('groupInstances')();
    await p.run('groupInstances')();
    const first = movedAsks(p.asked);
    if (first.length !== 1) fail(`two sessions of one page asked ${first.length} time(s) whether the group moved, want once`);
    else if (first[0].target !== 'b'.repeat(40) || first[0].method !== 'GET') fail(`the browser asked ${JSON.stringify(first[0])} whether the group moved, want a GET of the instance it sends to`);
    if ((await p.run('readPhrase')()) !== PHRASE) fail('a group that has not moved loses its words');

    // Paired anew with the fortress phrase, the keys handed over are the
    // ones the words give, and the words stay.
    p = page();
    p.ctx.answers[MOVED] = { status: 200, body: answer({ groupKey: words.key, frameKey: hex(words.frameKey), peerAuthKey: '3c'.repeat(32) }) };
    await p.run('groupInstances')();
    if ((await p.run('readPhrase')()) !== PHRASE) fail('the browser drops words that already give the keys of the fortress');

    for (const bad of [
      { group: moved.groupKey, frame: b64('2b'.repeat(16)), peerAuth: b64(moved.peerAuthKey) },
      { group: 'not hex', frame: b64(moved.frameKey), peerAuth: b64(moved.peerAuthKey) },
      { group: moved.groupKey, frame: '%%', peerAuth: b64(moved.peerAuthKey) },
      { group: moved.groupKey, frame: b64(moved.frameKey) },
      { groupKey: moved.groupKey, frameKey: moved.frameKey, peerAuthKey: moved.peerAuthKey },
    ]) {
      p = page();
      p.ctx.answers[MOVED] = { status: 200, body: JSON.stringify(bad) };
      await p.run('groupInstances')();
      if ((await p.run('readPhrase')()) !== PHRASE) fail(`the browser followed the keys ${JSON.stringify(bad)}, which are no keys of a pairing`);
    }

    p = page();
    p.ctx.answers[MOVED] = { status: 200, body: answer(moved) };
    await p.run('groupInstances')();
    if ((await p.run('readPhrase')()) !== '') fail('the browser keeps the old words after it followed its group into a fortress');
    if (!(await p.run('inGroup')())) fail('a browser that followed its group into a fortress counts as in no group');
    if ('keys' in store || JSON.stringify(store).includes(moved.frameKey)) fail('the keys of the fortress pairing are kept in storage.local, which every content script can read');
    if (idb.stores.get('secrets')?.get('keys')?.peerAuthKey !== moved.peerAuthKey) fail('the browser does not keep the peer-auth key it was handed');

    p = page();
    await p.run('groupInstances')();
    const dialled = p.opened[0];
    if (dialled?.key !== moved.groupKey || hex(dialled?.frameKey ?? []) !== moved.frameKey) {
      fail(`after following, a session dials the relay key ${dialled?.key} and frame key ${hex(dialled?.frameKey ?? [])}, want the ones handed over`);
    }
    if (!dialled?.memberId) fail('after following, the browser no longer signs as the member the instances approved');

    // New words from the Pairing page take the place of the keys.
    await p.run('writePhrase')(PHRASE);
    p = page();
    await p.run('groupInstances')();
    if (p.opened[0]?.key !== words.key) fail('words entered after a move do not take the place of the keys handed over');
    if (idb.stores.get('secrets')?.has('keys')) fail('words entered after a move leave the keys handed over in store');

    p = page();
    p.ctx.answers[MOVED] = { status: 200, body: answer(moved) };
    await p.run('groupInstances')();
    await p.run('forgetGroup')();
    if (await p.run('inGroup')()) fail('leaving the group keeps the keys of the fortress pairing');
  } catch (e) {
    fail(`following the group into a fortress: ${e.message}`);
  }
}
{
  // Where IndexedDB is refused, the keys handed over go where the words were.
  const PHRASE = 'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
  const moved = { groupKey: '1a'.repeat(32), frameKey: '2b'.repeat(32), peerAuthKey: '3c'.repeat(32) };
  const { chrome, store } = makeChrome({ withMenus: true });
  const refusing = {
    indexedDB: {
      open() {
        const req = {};
        setTimeout(() => {
          req.error = new Error('A mutation operation was attempted on a database that did not allow mutations.');
          req.onerror?.();
        }, 0);
        return req;
      },
    },
  };
  const page = () => {
    const { ctx, error } = load(chrome, refusing);
    if (error) throw new Error(error);
    const opened = [];
    ctx.record = (o) => opened.push(o);
    const b64 = (h) => Buffer.from(h, 'hex').toString('base64');
    ctx.moved = JSON.stringify({ group: moved.groupKey, frame: b64(moved.frameKey), peerAuth: b64(moved.peerAuthKey) });
    vm.runInContext(
      "relaySession = (opts, work) => { record(opts); return work({ siblings: [{ instanceId: 'a'.repeat(40), sealed: true }], call: async (t, m, p) => (p === '/kit/fortress/v1/moved' ? { status: 200, body: moved } : { status: 200, body: '[]' }) }); }",
      ctx,
    );
    return { opened, run: (name) => vm.runInContext(name, ctx) };
  };
  try {
    let p = page();
    await p.run('writePhrase')(PHRASE);
    await p.run('groupInstances')();
    if ('phrase' in store) fail('without IndexedDB the browser keeps the old words after it followed its group into a fortress');
    if (store.keys?.groupKey !== moved.groupKey) fail('without IndexedDB the browser does not keep the keys it was handed');
    p = page();
    await p.run('groupInstances')();
    if (p.opened[0]?.key !== moved.groupKey) fail('without IndexedDB a session after the move does not dial the keys handed over');
    await p.run('forgetGroup')();
    if ('keys' in store) fail('without IndexedDB leaving the group keeps the keys of the fortress pairing');
  } catch (e) {
    fail(`following the group into a fortress without IndexedDB: ${e.message}`);
  }
}

// 7. A Click'n'Load submission's archive passwords reach the instance with
//    its links, one per line as internal/cnl reads them, also from a second
//    submission joined to the first.
{
  const { chrome, store } = makeChrome({ withMenus: true });
  store.cnlEnabled = true;
  const { ctx, error } = load(chrome);
  if (error) fail(error);
  else {
    const parked = [];
    ctx.sendToInstance = async (payload) => void parked.push(payload);
    const handle = vm.runInContext('handleCnl', ctx);
    await handle({ path: '/flash/add', pageUrl: 'https://site.example/post/1', fields: { urls: 'https://h.example/f.part1.rar', passwords: 'site.example\r\n second \n' } });
    await handle({ path: '/flash/add', fields: { urls: 'https://h.example/f.part2.rar', password: 'older field' } });
    if (JSON.stringify(parked[0]?.passwords) !== '["site.example","second"]') fail(`a submission's passwords are parked as ${JSON.stringify(parked[0]?.passwords)}, want ["site.example","second"]`);
    if (JSON.stringify(parked[1]?.passwords) !== '["older field"]') fail(`the older password field is parked as ${JSON.stringify(parked[1]?.passwords)}, want ["older field"]`);
    const joined = vm.runInContext('joinCnlBatches', ctx)(parked[0], parked[1]);
    if (JSON.stringify(joined.passwords) !== '["site.example","second","older field"]') fail(`two joined batches carry the passwords ${JSON.stringify(joined.passwords)}`);

    const bodies = [];
    ctx.withGroup = async (work) => work({ call: async (target, method, path, body) => (bodies.push(JSON.parse(body)), { status: 200, body: '[]' }) });
    await vm.runInContext('deliver', ctx)('inst-1', joined);
    if (JSON.stringify(bodies[0]?.passwords) !== JSON.stringify(joined.passwords)) fail(`the instance is sent the passwords ${JSON.stringify(bodies[0]?.passwords)}, want the batch's`);
    await vm.runInContext('deliver', ctx)('inst-1', { text: 'https://h.example/plain' });
    if (bodies[1] && 'passwords' in bodies[1]) fail('a send without passwords still carries the field');

    // The instance holds links a page chose to that page's reach, and links
    // the user sent to none.
    if (parked[0]?.page !== 'https://site.example') fail(`a submission is parked with the page ${JSON.stringify(parked[0]?.page)}`);
    if (bodies[0]?.page !== 'null') fail(`batches of two pages are sent with the page ${JSON.stringify(bodies[0]?.page)}, want "null"`);
    if (bodies[1] && 'page' in bodies[1]) fail('a link the user sent names a page that chose it');
  }
}

// A page on the web hands over no link into the home network; one in the home
// network may.
{
  const { chrome, store } = makeChrome({ withMenus: true });
  store.cnlEnabled = true;
  const { ctx, error } = load(chrome);
  if (error) fail(error);
  else {
    const parked = [];
    ctx.sendToInstance = async (payload) => void parked.push(payload.text);
    const handle = vm.runInContext('handleCnl', ctx);
    const urls = 'https://h.example/a.rar http://192.168.1.1/reboot sftp://nas.lan/x http://[::ffff:192.168.1.1]/y';
    await handle({ path: '/flash/add', fields: { urls }, pageUrl: 'https://links.example/1' });
    await handle({ path: '/flash/add', fields: { urls }, pageUrl: 'about:blank' });
    await handle({ path: '/flash/add', fields: { urls: 'http://192.168.1.1/reboot' }, pageUrl: 'https://links.example/1' });
    await handle({ path: '/flash/add', fields: { urls }, pageUrl: 'http://nas.lan/index' });
    const want = ['https://h.example/a.rar', 'https://h.example/a.rar', urls.replaceAll(' ', '\n')];
    const summary = vm.runInContext('cnlSummary', ctx);
    if (summary('https://a.example/1\nhttps://b.example/2\nhttps://a.example/3') !== '3 · a.example, b.example') fail(`the popup sums a batch up as "${summary('https://a.example/1\nhttps://b.example/2\nhttps://a.example/3')}", want its number of links and their hosts`);
    if (JSON.stringify(parked) !== JSON.stringify(want)) fail(`the batches carry ${JSON.stringify(parked)}, want ${JSON.stringify(want)}`);
  }
}

// 8. The toolbar badge speaks the chosen language from the first event after
//    a start, and a parked send's mark outlasts the reset of a tick before it.
{
  const { chrome, store } = makeChrome({ withMenus: true });
  store.language = 'de';
  const badge = [];
  const titles = [];
  chrome.action.setBadgeText = ({ text }) => badge.push(text);
  chrome.action.setTitle = ({ title }) => titles.push(title);
  const { ctx, error } = load(chrome);
  if (error) fail(error);
  else {
    const resets = new Map();
    let next = 0;
    ctx.setTimeout = (f) => (resets.set(++next, f), next);
    ctx.clearTimeout = (id) => resets.delete(id);
    const flash = vm.runInContext('flashBadge', ctx);
    flash('✓', '#24a148', 'send.delivered');
    await settle();
    const de = vm.runInContext("MESSAGES.de['send.delivered']", ctx);
    if (titles.at(-1) !== `KnightLoader: ${de}`) fail(`after a start the badge says "${titles.at(-1)}", want the German "KnightLoader: ${de}"`);
    flash('…', '#f1c21b', 'send.waiting', true);
    await settle();
    for (const f of resets.values()) f();
    if (badge.at(-1) !== '…') fail(`a parked send's mark is cleared by the reset of an earlier tick: the badge shows ${JSON.stringify(badge.at(-1))}`);
  }
}

// 9. A Click'n'Load submission that arrives without anything to decode is
//    flagged, since the page was already told it worked.
{
  const { chrome, store } = makeChrome({ withMenus: true });
  store.cnlEnabled = true;
  const badge = [];
  chrome.action.setBadgeText = ({ text }) => badge.push(text);
  const { ctx, error } = load(chrome);
  if (error) fail(error);
  else {
    ctx.sendToInstance = async () => fail('an empty submission was sent on');
    const handle = vm.runInContext('handleCnl', ctx);
    await handle({ path: '/flash/', fields: {} });
    await settle();
    if (badge.length) fail(`a probe of /flash/ marked the badge ${JSON.stringify(badge)}`);
    await handle({ path: '/flash/addcrypted2', fields: { source: 'links.example' } });
    await settle();
    if (badge.at(-1) !== '!') fail(`an addcrypted2 with no links to decode leaves the badge at ${JSON.stringify(badge.at(-1))}`);
  }
}

// 10. A parked send nobody has seen yet waits behind the next one rather than
//     being replaced, and the popup takes the parked send in the same chain
//     the worker parks in, so a batch parked meanwhile is not removed unseen.
{
  const { chrome } = makeChrome({ withMenus: true });
  const session = {};
  const slow = () => new Promise((r) => setTimeout(r, 3));
  chrome.storage.session = {
    get: async (keys) => {
      await slow();
      return Object.fromEntries([].concat(keys).filter((k) => k in session).map((k) => [k, structuredClone(session[k])]));
    },
    set: async (o) => (await slow(), Object.assign(session, structuredClone(o))),
    remove: async (keys) => {
      await slow();
      for (const k of [].concat(keys)) delete session[k];
    },
  };
  const badge = [];
  chrome.action.setBadgeText = ({ text }) => badge.push(text);
  const { ctx, error } = load(chrome);
  if (error) fail(error);
  else {
    const park = vm.runInContext('park', ctx);
    const take = (msg = {}) =>
      new Promise((resolve) => {
        for (const f of chrome.runtime.onMessage.listeners) f({ type: 'knightloader-take-parked', ...msg }, { url: 'chrome-extension://test/popup.html' }, resolve);
        setTimeout(() => resolve('no answer'), 500);
      });
    const link = { payload: { kind: 'link', url: 'https://a.example/' }, origin: '' };
    const cnl = (text, site = 'https://links.example') => ({ payload: { text, title: '' }, origin: 'cnl', site });

    await park(link);
    await park(cnl('https://h.example/1'));
    const first = await take();
    if (first?.origin !== 'cnl') fail(`the popup first takes ${JSON.stringify(first)}, want the Click'n'Load batch parked last`);
    await settle();
    if (session.pendingSend?.payload?.url !== 'https://a.example/') fail("a right-clicked link parked before a Click'n'Load batch was replaced by it and lost");
    if (badge.at(-1) !== '…') fail(`with a send still waiting after the popup took one, the badge shows ${JSON.stringify(badge.at(-1))}`);
    const second = await take();
    if (second?.payload?.url !== 'https://a.example/') fail(`the popup takes ${JSON.stringify(second)} second, want the right-clicked link`);
    await settle();
    if (session.pendingSend) fail('a taken send stays parked');
    if (badge.at(-1) !== '') fail(`with nothing left waiting the badge shows ${JSON.stringify(badge.at(-1))}`);

    await park(link);
    if ((await take({ site: 'https://links.example' })) != null || !session.pendingSend) fail('an open popup that takes only a late batch took a right-clicked link');
    await take();

    await park(cnl('https://h.example/a'));
    const [taken] = await Promise.all([take(), park(cnl('https://h.example/b'))]);
    const left = session.pendingSend?.payload?.text ?? '';
    const all = new Set([...String(taken?.payload?.text ?? '').split('\n'), ...left.split('\n')].filter(Boolean));
    if (!all.has('https://h.example/a') || !all.has('https://h.example/b')) fail(`a batch parked while the popup took the first was lost: taken ${JSON.stringify(taken?.payload?.text)}, left ${JSON.stringify(left)}`);
    while (session.pendingSend) await take();

    // Two sites' batches stay apart, each under its own title.
    await park(cnl('https://h.example/a1'));
    await park(cnl('https://h.example/b1', 'https://other.example'));
    await park(cnl('https://h.example/a2'));
    await park(cnl('https://h.example/b2', 'https://other.example'));
    if ((await take({ site: 'https://other.example' })) != null) fail("a popup showing one site's batch takes in another site's");
    const texts = [(await take())?.payload?.text, (await take())?.payload?.text, session.pendingSend];
    const want = ['https://h.example/a1\nhttps://h.example/a2', 'https://h.example/b1\nhttps://h.example/b2', undefined];
    if (JSON.stringify(texts) !== JSON.stringify(want)) fail(`two sites' batches are taken as ${JSON.stringify(texts)}, want ${JSON.stringify(want)}`);
  }
}

// 11. A page that submits again and again costs one relay session at a time,
//     loses no link and opens the popup only a few times.
{
  const { chrome, store } = makeChrome({ withMenus: true });
  store.cnlEnabled = true;
  const session = {};
  chrome.storage.session = {
    get: async (keys) => Object.fromEntries([].concat(keys).filter((k) => k in session).map((k) => [k, structuredClone(session[k])])),
    set: async (o) => void Object.assign(session, structuredClone(o)),
    remove: async (keys) => [].concat(keys).forEach((k) => delete session[k]),
  };
  let popups = 0;
  chrome.action.openPopup = async () => void popups++;
  const { ctx, error } = load(chrome);
  if (error) fail(error);
  else {
    let open = 0;
    let most = 0;
    let sessions = 0;
    ctx.groupInstances = async () => {
      sessions++;
      most = Math.max(most, ++open);
      await new Promise((r) => setTimeout(r, 2));
      open--;
      return [{ instanceId: 'a'.repeat(40) }];
    };
    const submit = (n, sender) => {
      const msg = { type: 'knightloader-cnl', path: '/flash/add', fields: { urls: `https://h.example/${n}` }, pageUrl: 'https://links.example/1' };
      for (const f of chrome.runtime.onMessage.listeners) f(msg, sender, () => {});
    };
    const page = { url: 'https://links.example/1', origin: 'https://links.example', tab: { id: 1 }, frameId: 0 };
    for (let n = 0; n < 50; n++) submit(n, page);
    await new Promise((r) => setTimeout(r, 200));
    if (most !== 1 || sessions > 3) fail(`50 submissions of one page opened ${sessions} relay sessions, up to ${most} at once`);
    const links = session.pendingSend?.payload?.text.split('\n').length;
    if (links !== 50) fail(`50 submissions of one page left ${links} links`);

    popups = 0;
    for (let n = 0; n < 12; n++) {
      submit(n, page);
      await new Promise((r) => setTimeout(r, 20));
      delete session.pendingSend;
    }
    if (popups > 5) fail(`a page opened the popup ${popups} times within a minute`);

    // Sandboxed frames all have the origin "null", which makes no two of them
    // one site.
    for (const frameId of [3, 4]) submit(frameId, { url: 'about:blank', origin: 'null', tab: { id: 1 }, frameId });
    await new Promise((r) => setTimeout(r, 50));
    if (session.pendingSend?.payload?.text !== 'https://h.example/3' || session.parkedEarlier?.length !== 1) fail('the batches of two frames without an origin are joined');

    popups = 0;
    for (let frameId = 10; frameId < 40; frameId++) {
      submit(frameId, { url: 'about:blank', origin: 'null', tab: { id: 2 }, frameId });
      await new Promise((r) => setTimeout(r, 10));
    }
    if (popups > 5) fail(`a page with a new frame for every submission opened the popup ${popups} times within a minute`);
    if (session.parkedEarlier.length !== 20) fail(`${session.parkedEarlier.length} batches of a page's frames wait behind the first`);
    await ctx.park({ payload: { kind: 'link', url: 'https://h.example/mine' }, origin: '' });
    if (session.pendingSend.payload.url !== 'https://h.example/mine' || session.parkedEarlier.length !== 21) fail('a full line of batches turns away what the user sends');
  }
}

if (problems.length) {
  for (const p of problems) console.error(`✗ ${p}`);
  process.exit(1);
}
console.log("ok: background survives without context menus, the jdcheck ruleset follows the scripts and every update and start re-applies it, the phrase stays out of storage content scripts read, every session joins under its own id and one lasting member id, a browser that refuses IndexedDB or only lets it be read keeps the group in storage.local, Click'n'Load follows the site access and its popup finds the sending site's window, and the browser follows its group into a fortress");

// An instance approved in the group that is away, such as a desktop app that
// was closed, is listed on the options page with when it was last seen, and
// once it is back on the relay it is listed once, as an instance. It reads
// Not reachable, in the web interface's words, which are GlimStone's. One that
// did not follow the group into a fortress is listed as left behind, not away.
// A desktop app locked with its master password answers, and its card reads
// Locked, again in the web interface's words.
//
// groupView runs for real against a stand-in relay session, and the card of
// src/shared.js against a stand-in DOM.
//
// Run by CI and by hand: `node extension/check-away.mjs`.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const ctx = vm.createContext({});
vm.runInContext(readFileSync(join(here, 'src', 'group.js'), 'utf8'), ctx);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const desktop = { id: 'desk', name: 'Zathallia', deployment: 'desktop', lastSeen: 1790000000 };
const nas = { instanceId: 'nas', name: 'Unraid', deployment: 'container' };

// Every instance answers its queue; the one asked for the roster sends `roster`.
async function view(siblings, roster) {
  ctx.session = {
    siblings,
    waiting: [],
    call: async (_id, _method, path) => {
      if (path === '/api/group/apps') return { status: 200, body: JSON.stringify(roster) };
      return { status: 200, body: '{}' };
    },
  };
  vm.runInContext('withGroup = (work) => work(session)', ctx);
  return ctx.groupView('');
}

const closed = await view([nas], { apps: [], away: [desktop] });
expect('a closed desktop app is listed as away', closed.away, [desktop]);

const back = await view([nas, { instanceId: 'desk', name: 'Zathallia', deployment: 'desktop' }], { apps: [], away: [desktop] });
expect('a desktop app back on the relay is not listed as away as well', back.away, []);
expect('a desktop app back on the relay is listed as an instance', back.instances.map((i) => i.instanceId), ['nas', 'desk']);

const old = await view([nas], { apps: [] });
expect('an instance from before the away list lists none', old.away, []);
expect('an instance from before the fortress lists nobody left behind', old.behind, []);

const phone = { id: 'mobile-1', name: 'Arthallia', kind: 'mobile', deployment: '' };
const stayed = { id: 'desk', name: 'Zathallia', kind: 'instance', deployment: 'desktop' };
const moved = await view([nas], { apps: [], away: [desktop], behind: [phone, stayed, { name: 'no id' }] });
expect('a device that did not follow into the fortress is listed as left behind', moved.behind, [phone, stayed]);
expect('an instance left behind is not listed as away as well', moved.away, []);

ctx.session = {
  siblings: [{ instanceId: 'desk', name: 'Zathallia', deployment: 'desktop' }],
  waiting: [],
  call: async () => ({ status: 423, body: JSON.stringify({ code: 'desktopLocked', error: 'the desktop app is locked' }) }),
};
const [locked] = (await ctx.groupView('')).instances;
expect('a locked desktop app says why it does not serve', [locked.status, locked.refusal], [null, 'refusal.desktopLocked']);

class El {
  constructor() {
    this.className = '';
    this.textContent = '';
    this.children = [];
    this.dataset = {};
    this.classList = { add() {}, toggle() {} };
    this.style = { setProperty() {} };
  }
  append(...nodes) { this.children.push(...nodes); }
  appendChild(node) { this.children.push(node); return node; }
  setAttribute() {}
  addEventListener() {}
}
const all = (el) => [el, ...el.children.flatMap(all)];
const page = vm.createContext({ navigator: { language: 'en', languages: ['en'] }, document: { createElement: () => new El() } });
vm.runInContext(readFileSync(join(here, 'src', 'i18n.js'), 'utf8'), page);
for (const file of ['shared.js', 'group.js']) vm.runInContext(readFileSync(join(here, 'src', file), 'utf8'), page);
const badge = all(page.instanceCard(locked, { status: null })).find((el) => el.className.startsWith('glim-status'));
expect('the card of a locked desktop app', [badge?.textContent, badge?.className], ['Locked', 'glim-status glim-status--wait']);
const unknown = all(page.instanceCard({ instanceId: 'abcd'.repeat(10), waiting: true, key: 'abcd abcd abcd abcd' }, { status: null })).map((el) => el.textContent);
expect('an instance the group has not vouched for waits for the user', unknown.includes('Waiting for approval') && !unknown.includes('Not reachable'), true);
expect('and shows the key its Pairing page shows', unknown.includes('abcd abcd abcd abcd'), true);

const words = vm.createContext({ navigator: { language: 'en', languages: ['en'] } });
vm.runInContext(readFileSync(join(here, 'src', 'i18n.js'), 'utf8') + ';globalThis.MESSAGES = MESSAGES;', words);
for (const [lang, messages] of Object.entries(words.MESSAGES)) {
  const [web] = Object.values(await import(pathToFileURL(join(here, '..', 'web', 'src', 'lib', 'locales', `${lang}.ts`)).href));
  expect(`${lang}: an instance that is away`, messages['instance.notReachable'], web['instances.notReachable']);
  expect(`${lang}: a locked desktop app`, messages['instance.locked'], web['instances.locked']);
  expect(`${lang}: the word for it before`, messages['instance.inactive'], undefined);
  expect(`${lang}: the word for one that does not answer`, messages['instance.notConnected'], undefined);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('away: ok');

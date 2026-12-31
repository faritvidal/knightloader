// The twelve words open the relay, but an instance counts only once the group
// approved it, as it does for the instances themselves (reachable in
// internal/federation/federation.go). An instance that was removed, or waits
// for approval, can announce itself all the same. It gets no link, no sign-in
// and no say in where the group moved or whether this browser is still in it.
//
// group.js runs for real against a stand-in relay session.
//
// Run by CI and by hand: `node extension/check-approved.mjs`.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const id = (c) => c.repeat(40);
const [NAS, DESK, LAPTOP, GONE] = ['b', 'c', 'd', 'a'].map(id);
const HEX = (c) => c.repeat(64);
const B64 = Buffer.from('2b'.repeat(32), 'hex').toString('base64');

/** A browser in the group, its storage kept in `store`. */
function browser(store = {}) {
  const local = {
    get: async (keys) => Object.fromEntries([keys].flat().filter((k) => k in store).map((k) => [k, structuredClone(store[k])])),
    set: async (o) => void Object.assign(store, structuredClone(o)),
    remove: async (keys) => [keys].flat().forEach((k) => delete store[k]),
  };
  const ctx = vm.createContext({
    chrome: { storage: { local } },
    indexedDB: { open: () => { throw new Error('refused'); } },
    crypto,
    TextEncoder,
    TextDecoder,
    atob,
    btoa,
    structuredClone,
    setTimeout: (f, ms) => setTimeout(f, ms > 1000 ? 20 : ms),
    clearTimeout,
    DEFAULT_RELAY_URL: 'wss://relay.example/connect',
    t: (k) => k,
  });
  for (const f of ['wordlist.js', 'phrase.js', 'relay.js', 'group.js']) vm.runInContext(readFileSync(join(here, 'src', f), 'utf8'), ctx, { filename: f });
  store.keys ??= { groupKey: HEX('1'), frameKey: HEX('2'), peerAuthKey: HEX('3') };
  return { ctx, store };
}

/**
 * Runs `work` in a session where `online` are on the relay. `group` says what
 * each answers: the ids it lists as approved, 'pending' where it has not
 * approved this browser, 'removed' where it took it out, null for silence.
 */
async function session({ ctx }, group, work = async ({ siblings }) => siblings.map((s) => s.instanceId), extra = {}) {
  const calls = [];
  vm.runInContext('relaySession = (opts, work) => run(opts, work)', ctx);
  ctx.run = (opts, inner) =>
    inner({
      siblings: Object.keys(group).sort().map((instanceId) => ({ instanceId, name: '', deployment: 'server', client: false, sealed: true })),
      call: async (target, method, path) => {
        calls.push(`${target[0]} ${method} ${path}`);
        const says = group[target];
        if (says === undefined) throw new Error('relay: no such instance');
        if (says === null) return path === '/api/group/apps' ? new Promise(() => {}) : null;
        if (says === 'removed') {
          await opts.onRemoved(target);
          return { status: 410, body: 'removed' };
        }
        if (says === 'pending') return { status: 403, body: '{"code":"memberPending"}' };
        if (extra[target]?.[path] === 'removed') {
          await opts.onRemoved(target);
          return { status: 410, body: 'removed' };
        }
        if (extra[target]?.[path]) return extra[target][path];
        if (path === '/api/group/apps') {
          const here = says.filter((i) => i in group);
          const row = (i) => ({ id: i, name: '', deployment: 'server', lastSeen: 1 });
          return { status: 200, body: JSON.stringify({ apps: [], members: here.map(row), away: says.filter((i) => !here.includes(i)).map(row), behind: [] }) };
        }
        return { status: 404, body: '' };
      },
    });
  const got = await ctx.withGroup(work);
  return { got, calls };
}
const names = (ids) => ids.map((i) => ({ [NAS]: 'nas', [DESK]: 'desk', [LAPTOP]: 'laptop', [GONE]: 'gone' })[i]);

{
  const b = browser();
  const { got } = await session(b, { [NAS]: [DESK], [DESK]: [NAS] });
  expect('a group whose instances all list each other works at once', names(got), ['nas', 'desk']);
}
{
  const b = browser();
  await session(b, { [NAS]: [DESK, LAPTOP], [DESK]: [NAS, LAPTOP] });
  const { got } = await session(browser(b.store), { [LAPTOP]: [NAS, DESK] });
  expect('an instance the group listed while it was away is known when it is the only one there', names(got), ['laptop']);
}
{
  const b = browser();
  await session(b, { [NAS]: [] });
  const { got } = await session(browser(b.store), { [NAS]: [DESK], [DESK]: [NAS] });
  expect('an instance that joined later is taken once a known one lists it', names(got), ['nas', 'desk']);
}
{
  const b = browser();
  await session(b, { [NAS]: [DESK], [DESK]: [NAS] });
  for (const [says, lists] of [['nas', { [NAS]: [DESK, LAPTOP], [DESK]: [NAS] }], ['desk', { [NAS]: [DESK], [DESK]: [NAS, LAPTOP] }]]) {
    const { got } = await session(browser(b.store), { ...lists, [LAPTOP]: [NAS, DESK] });
    expect(`one that only ${says} lists waits until every known one does`, names(got), ['nas', 'desk']);
  }
}
{
  const b = browser();
  await session(b, { [NAS]: [DESK], [DESK]: [NAS] });
  const later = browser(b.store);
  const { got, calls } = await session(later, { [GONE]: [NAS, DESK], [NAS]: [DESK], [DESK]: [NAS] });
  expect('an instance nobody known lists is left out', names(got), ['nas', 'desk']);
  expect('nothing is asked of it', calls.filter((c) => c.startsWith('a')), []);
  const view = await later.ctx.groupInstances();
  expect('and it is not offered as a target', names(view.map((s) => s.instanceId)), ['nas', 'desk']);
  await session(later, { [GONE]: [NAS] }, async ({ call }) => call(GONE, 'POST', '/api/links', '{}')).then(
    () => problems.push('a call to an instance that is not approved went out'),
    () => {},
  );
}
{
  const b = browser();
  const { got } = await session(b, { [GONE]: [NAS], [NAS]: [] });
  expect('where the instances contradict each other nobody is trusted unasked', got, []);
  const offered = await b.ctx.groupInstances();
  expect('both are offered for the user to pick', offered.map((s) => [names([s.instanceId])[0], s.waiting, s.key]), [['gone', true, 'aaaa aaaa aaaa aaaa'], ['nas', true, 'bbbb bbbb bbbb bbbb']]);
  await b.ctx.confirmInstance(NAS);
  const { got: picked } = await session(b, { [GONE]: [NAS], [NAS]: [] });
  expect('the one picked settles it', names(picked), ['nas']);
}
{
  const b = browser();
  const { got } = await session(b, { [GONE]: [NAS], [NAS]: 'pending' });
  expect('an instance that has not approved this browser yet keeps the others from settling it', got, []);
  const { got: approved } = await session(b, { [NAS]: [DESK], [DESK]: [NAS] });
  expect('once it did, the group works without a word', names(approved), ['nas', 'desk']);
}
{
  const b = browser({ defaultInstance: NAS });
  const { got } = await session(b, { [GONE]: [], [NAS]: [DESK], [DESK]: [NAS] });
  expect('the default chosen before vouches for the rest', names(got), ['nas', 'desk']);
}
{
  const b = browser({ defaultInstance: NAS });
  const { got } = await session(b, { [GONE]: [NAS] });
  expect('a stranger does not speak for a default that is away', got, []);
}
{
  const b = browser();
  await session(b, { [NAS]: [DESK, GONE], [DESK]: [NAS, GONE], [GONE]: [NAS, DESK] });
  const { got } = await session(browser(b.store), { [NAS]: [DESK], [DESK]: [NAS], [GONE]: [NAS, DESK] });
  expect('an instance taken out of the group is dropped', names(got), ['nas', 'desk']);
}
{
  const b = browser();
  await session(b, { [NAS]: [GONE], [GONE]: [NAS] });
  const again = browser(b.store);
  await session(again, { [NAS]: [], [GONE]: [] });
  const { got } = await session(browser(b.store), { [GONE]: [] });
  expect('two that disown each other wait for the user, also when one is alone', got, []);
}
{
  const b = browser();
  await session(b, { [NAS]: [DESK], [DESK]: [NAS] });
  const { got } = await session(browser(b.store), { [NAS]: null, [DESK]: [NAS] });
  expect('a known instance that does not answer stays known', names(got), ['nas', 'desk']);
}
{
  const moved = { '/kit/fortress/v1/moved': { status: 200, body: JSON.stringify({ group: HEX('9'), frame: B64, peerAuth: B64 }) } };
  const b = browser();
  await session(b, { [NAS]: [] });
  await session(browser(b.store), { [GONE]: [], [NAS]: [] }, async () => null, { [GONE]: moved });
  expect('new group keys of an instance that is not approved are not taken', b.store.keys.groupKey, HEX('1'));
  await session(browser(b.store), { [GONE]: [] }, async () => null, { [GONE]: moved });
  expect('also when it is the only one there', b.store.keys.groupKey, HEX('1'));
  await session(browser(b.store), { [NAS]: [] }, async () => null, { [NAS]: moved });
  expect('those of an approved one are', b.store.keys.groupKey, HEX('9'));
  const { got } = await session(browser(b.store), { [NAS]: [] });
  expect('and it stays known after the move', names(got), ['nas']);
}
{
  const b = browser();
  await session(b, { [NAS]: [] });
  await session(browser(b.store), { [GONE]: 'removed', [NAS]: [] }, async ({ call }) => call(GONE, 'GET', '/api/queue').catch(() => null));
  expect('a "removed" of an instance that is not approved leaves the group alone', 'keys' in b.store, true);
  await session(browser(b.store), { [NAS]: 'removed' });
  expect('one of an approved instance ends it', ['keys' in b.store, 'approvedInstances' in b.store], [false, false]);
}
{
  const b = browser();
  await session(b, { [GONE]: 'removed', [NAS]: 'pending' }, async () => null);
  expect('one "removed" before the group is known leaves it alone', 'keys' in b.store, true);
  await session(b, { [NAS]: 'removed' }, async () => null);
  expect('a browser every instance turns away is out', 'keys' in b.store, false);
}
{
  const PHRASE = 'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
  const b = browser();
  await session(b, { [NAS]: [] });
  b.store.defaultInstance = NAS;
  await b.ctx.writePhrase(PHRASE);
  expect('other words start over', ['approvedInstances' in b.store, 'defaultInstance' in b.store], [false, false]);
  await session(b, { [NAS]: [] });
  await b.ctx.writePhrase(PHRASE);
  expect('the same words entered again keep the group', b.store.approvedInstances, [NAS]);
}
{
  const PHRASE = 'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
  const allowed = { signinEnabled: true, signinSites: [{ id: 'patreon' }], signinHanded: { [NAS]: {} }, clipWatch: true };
  const what = (s) => [s.signinEnabled, 'signinSites' in s, 'signinHanded' in s, s.clipWatch];
  const typed = browser({ ...allowed });
  await typed.ctx.writePhrase(PHRASE);
  expect('other words typed over the old ones ask again before anything is passed on', what(typed.store), ['ask', false, false, false]);
  const left = browser({ ...allowed });
  await left.ctx.forgetGroup();
  expect('so does a browser that left', what(left.store), ['ask', false, false, false]);
  const off = browser({ ...allowed, signinEnabled: false });
  await off.ctx.forgetGroup();
  expect('sign-ins switched off stay off', off.store.signinEnabled, false);
  const fresh = browser({ clipWatch: false });
  delete fresh.store.keys;
  await fresh.ctx.writePhrase(PHRASE);
  expect('the first group finds the switch as it was', 'signinEnabled' in fresh.store, false);
}
{
  const PHRASE = 'abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about';
  const b = browser();
  await session(b, { [NAS]: [] });
  await session(browser(b.store), { [NAS]: [] }, async ({ call }) => {
    await b.ctx.writePhrase(PHRASE);
    await b.ctx.confirmInstance(DESK);
    b.store.approvedInstances.push(NAS);
    return call(NAS, 'GET', '/api/queue');
  }, { [NAS]: { '/api/queue': 'removed' } });
  expect('a late "removed" from the group left behind does not end the one joined since', b.store.phrase, PHRASE);
}
{
  const code = [...Buffer.from(NAS, 'hex')].map((n) => String(n).padStart(3, '0')).join('');
  const { ctx } = browser();
  expect('a pairing code names the instance that shows it', ctx.instanceOfCode(code), NAS);
  expect('digits that are no id name nobody', [ctx.instanceOfCode('999'.repeat(20)), ctx.instanceOfCode(code.slice(3)), ctx.instanceOfCode('about')], ['', '', '']);
  const b = browser();
  await b.ctx.confirmInstance(NAS);
  const { got } = await session(b, { [GONE]: [NAS, DESK], [NAS]: [DESK], [DESK]: [NAS] });
  expect('that instance settles the group on the first contact', names(got), ['nas', 'desk']);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('approved: ok');
process.exit(0);

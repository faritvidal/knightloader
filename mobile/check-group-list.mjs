// The saved list follows the group without losing a write or doubling a row.
//
// The overview's round reads the list, waits on every instance for many
// seconds and then follows the groups. In that time a scan of the phrase can
// save an instance, or an instance can take this phone out of its group. The
// round must neither dial the group that removed the phone nor save an
// instance a second time. src/api/groupSync.ts and src/storage/connections.ts
// run here as they ship, on a keychain that answers late.
//
// Run by hand and by CI, from mobile/: `node check-group-list.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const src = (...p) => join(here, 'src', ...p);
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const later = () => new Promise((r) => setTimeout(r, 5));
const keychain = new Map();
const SecureStore = {
  getItemAsync: async (k) => (await later(), keychain.get(k) ?? null),
  setItemAsync: async (k, v) => (await later(), void keychain.set(k, v)),
  deleteItemAsync: async (k) => (await later(), void keychain.delete(k)),
};
const closed = [];
const connections = compile(src('storage', 'connections.ts'), {
  'expo-secure-store': SecureStore,
  '../api/relayClient': { closeAllRelayClients: () => {}, closeRelayClient: (url, key) => closed.push(key) },
  '../api/savedConnections': await import(pathToFileURL(src('api', 'savedConnections.ts')).href),
  '../api/seedphrase': { DEFAULT_RELAY_URL: 'wss://project/relay/connect' },
  '../api/moved': { followMove: () => null },
  './relayIdentity': { forgetIdentity: async () => {} },
});

const conn = (id, relayKey, instanceId) => ({
  kind: 'relay',
  id,
  name: instanceId,
  relayUrl: 'wss://relay',
  relayKey,
  relayFrameKey: 'ff',
  instanceId,
});
const ids = async () => (await connections.listConnections()).map((c) => c.id).sort();

// A scan saves Y while a round that had not seen it adds Y as well.
keychain.set('knightloader-connections', JSON.stringify([conn('a', 'home', 'bottich')]));
await Promise.all([
  connections.addConnection(conn('scanned', 'home', 'y')),
  connections.followGroupChange([conn('followed', 'home', 'y')], [], new Map()),
]);
expect('an instance saved twice at once is kept once', await ids(), ['a', 'scanned']);

// Two writes at once both land.
await Promise.all([
  connections.addConnection(conn('b', 'home', 'attic')),
  connections.followGroupChange([], [], new Map([['a', 'Bottich']])),
  connections.addConnection(conn('c', 'home', 'cellar')),
]);
expect('writes at once all land', await ids(), ['a', 'b', 'c', 'scanned']);
expect('and the rename with them', (await connections.listConnections()).find((c) => c.id === 'a')?.name, 'Bottich');

// The round that finds the phone removed from a group.
const dialled = [];
const { followGroups } = compile(src('api', 'groupSync.ts'), {
  './approved': compile(src('api', 'approved.ts'), {}),
  './client': {
    leaveGroup: async () => {},
    relayClientOf: async (c) => {
      dialled.push(c.relayKey);
      return {
        siblings: () => [
          { instanceId: 'bottich', name: 'Bottich', deployment: '', sealed: true },
          { instanceId: `${c.relayKey}-new`, name: 'New', deployment: '', sealed: true },
          { instanceId: 'planted', name: '', deployment: '', sealed: false },
        ],
        settled: () => true,
      };
    },
  },
  './moved': { currentConnection: (c) => c },
  './away': await import(pathToFileURL(src('api', 'away.ts')).href),
  './groupApps': {
    fetchApproved: async () => new Set(['bottich', 'home-new']),
    fetchGroupRoster: async () => ({ apps: [], away: null, members: null, behind: [], routes: {}, from: undefined }),
  },
  '../storage/connections': connections,
});
keychain.set(
  'knightloader-connections',
  JSON.stringify([conn('h1', 'home', 'bottich'), conn('f1', 'friend', 'attic')]),
);
const read = await connections.listConnections();
await connections.removeGroupConnections('wss://relay', 'friend');
await followGroups(read, [read[0]]);
expect('the round dials only the groups still saved', dialled, ['home']);
const home = (await connections.listConnections()).filter((c) => c.relayKey === 'home').map((c) => c.instanceId);
expect('an instance that announced itself under the key is saved', home.includes('home-new'), true);
expect('an announce that did not open under it is not', home.includes('planted'), false);
expect('and saves nothing into the group that removed the phone', (await connections.listConnections()).filter((c) => c.relayKey === 'friend'), []);

if (problems.length) {
  console.error('Following the group:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('ok: the saved list takes writes one at a time, keeps an instance once, saves only what announced itself under the key and leaves a group that removed the phone');

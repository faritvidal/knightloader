// A phone gets connections from an instance that takes no calls itself: it
// opens a port, tells the instance where, and uses only a connection that
// says the token it gave out. The port closes once nobody reads.
//
// src/play/dialBack.ts runs here on node's own sockets, which
// react-native-tcp-socket is modelled on.
//
// Run by hand and by CI, from mobile/: `node check-dial-back.mjs`
import { randomBytes } from 'node:crypto';
import { once } from 'node:events';
import net from 'node:net';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const { DialBack } = compile(join(here, 'src', 'play', 'dialBack.ts'), {
  'expo-crypto': { getRandomBytes: (n) => new Uint8Array(randomBytes(n)) },
  'react-native-tcp-socket': { default: net, __esModule: true },
});

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};
const failure = (p) => p.then(() => 'none', (e) => e.message);
const settled = (ms) => new Promise((r) => setTimeout(r, ms));

const calls = [];
const made = [];
const connect = (address, said) => {
  const [host, port] = address.split(':');
  const s = net.connect({ host, port: Number(port) }, () => s.write(said));
  s.on('error', () => {});
  made.push(s);
  return s;
};
const instance = (n) => async (address, token) => {
  calls.push(address);
  for (let i = 0; i < n; i++) connect(address, `${token}\n`);
};

{
  const back = new DialBack(() => '127.0.0.1');
  const first = await back.take(instance(2));
  const second = await back.take(instance(2));
  expect('two calls need one request', calls.length, 1);
  expect('each has a connection of its own', first !== second, true);

  const heard = once(made[0], 'data');
  const heard2 = once(made[1], 'data');
  first.write('call');
  second.write('call');
  expect('what the phone sends arrives', [String((await heard)[0]), String((await heard2)[0])], ['call', 'call']);
  const answered = once(first, 'data');
  for (const s of made) s.write('answer');
  expect('and the answer comes back', String((await answered)[0]), 'answer');

  const waiting = back.take(instance(1));
  await settled(50);
  expect('while a connection is open the instance makes the next one unasked', calls.length, 1);
  let token = '';
  connect(calls[0], `${'0'.repeat(32)}\n`);
  await settled(50);
  for (const s of made) s.destroy();
  await settled(50);
  const next = back.take(async (address, t) => {
    token = t;
    connect(address, `${t}\n`);
  });
  await waiting;
  expect('a stranger on the network is not taken for the instance', token !== '', true);
  connect(calls[0], `${token}\n`);
  await next;

  back.close();
  const late = connect(calls[0], '');
  expect('nobody gets in once it is closed', await new Promise((r) => {
    late.on('connect', () => r('connected'));
    late.on('error', () => r('refused'));
  }), 'refused');
  calls.length = 0;
  await back.take(instance(1));
  expect('it opens again for the next call', calls.length, 1);
  back.close();
}

{
  const back = new DialBack(() => null);
  expect('without a local network there is no way', await failure(back.take(instance(1))), 'this phone is on no local network');
}

{
  const back = new DialBack(() => '127.0.0.1', 100, 200);
  expect('an instance that cannot is given up at once', await failure(back.take(async () => {
    throw new Error('no such endpoint');
  })), 'no such endpoint');
  expect('one that does not come is given up after a while', await failure(back.take(async () => {})), 'the instance did not connect on the local network');
  calls.length = 0;
  const s = await back.take(instance(2));
  await settled(500);
  expect('a call that takes long keeps its connection', s.destroyed, false);
  s.destroy();
  let refused = false;
  for (let i = 0; i < 30 && !refused; i++) {
    await settled(100);
    refused = (await failure(once(connect(calls[0], ''), 'connect'))) !== 'none';
  }
  expect('a port nobody reads on closes', refused, true);
}

for (const s of made) s.destroy();
if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('ok: an instance connects back to the phone on the local network');

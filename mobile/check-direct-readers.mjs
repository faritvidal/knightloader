// Where a file is read from on the local network. The instance names its
// address there, and the phone connects to it only when it is one of a private
// network and nothing but a path follows, since the phone writes both into the
// request itself. An answer longer than what was asked for is given up on
// before it fills the memory, as its signature is only at the end.
//
// The check compiles src/play/direct.ts with stand-ins for the socket and the
// calls to the instance.
//
// Run by hand and by CI, from mobile/: `node check-direct-readers.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const src = (...p) => compile(join(here, 'src', ...p), {});
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

let url = '';
// What the other end of a connection sends, in pieces.
let sends = [];
let dialled = [];
let written = '';
let destroyed = false;
const TcpSocket = {
  createConnection({ host, port }, connected) {
    dialled.push(`${host}:${port}`);
    const on = {};
    setTimeout(connected);
    return {
      on: (type, f) => (on[type] = f),
      write(data) {
        if (typeof data === 'string') {
          written = data;
          return;
        }
        for (const piece of sends) if (!destroyed) on.data(piece);
        if (!destroyed) on.close();
      },
      destroy: () => (destroyed = true),
    };
  },
};
const { directReaders } = compile(join(here, 'src', 'play', 'direct.ts'), {
  'expo-crypto': { getRandomBytes: (n) => new Uint8Array(n), AESEncryptionKey: {}, AESSealedData: {}, CryptoDigestAlgorithm: {} },
  'react-native-tcp-socket': { __esModule: true, default: TcpSocket },
  '../api/base64': src('api', 'base64.ts'),
  '../../modules/watch': { KnightWatch: null },
  '../api/client': { request: async () => ({ url }) },
  '../api/moved': { currentConnection: (c) => c },
  '../api/relayFrame': { sealSignedCall: () => 'AAAA' },
  '../api/sha256': src('api', 'sha256.ts'),
  '../net/localHost': src('net', 'localHost.ts'),
  '../storage/relayIdentity': { memberOptions: async () => ({ selfId: 'phone-1', memberSeed: new Uint8Array(32) }) },
  './dialBack': { DialBack: class {} },
  './directStream': {
    STREAM_PREFIX: '/stream',
    directSignature: () => 'tag',
    readAnswer: async (raw) => ({ status: 200, bytes: raw }),
  },
});
const conn = { relayKey: 'k', peerAuthKey: '00', relayFrameKey: '00', instanceId: 'nas' };

/** Reads through the first reader for an instance at `address`, null where only the phone's own port is left. */
async function read(address, answer = [new Uint8Array(10)]) {
  url = address;
  sends = answer;
  dialled = [];
  written = '';
  destroyed = false;
  const readers = await directReaders(conn, '7', '', '/api');
  if (readers.length === 1) return null;
  const bytes = await readers[0](0, 1024).catch(() => null);
  return { at: dialled[0], line: written.split('\r\n')[0], got: bytes?.length ?? null, destroyed };
}

const HEAD = 'POST /api/group/call HTTP/1.0';
expect('an instance at home', await read('http://192.168.1.5:8749'), { at: '192.168.1.5:8749', line: HEAD, got: 10, destroyed: false });
expect('one under a base path', (await read('http://10.1.2.3/apps/knight-loader/'))?.line, 'POST /apps/knight-loader/api/group/call HTTP/1.0');
for (const at of [
  'http://127.0.0.1:9666',
  'http://169.254.169.254',
  'http://8.8.8.8',
  'http://files.example:80',
  'http://192.168.1.1.files.example',
  'http://192.168.1.1/x HTTP/1.0\r\nX-A: b\r\n\r\n',
  'http://192.168.1.1/x y',
]) {
  expect(`nothing is sent to ${JSON.stringify(at)}`, await read(at), null);
}
const endless = Array.from({ length: 1000 }, () => new Uint8Array(1 << 16));
const cut = await read('http://192.168.1.5:8749', endless);
expect('an answer without end is given up on', [cut.got, cut.destroyed], [null, true]);

if (problems.length) {
  console.error('Direct readers:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('ok: the phone reads a file only from an address of a private network, and no more of it than it asked for');

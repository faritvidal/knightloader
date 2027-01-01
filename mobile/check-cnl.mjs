// A page hands links to a downloader on the same phone by posting them to
// 127.0.0.1:9666, and the app answers there as the instance's own listener
// (internal/cnl) does: the probes a page sends before it shows its
// button, the preflight Chrome asks for before a public page may reach the
// phone, and the two submissions, plain and encrypted. A submission becomes
// links waiting for a tap, never a download by itself, since any page may post.
//
// The check compiles src/cnl/cnlHttp.ts with the Babel Expo installs and runs
// it on the real base64 helpers and the real AES, against payloads node's own
// AES encrypts.
//
// Run by hand and by CI, from mobile/: `node check-cnl.mjs`
import { createCipheriv } from 'node:crypto';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import * as aes from '@noble/ciphers/aes.js';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const base64 = compile(join(here, 'src', 'api', 'base64.ts'), {});
const { cnlRequestOf, answerCnl, cnlLinks } = compile(join(here, 'src', 'cnl', 'cnlHttp.ts'), {
  '@noble/ciphers/aes.js': aes,
  '../api/base64': base64,
  '../net/localHost': compile(join(here, 'src', 'net', 'localHost.ts'), {}),
});

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const HEX = '31323334353637383930616263646566';
const KEY = Buffer.from(HEX, 'hex');

// Zero padding unless pkcs says otherwise, as both occur in the wild.
const seal = (text, pkcs = false) => {
  let plain = Buffer.from(text, 'utf8');
  if (!pkcs) plain = Buffer.concat([plain, Buffer.alloc((16 - (plain.length % 16)) % 16)]);
  const c = createCipheriv('aes-128-cbc', KEY, KEY);
  c.setAutoPadding(pkcs);
  return Buffer.concat([c.update(plain), c.final()]).toString('base64');
};

const sealBytes = (plain) => {
  const padded = Buffer.concat([plain, Buffer.alloc((16 - (plain.length % 16)) % 16)]);
  const c = createCipheriv('aes-128-cbc', KEY, KEY);
  c.setAutoPadding(false);
  return Buffer.concat([c.update(padded), c.final()]).toString('base64');
};

const jk = `function f(){ return '${HEX}';}`;
const two = 'https://a.example/1\r\nhttps://b.example/2';

expect('a zero-padded payload', cnlLinks(jk, seal(two)), ['https://a.example/1', 'https://b.example/2']);
expect('a PKCS#7-padded payload', cnlLinks(jk, seal(two, true)), ['https://a.example/1', 'https://b.example/2']);
expect('the bare hex as jk', cnlLinks(HEX, seal(two)), ['https://a.example/1', 'https://b.example/2']);
expect('jk in double quotes', cnlLinks(`function f(){return "${HEX}"}`, seal(two)), ['https://a.example/1', 'https://b.example/2']);
expect('no key in jk', cnlLinks('function f(){ return 42; }', seal(two)), []);
expect('a payload that is not whole blocks', cnlLinks(jk, Buffer.from('short').toString('base64')), []);
expect('a magnet stays out', cnlLinks(jk, seal('magnet:?xt=urn:btih:abc\nhttps://a.example/1')), ['https://a.example/1']);
expect(
  'nor behind another link, where the server would split it off',
  cnlLinks(jk, seal('https://a.example/x|MAGNET:?xt=urn:btih:abc https://a.example/y"magnet:?xt=urn:btih:abc https://a.example/1')),
  ['https://a.example/1'],
);
expect('noise glued to the first link', cnlLinks(jk, seal('\x07\x91abchttps://a.example/1 ftp://b.example/f')), [
  'https://a.example/1',
  'ftp://b.example/f',
]);
expect('a lead byte of noise right before the first link', cnlLinks(jk, sealBytes(Buffer.concat([Buffer.from([0xe0]), Buffer.from('https://a.example/1')]))), [
  'https://a.example/1',
]);
expect('a link with letters beyond ASCII', cnlLinks(jk, seal('https://a.example/Über')), ['https://a.example/Über']);
expect('words that are no links', cnlLinks(jk, seal('hello world https://a.example/1')), ['https://a.example/1']);

const form = (fields) =>
  Object.entries(fields)
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
    .join('&');
const raw = (method, target, body = '', ...headers) =>
  [`${method} ${target} HTTP/1.1`, 'Host: 127.0.0.1:9666', ...headers, `Content-Length: ${Buffer.byteLength(body)}`, '', body].join(
    '\r\n',
  );
const post = (target, fields) =>
  cnlRequestOf(raw('POST', target, form(fields), 'Content-Type: application/x-www-form-urlencoded'));
const statusOf = (reply) => reply.slice(0, reply.indexOf('\r\n'));
const bodyOf = (reply) => reply.slice(reply.indexOf('\r\n\r\n') + 4);
const headerOf = (reply, name) => {
  const line = reply
    .slice(0, reply.indexOf('\r\n\r\n'))
    .split('\r\n')
    .find((l) => l.toLowerCase().startsWith(name.toLowerCase() + ':'));
  return line ? line.slice(line.indexOf(':') + 1).trim() : null;
};

expect('a head not yet complete', cnlRequestOf('GET / HTTP/1.1\r\nHost: x\r\n'), null);
expect('a body not yet complete', cnlRequestOf('POST /flash/add HTTP/1.1\r\nContent-Length: 20\r\n\r\nurls=ht'), null);
expect('a request without a body', cnlRequestOf(raw('GET', '/jdcheck.js')), { method: 'GET', path: '/jdcheck.js', query: '', body: '', origin: '' });
expect('a body larger than a submission gets', cnlRequestOf('POST /flash/add HTTP/1.1\r\nContent-Length: 9999999\r\n\r\n'), 413);
expect('no request line', cnlRequestOf('nonsense\r\n\r\n'), 400);
expect('a request refused unread', statusOf(answerCnl(413).reply), 'HTTP/1.1 413 Content Too Large');

const probe = answerCnl(cnlRequestOf(raw('GET', '/jdcheck.js')));
expect('the probe a page sends', [statusOf(probe.reply), bodyOf(probe.reply)], ['HTTP/1.1 200 OK', "jdownloader=true;\nvar version='90000';\n"]);
expect('the probe answers any page', headerOf(probe.reply, 'Access-Control-Allow-Origin'), '*');
expect('a probe submits nothing', probe.submission, undefined);
expect('the greeting', bodyOf(answerCnl(cnlRequestOf(raw('GET', '/flash/'))).reply), 'JDownloader\r\n');
expect('the alive probe', bodyOf(answerCnl(cnlRequestOf(raw('GET', '/alive'))).reply), 'JDownloader\r\n');
expect('the FlashGot probe', statusOf(answerCnl(cnlRequestOf(raw('GET', '/flashgot?urls=https://a.example/1'))).reply), 'HTTP/1.1 200 OK');
expect('the FlashGot probe submits nothing', answerCnl(cnlRequestOf(raw('GET', '/flashgot?urls=https://a.example/1'))).submission, undefined);
expect('the cross-domain policy', bodyOf(answerCnl(cnlRequestOf(raw('GET', '/crossdomain.xml'))).reply).includes('<allow-access-from domain="*" />'), true);

const pre = answerCnl(cnlRequestOf(raw('OPTIONS', '/flash/addcrypted2')));
expect('a preflight', statusOf(pre.reply), 'HTTP/1.1 204 No Content');
expect('a preflight lets a public page reach the phone', headerOf(pre.reply, 'Access-Control-Allow-Private-Network'), 'true');
expect('a preflight allows the headers a button adds, like the X-Referer of hide.cx', headerOf(pre.reply, 'Access-Control-Allow-Headers'), '*');

const crypted = answerCnl(post('/flash/addcrypted2', { jk, crypted: seal(two), package: 'Holiday', passwords: 'one\r\ntwo words\n' }));
expect('an encrypted submission', [statusOf(crypted.reply), bodyOf(crypted.reply)], ['HTTP/1.1 200 OK', 'success\r\n']);
expect('an encrypted submission brings its links', crypted.submission, {
  links: ['https://a.example/1', 'https://b.example/2'],
  package: 'Holiday',
  passwords: ['one', 'two words'],
  page: 'null',
});

// A page that form-encodes the base64 by hand leaves its + as is, which the
// form turns into spaces.
const sloppy = cnlRequestOf(raw('POST', '/flash/addcrypted2', `jk=${encodeURIComponent(jk)}&crypted=${seal('https://a.example/1?x=1')}`));
expect('a + left unencoded in the payload', answerCnl(sloppy).submission?.links, ['https://a.example/1?x=1']);

const failed = answerCnl(post('/flash/addcrypted2', { jk: 'nothing', crypted: seal(two) }));
expect('a payload that does not open', [statusOf(failed.reply), failed.submission], ['HTTP/1.1 400 Bad Request', undefined]);

const plain = answerCnl(post('/flash/add', { urls: 'https://a.example/1\nhttps://b.example/2', source: 'https://page.example/' }));
expect('a plain submission', plain.submission, {
  links: ['https://a.example/1', 'https://b.example/2'],
  package: 'https://page.example/',
  passwords: [],
  page: 'null',
});
expect('a plain submission in the query', answerCnl(cnlRequestOf(raw('POST', '/flash/add?urls=https%3A%2F%2Fa.example%2F1&password=pw'))).submission, {
  links: ['https://a.example/1'],
  package: "Click'n'Load",
  passwords: ['pw'],
  page: 'null',
});
expect('a submission without links', statusOf(answerCnl(post('/flash/add', { urls: 'nothing here' })).reply), 'HTTP/1.1 400 Bad Request');
expect('a submission by GET', answerCnl(cnlRequestOf(raw('GET', '/flash/add?urls=https://a.example/1'))).submission, undefined);
expect('a submission by GET is refused', statusOf(answerCnl(cnlRequestOf(raw('GET', '/flash/add?urls=https://a.example/1'))).reply), 'HTTP/1.1 405 Method Not Allowed');
expect('the first version, which carries a DLC', statusOf(answerCnl(post('/flash/addcrypted', { crypted: 'abc' })).reply), 'HTTP/1.1 501 Not Implemented');
expect('another path', statusOf(answerCnl(cnlRequestOf(raw('GET', '/other'))).reply), 'HTTP/1.1 404 Not Found');

// A page on the web may not hand over addresses of the home network, however
// they are written. A page from there may.
const HOME = [
  'http://192.168.1.1/reboot', 'http://user@10.0.0.2/x', 'http://nas/x', 'http://nas.local:8080/x', 'http://127.0.0.1:631/x', 'http://127.1/x',
  'http://2130706433/x', 'http://0x7f.0.0.1/x', 'http://[::1]/x', 'http://[fd00::1]/x', 'http://169.254.1.1/x', 'http://１９２.168.1.1/x',
  'http://192.168.1.1\\@a.example/x', 'http://%31%32%37.0.0.1/x', 'http://a@files.example@192.168.1.1/x', 'http://192.168.1.1|x',
  'http://192.168.1.1!', '(http://192.168.1.1)', 'http://192.168.1.1’',
];
const from = (origin, urls) =>
  answerCnl(cnlRequestOf(raw('POST', '/flash/add', form({ urls: urls.join('\n') }), ...(origin ? [`Origin: ${origin}`] : []))));
const web = ['https://a.example/1', 'https://8.8.8.8/2', 'https://172.32.0.1/3'];
expect('a web page and the home network', from('https://page.example', [...HOME, ...web]).submission?.links, web);
expect('a page that does not say where it is from', from('', [HOME[0], web[0]]).submission?.links, [web[0]]);
expect('nothing but the home network', statusOf(from('https://page.example', HOME).reply), 'HTTP/1.1 400 Bad Request');
expect('the page goes along with its links', from('https://page.example', web).submission?.page, 'https://page.example');
expect('a sandboxed frame names no page', from('null', web).submission?.page, 'null');
expect(
  'an address behind a character that ends a link',
  from('https://page.example', ['https://a.example/x|http://192.168.1.1/y', 'https://a.example/y"https://b.example/z']).submission?.links,
  ['https://a.example/x', 'https://a.example/y', 'https://b.example/z'],
);
expect(
  'a link that carries another address or brackets stays whole',
  from('https://page.example', ['https://a.example/?u=http://192.168.1.1/x', 'https://a.example/x_(y)']).submission?.links,
  ['https://a.example/?u=http://192.168.1.1/x', 'https://a.example/x_(y)'],
);
const sealedBy = (origin, bytes) =>
  answerCnl(cnlRequestOf(raw('POST', '/flash/addcrypted2', form({ jk, crypted: sealBytes(bytes) }), `Origin: ${origin}`))).submission?.links;
expect('typographic quotes in an encrypted payload', sealedBy('https://page.example', Buffer.from('http://192.168.1.1’ https://a.example/1’')), ['https://a.example/1']);
expect(
  'a separator an encrypted payload spells in two bytes',
  sealedBy('https://page.example', Buffer.concat([Buffer.from('https://a.example/x'), Buffer.from([0xc1, 0xbc]), Buffer.from('http://192.168.1.1/y')])),
  ['https://a.example/x'],
);
expect('a page of the home network', from('http://nas.local', [HOME[0]]).submission?.links, [HOME[0]]);

{
  let greet;
  const { startCnl, takeCnl } = compile(join(here, 'src', 'cnl', 'listener.ts'), {
    '@react-native-async-storage/async-storage': { __esModule: true, default: {} },
    'react-native-tcp-socket': {
      __esModule: true,
      default: { createServer: (f) => ((greet = f), { on() {}, close() {}, listen: (_at, ready) => ready() }) },
    },
    '../../modules/watch': { KnightWatch: { listen: () => true, notify() {}, cancel() {} } },
    './cnlHttp': { answerCnl, cnlRequestOf },
  });
  await startCnl({ title: '', text: '', arrived: () => ({ title: '', text: '' }) });
  const send = () => {
    const on = {};
    let answer;
    greet({ on: (type, f) => (on[type] = f), end: (reply) => (answer = statusOf(reply)), destroy() {} });
    on.data(raw('POST', '/flash/add', form({ urls: 'https://a.example/1' })));
    return answer;
  };
  const answers = Array.from({ length: 25 }, send);
  expect('a page that never stops posting is turned away', answers.filter((a) => a === 'HTTP/1.1 200 OK').length, 20);
  expect('and told so', answers[24], 'HTTP/1.1 503 Service Unavailable');
  takeCnl();
  expect('one opened makes room for another', send(), 'HTTP/1.1 200 OK');
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('ok: Click\'n\'Load on the phone');

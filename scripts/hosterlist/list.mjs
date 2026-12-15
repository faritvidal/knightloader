// The hoster list as the README's logo grid and the manual's hoster page show
// it: clients.json, which a test in internal/app writes from the running
// app's own clients and the accounts catalogue, with each entry's name and
// logo from the web interface. A client the interface does not name yet keeps
// the name its code gives it. Nothing here needs a font, so
// check-docs-claims.mjs can import it.

import { createHash } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

export const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (...p) => readFileSync(join(ROOT, ...p), 'utf8');

export const OUT = {
  light: '.github/assets/hosterlist/hosters.svg',
  dark: '.github/assets/hosterlist/hosters-dark.svg',
  docsLight: 'docs/assets/hosterlist/hosters.svg',
  docsDark: 'docs/assets/hosterlist/hosters-dark.svg',
  page: 'docs/hosters.md',
};

export const DOCS_URL = 'https://junkerderprovinz.github.io/knightloader/hosters/';

// The names the task list and the priority card give the backends.
function productNames() {
  const block = read('web', 'src', 'lib', 'resolverLabels.ts').match(/const PRODUCT_NAMES[^{]*\{([\s\S]*?)\r?\n\};/)[1];
  return new Map([...block.matchAll(/^\s*'?([\w-]+)'?: '([^']+)',\r?$/gm)].map((m) => [m[1], m[2]]));
}

// The vector marks of the login picker, by the catalog id they are filed
// under: a debrid service's id or a hoster's main domain.
function catalogMarks() {
  const marksTs = read('web', 'src', 'lib', 'catalogs', 'downloadMarks.ts');
  const marks = new Map();
  for (const m of marksTs.matchAll(/^const (\w+): TileMark = \{([\s\S]*?)\r?\n\};/gm)) {
    const field = (name) => m[2].match(new RegExp(`^\\s*${name}: '([^']+)',`, 'm'))?.[1];
    marks.set(m[1], { svg: field('svg'), wordmark: /^\s*wordmark: true,/m.test(m[2]) });
  }
  const providers = read('web', 'src', 'lib', 'catalogs', 'downloadProviders.ts');
  const byId = new Map();
  for (const m of providers.matchAll(/\{ id: "([^"]+)",[^}]*\bmark: M\.(\w+) \}/g)) {
    if (marks.has(m[2])) byId.set(m[1], marks.get(m[2]));
  }
  return byId;
}

// How each logo bundled with the page stands at rest (LogoTile.rest): in the
// text's colour, lifted on the dark theme or deepened on the light one.
function restOf() {
  const ts = read('web', 'src', 'lib', 'hosterLogos.ts');
  return new Map([...ts.matchAll(/\['([^']+)', \{[^}]*rest: '(\w+)'/g)].map((m) => [m[1], m[2]]));
}

const file = (rel) => (existsSync(join(ROOT, rel)) ? rel : null);

// The best logo the app ships for an entry: the picker's vector mark, then a
// hand-kept service mark, then the bundled hoster logo, then the icon set
// built into the binary. null where there is none.
function logoFor(id, domains, marks, rest) {
  for (const key of [id, ...domains]) {
    if (marks.has(key)) return { kind: 'svg', ...marks.get(key), source: `downloadMarks.ts (${key})` };
  }
  for (const rel of [`web/src/assets/marks/${id}.svg`, `web/src/assets/marks/${id}.png`]) {
    if (file(rel)) return { kind: rel.endsWith('.svg') ? 'svgfile' : 'png', path: rel, source: rel };
  }
  for (const d of domains) {
    const rel = file(`web/public/hosters/${d}.png`);
    if (rel) return { kind: 'png', path: rel, source: rel, rest: rest.get(d) };
  }
  for (const d of domains) {
    for (const dir of ['overrides', 'set']) {
      for (const ext of ['svg', 'png']) {
        const rel = file(`assets/hoster-icons/${dir}/${d}.${ext}`);
        if (rel) return { kind: ext === 'svg' ? 'svgfile' : 'png', path: rel, source: rel };
      }
    }
  }
  return null;
}

const byName = (a, b) => a.name.localeCompare(b.name, 'en', { sensitivity: 'base' });

/** load reads clients.json and gives every entry its name and logo. */
export function load() {
  const clients = JSON.parse(read('scripts', 'hosterlist', 'clients.json'));
  const names = productNames();
  const marks = catalogMarks();
  const rest = restOf();
  const missing = [];
  const hosters = clients.hosters.map((h) => {
    const name = names.get(h.id) ?? h.name;
    if (!name) missing.push(`hoster client "${h.id}" has no name, neither in the code nor in PRODUCT_NAMES of web/src/lib/resolverLabels.ts`);
    return { ...h, name: name ?? h.id, logo: logoFor(h.id, h.domains, marks, rest) };
  });
  const debrid = clients.debrid.map((d) => ({ ...d, logo: logoFor(d.id, [d.site], marks, rest) }));
  return { hosters: hosters.sort(byName), debrid: debrid.sort(byName), missing, clients };
}

/** fingerprint is what the pictures are drawn from, so a stale picture shows. */
export function fingerprint(list) {
  const h = createHash('sha256');
  h.update(read('scripts', 'hosterlist', 'gen.mjs').replace(/\r\n/g, '\n'));
  h.update(read('.github', 'assets', 'section-headers.json').replace(/\r\n/g, '\n'));
  for (const e of [...list.hosters, ...list.debrid]) {
    h.update(`${e.id}\0${e.name}\0`);
    if (e.logo?.svg) h.update(e.logo.svg + e.logo.wordmark);
    if (e.logo?.path) h.update(readFileSync(join(ROOT, e.logo.path)));
    if (e.logo?.rest) h.update(e.logo.rest);
  }
  return h.digest('hex').slice(0, 16);
}

const yes = (b) => (b ? 'Yes' : 'No');
const md = (s) => s.replace(/([*_|])/g, '\\$1');

const SIGN_IN = {
  apiKey: 'API key',
  apiUser: 'API user',
  customerId: 'customer ID',
  email: 'email',
};

function signIn(d) {
  if (d.kind === 'apiKey') return 'API key';
  const user = SIGN_IN[d.userAs] ?? 'username';
  const pass = SIGN_IN[d.passAs] ?? 'password';
  return `${user[0].toUpperCase()}${user.slice(1)} and ${pass}`;
}

/** page is the manual's hoster page. */
export function page(list) {
  const lines = [
    '# Supported hosters and debrid services',
    '',
    '<!-- Written by scripts/hosterlist/gen.mjs from scripts/hosterlist/clients.json. Run it instead of editing this page. -->',
    '',
    `KnightLoader downloads from these ${list.hosters.length} hosters with clients of its own and unlocks links through these ${list.debrid.length} debrid services. A link to any other hoster goes to a debrid service that carries it, or to the headless JDownloader.`,
    '',
    '![Logos of the supported hosters and debrid services](assets/hosterlist/hosters.svg#only-light)',
    '![Logos of the supported hosters and debrid services](assets/hosterlist/hosters-dark.svg#only-dark)',
    '',
    '## Hosters',
    '',
    '**Your login** says whether KnightLoader signs in to the hoster with the account you store for it. Where it does not, its own client downloads without an account.',
    '**Captchas** says whether the hoster can ask for a captcha that KnightLoader then hands to you or to your captcha service.',
    '',
    '| Hoster | Domains | Your login | Captchas |',
    '| --- | --- | --- | --- |',
    ...list.hosters.map((h) => `| ${md(h.name)} | ${h.domains.map((d) => `\`${d}\``).join(', ')} | ${yes(h.login)} | ${yes(h.captcha)} |`),
    '',
    '## Debrid services',
    '',
    'A debrid service unlocks links of many hosters with one account. Store its key or login under **Accounts**.',
    '',
    '| Service | Website | Signs in with |',
    '| --- | --- | --- |',
    ...list.debrid.map((d) => `| ${md(d.name)} | [${d.url.replace(/^https:\/\/|\/$/g, '')}](${d.url}) | ${signIn(d)} |`),
    '',
  ];
  return lines.join('\n');
}

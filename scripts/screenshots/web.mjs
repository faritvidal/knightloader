// The built web interface with every API answer and the live socket's frames
// read from fixtures/, for the scripts that take pictures of it.

import { existsSync, readFileSync } from 'node:fs';
import { dirname, extname, join, normalize } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
export const root = join(here, '..', '..');
const dist = join(root, 'web', 'dist');
const fixtures = join(here, 'fixtures');

// Every timestamp in the fixtures lies shortly before this moment.
const NOW = new Date('2026-09-24T14:30:00Z');

// The address the Instances page prints. Nothing listens there: every request
// is answered by this script. home.arpa is reserved for home networks.
const HOST = 'keep.home.arpa';
export const PORT = 8749;
export const BASE = `http://${HOST}:${PORT}`;

export const MIME = {
  '.css': 'text/css',
  '.html': 'text/html',
  '.js': 'text/javascript',
  '.png': 'image/png',
  '.svg': 'image/svg+xml',
  '.woff2': 'font/woff2',
};

// Logos of the services the pictures show, keyed by host: from Dashboard Icons
// where it has one, else the site's own icon. A made-up host such as
// files.example has none and keeps its monogram.
const icons = join(fixtures, 'icons');

/**
 * fixture reads the answer to one request: fixtures/<path>.json for
 * /api/<path>. A query can pick a narrower file, so ?host=youtube.com on
 * ytdlp/formats reads ytdlp/formats/youtube.com.json when that exists.
 */
function fixture(url) {
  const path = url.pathname.replace(/^\/api\//, '');
  const narrow = [...url.searchParams.values()][0];
  for (const name of narrow ? [join(path, narrow), path] : [path]) {
    const file = join(fixtures, `${name}.json`);
    if (existsSync(file)) return readFileSync(file, 'utf8');
  }
  return null;
}

function json(name) {
  return JSON.parse(readFileSync(join(fixtures, `${name}.json`), 'utf8'));
}

/**
 * wording gives the texts of the English interface as they stand in another
 * language, each as a pattern: one English text can have several translations,
 * and {name} in it stands for anything. A text the interface does not have,
 * such as a file name, stays itself. `start` matches the text's beginning.
 */
export function wording(lang) {
  const texts = (code) => {
    const file = readFileSync(join(root, 'web', 'src', 'lib', 'locales', `${code}.ts`), 'utf8');
    return new Map([...file.matchAll(/^\s+'([^']+)':\s*'((?:[^'\\]|\\.)*)'/gm)].map(([, key, text]) => [key, text.replace(/\\(.)/g, '$1')]));
  };
  const own = texts(lang);
  const words = new Map();
  for (const [key, text] of texts('en')) words.set(text, [...(words.get(text) ?? []), own.get(key)]);
  const pattern = (text) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/\\\{\w+\\\}/g, '.*');
  return (text, { start = false } = {}) => new RegExp(`^(${(words.get(text) ?? [text]).map(pattern).join('|')})${start ? '' : '$'}`);
}

/** iconFile finds the logo of the host or of a domain above it. */
function iconFile(host) {
  for (let h = host; h.includes('.'); h = h.slice(h.indexOf('.') + 1)) {
    for (const ext of ['.svg', '.png']) {
      const file = join(icons, h + ext);
      if (existsSync(file)) return file;
    }
  }
  return null;
}

function hosterIcon(route, host) {
  const file = iconFile(host);
  if (!file) return route.fulfill({ status: 204 });
  return route.fulfill({ contentType: MIME[extname(file)], body: readFileSync(file) });
}

function hosterIcons(route, hosts) {
  const answer = { icons: {}, large: [], none: [], pending: [], retryAfter: 0 };
  for (const host of hosts) {
    const file = iconFile(host);
    if (file) answer.icons[host] = `data:${MIME[extname(file)]};base64,${readFileSync(file, 'base64')}`;
    else answer.none.push(host);
  }
  return route.fulfill({ json: answer });
}

async function answer(route, missing, answers) {
  const request = route.request();
  const url = new URL(request.url());
  const own = answers[`${request.method()} ${url.pathname.slice('/api/'.length)}`];
  if (own !== undefined) {
    return route.fulfill({ json: typeof own === 'function' ? own(JSON.parse(fixture(url) ?? 'null')) : own });
  }
  if (url.pathname === '/api/hosters/icon') return hosterIcon(route, url.searchParams.get('host') ?? '');
  if (url.pathname === '/api/hosters/icons') return hosterIcons(route, url.searchParams.getAll('host'));
  const body = fixture(url);
  if (body !== null) return route.fulfill({ contentType: 'application/json', body });
  // A save the page makes on its own succeeds without changing anything.
  if (request.method() !== 'GET') return route.fulfill({ status: 204 });
  missing.add(url.pathname);
  return route.fulfill({ status: 404 });
}

// The socket opens with the task list and the idle activity counters, as the
// server's does; everything it would send later is left out.
function socket(ws, tasks) {
  ws.send(JSON.stringify({ type: 'snapshot', data: tasks(json('tasks')) }));
  for (const frame of json('ws')) ws.send(JSON.stringify(frame));
}

/** Serves a file of the built web UI, or its index for a page's address. */
function built(route) {
  const file = normalize(join(dist, decodeURIComponent(new URL(route.request().url()).pathname)));
  if (file.startsWith(dist) && extname(file) && existsSync(file)) {
    return route.fulfill({ contentType: MIME[extname(file)] ?? 'application/octet-stream', body: readFileSync(file) });
  }
  const index = readFileSync(join(dist, 'index.html'), 'utf8').replace('<head>', '<head><base href="/">');
  return route.fulfill({ contentType: 'text/html', body: index });
}

/**
 * A page of the web UI in the dark theme with its data on screen. The clock is
 * fixed, and `missing` collects the addresses no fixture answers. `answers` puts
 * a scene's own data in front of the fixtures, keyed like 'GET feeds'; a function
 * gets the fixture and returns the answer. `tasks` does the same for the list the
 * socket sends. `lang` is the interface's language.
 */
export async function openWeb(browser, { path, ready, viewport, scale, answers = {}, tasks = (list) => list, lang = 'en' }, missing) {
  const context = await browser.newContext({
    viewport,
    deviceScaleFactor: scale,
    locale: lang === 'en' ? 'en-US' : lang,
    timezoneId: 'UTC',
    colorScheme: 'dark',
    // The pictures show where each page settles, not a transition halfway.
    reducedMotion: 'reduce',
  });
  await context.clock.setFixedTime(NOW);
  await context.addInitScript((code) => {
    localStorage.setItem('kl-theme', 'dark');
    localStorage.setItem('kl-lang', code);
  }, lang);
  await context.route(`${BASE}/**`, built);
  await context.route('**/api/**', (route) => answer(route, missing, answers));
  await context.routeWebSocket('**/api/ws', (ws) => socket(ws, tasks));

  const page = await context.newPage();
  await page.goto(BASE + path);
  await page.locator(ready).first().waitFor();
  return page;
}

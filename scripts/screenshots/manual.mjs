// Draws the pictures of the manual in docs/assets/screenshots: a card, a window
// or a part of a page of the web UI in web/dist, in the dark theme. The data
// comes from fixtures/ and from the scenes below and is made up.
//
//   cd scripts/screenshots
//   npm install && npx playwright install chromium
//   node manual.mjs                          every picture
//   node manual.mjs rules-list rules-test    only these
//   node manual.mjs --lang de                the German manual's, as <name>.de.png
//
// The scenes name the controls in English, whatever the language.
//
// CHROME_PATH runs a Chromium of your own instead of Playwright's.

import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { chromium } from 'playwright';
import { openWeb, root, wording } from './web.mjs';

const args = process.argv.slice(2);
const lang = args[0] === '--lang' ? args.splice(0, 2)[1] : 'en';
const ui = wording(lang);

const out = join(root, 'docs', 'assets', 'screenshots');
const WIDTH = 1180;
const HEIGHT = 1000;
const MARGIN = 16;

const settings = (change) => ({ 'GET settings': (s) => ({ ...s, ...change }) });
/** Switches a function of the app on, as its card's switch would. */
const feature = (id, detail = {}) => ({
  'GET features': (f) => ({
    ...f,
    modules: f.modules.map((m) => (m.id === id ? { ...m, enabled: true, unset: false, detail: '', detailCode: '', ...detail } : m)),
  }),
});

const button = (page, name) => page.getByRole('button', { name: ui(name) });

const ACCESS = {
  'GET signin/v1/me/sessions': { sessions: [] },
  'GET signin/v1/me/passkeys': { passkeys: [] },
  'GET system/access': { behindProxy: false },
  'GET key': { sealed: true, readable: true, codes: 8, ownPassword: true, password: true },
  'GET signin/v1/me': {
    role: 'admin', via: 'session', owner: true, password: true, twoFactor: false, recoveryLeft: 8, fresh: true, askPassword: false, pinned: false,
  },
  'GET signin/v1/methods/oidc': { services: [] },
  'GET signin/v1/me/tokens': {
    tokens: [
      { id: 't1', name: 'Sonarr', scopes: ['add'], created: '2026-08-02T09:10:00Z', used: '2026-09-24T14:21:00Z' },
      { id: 't2', name: 'Dashboard', scopes: ['status'], created: '2026-06-14T18:30:00Z', used: '2026-09-24T14:29:00Z', expires: '2027-06-14T18:30:00Z' },
    ],
  },
};

const FORTRESS = {
  joined: false, steppedOut: false, phrase: false, device: 'Keep', defaultDevice: 'Keep', passwordSet: true, members: [], permissions: [],
  pairedWith: [], left: [], behind: [], removed: [], removedHere: false, phraseChanged: false,
};
const PAIRING = {
  'GET fortress': FORTRESS,
  'GET relay/config': { mode: 'project', relayUrl: '', connected: true, serve: false, serveClients: 0 },
};

const HOSTERS = {
  'GET hosterauth/hosts': [
    ['1fichier.com', '1fichier'], ['ddownload.com', 'ddownload'], ['katfile.com', 'KatFile'], ['nitroflare.com', 'Nitroflare'],
    ['rapidgator.net', 'Rapidgator'], ['turbobit.net', 'Turbobit'],
  ].map(([id, label]) => ({ id, label })),
  'GET hosterauth/logins': (list) => list.map((login) => ({ ...login, host: 'ddownload.com', label: 'ddownload' })),
};

// Made up, so no real site's login page is in the manual.
const SITE = {
  id: 'openmedia', name: 'Open Media Club', host: 'openmedia.example', loginUrl: 'https://openmedia.example/login', domains: ['openmedia.example'],
  use: 'always', state: 'signedOut', listed: true, waiting: false, source: '', browser: '', unreadable: [], readsBrowsers: false, handsOver: false,
};
const LOGIN_PAGE = `<body style="margin:0;height:100vh;display:grid;place-items:center;background:#eef2f7;font:16px sans-serif;color:#1c2733">
  <div style="width:320px;padding:32px;background:#fff;border-radius:12px;display:grid;gap:14px">
  <b style="font-size:22px">Open Media Club</b><span>Sign in to your account</span>
  <input placeholder="E-mail" style="padding:12px;font-size:15px"><input placeholder="Password" style="padding:12px;font-size:15px">
  <button style="padding:12px;font-size:15px;border:0;border-radius:6px;background:#2563a8;color:#fff">Sign in</button></div></body>`;

const CAPTCHA_ACCOUNTS = {
  ...settings({ captchaSolverOrder: ['2captcha', 'anticaptcha'], captchaSolverOnlyUnwatched: true }),
  'GET accounts': (list) => [
    ...list,
    ...['2captcha', 'anticaptcha'].map((id) => ({
      id, service: id, account: '', label: '', enabled: true, configured: true, fromEnv: false, ok: true, detail: 'credential accepted',
      hosts: 0, tier: '', traffic: { used: 0, limit: 0, unlimited: false }, trafficLeft: '8.40 $', canImport: false, import: false,
    })),
  ],
};

const RULES = {
  'GET settings': (s) => ({
    ...s,
    packagizer: {
      rules: [
        { name: 'Open movies', conditions: [{ field: 'filename', op: 'contains', value: '.mkv' }], action: { downloadDir: '/data/media/films' } },
        { name: 'Podcasts', conditions: [{ field: 'url', op: 'contains', value: '/episodes/' }], action: { downloadDir: '/data/media/podcasts' } },
        { name: 'Linux images', conditions: [{ field: 'filename', op: 'contains', value: '.iso' }], action: { downloadDir: '/data/iso' } },
      ],
    },
  }),
  'POST rules/preview': (p) => ({
    ...p,
    rules: ['Open movies', 'Podcasts', 'Linux images'].map((name, index) => ({ index, name, matched: index ? 0 : 1 })),
    links: p.links.map((l) => ({ ...l, effect: { dir: '/data/media/films', matched: ['Open movies'] } })),
  }),
};

const FEEDS = [
  { url: 'https://podcasts.example.net/night-sky-radio.xml', kind: 'rss', title: 'Night Sky Radio', intervalMinutes: 60 },
  { url: 'https://www.youtube.com/@BlenderOfficial', kind: 'channel', title: 'Blender', intervalMinutes: 180 },
  {
    url: 'mediathek:arte', kind: 'mediathek', title: 'Nature documentaries', intervalMinutes: 720,
    mediathek: { channel: 'ARTE', topic: 'Natur', title: '', quality: 'hd', subtitles: true },
  },
];
const SUBSCRIPTIONS = {
  ...settings({ feeds: FEEDS }),
  ...feature('feeds'),
  'GET feeds': FEEDS.map((f, i) => ({ ...f, polling: true, lastPolledAt: `2026-09-24T14:${10 + i * 6}:00Z`, seeded: true, remembered: 24 - i * 7 })),
};

const SCHEDULE = [
  { name: 'Film night', days: [5, 6], start: '20:00', end: '23:00', action: 'pause' },
  { name: 'Working hours', days: [1, 2, 3, 4, 5], start: '08:00', end: '18:00', action: 'limit', limit: 5 * 1024 * 1024 },
];
const AUTOMATION = {
  'GET eventtargets': [], 'GET eventprograms': [], 'GET mediahooks': [],
  'GET scripts/triggers': [
    'task.done', 'task.failed', 'queue.idle', 'manual', 'link.added', 'package.done', 'extract.done', 'extract.event', 'checksum.failed', 'reconnect.done',
    'account.expired', 'captcha.pending',
  ],
  'GET eventtargets/placeholders': [{ name: 'event', scope: 'always' }, { name: 'instance', scope: 'always' }],
  'GET eventprograms/placeholders': [{ name: 'name', scope: 'always' }, { name: 'file', scope: 'always' }, { name: 'package', scope: 'always' }],
};
const DISCORD = {
  id: 'discord', kind: 'discord', name: 'Family server', enabled: true, on: 'always', events: ['task.done', 'task.failed'],
  discord: { url: 'https://discord.example/api/webhooks/42/token' },
};
const PLEX = { id: 'plex', name: 'Living room', kind: 'plex', url: 'http://192.168.1.20:32400', hasToken: true, host: '192.168.1.20:32400' };
const PLAYBACK = {
  servers: [PLEX],
  kinds: ['plex', 'jellyfin', 'emby'],
  status: {
    enabled: true, active: false, streams: [], servers: [{ id: 'plex', checkedAt: '2026-09-24T14:29:30Z', ok: true }],
  },
};

const MCP_TOOLS = ['get_status', 'list_downloads', 'list_collector', 'add_links', 'start_collector', 'pause_downloads'].map((name) => ({
  name, title: name, scope: 'read',
}));
const mcpClient = (kind, name, lastCall) => ({
  id: kind, kind, tokenId: kind, tokenName: name, scopes: ['read', 'add', 'control'], addedAt: '2026-08-20T10:00:00Z', lastCall,
});

const RELEASES = [
  ['Big.Buck.Bunny.2008.2160p.60fps.x265', 'Open Index', 5.8e9, '2026-09-21T08:00:00Z', 412],
  ['Big.Buck.Bunny.2008.1080p.x264', 'Open Index', 1.9e9, '2026-09-14T08:00:00Z', 963],
  ['Big.Buck.Bunny.Making.Of.720p', 'Archive', 6.4e8, '2026-07-02T08:00:00Z', 58],
  ['Big.Buck.Bunny.Soundtrack.FLAC', 'Archive', 2.1e8, '2026-05-11T08:00:00Z', 131],
];
const INDEXERS = [
  { id: 'open', name: 'Open Index', url: 'https://index.example', enabled: true, hasKey: true },
  { id: 'archive', name: 'Archive', url: 'https://archive.example', enabled: true, hasKey: true },
];
const SEARCH = {
  'GET usenet/indexers': INDEXERS,
  'GET usenet/search': {
    indexers: INDEXERS.map((i) => i.name),
    failures: [],
    results: RELEASES.map(([title, indexer, size, published, grabs], i) => ({
      id: `r${i}`, title, indexer, indexerId: indexer === 'Archive' ? 'archive' : 'open', size, published, grabs,
    })),
  },
};

const JD_PREVIEW = {
  token: 'preview',
  files: [],
  problems: [],
  items: [
    { id: 'a1', group: 'accounts', kind: 'debrid', name: 'Real-Debrid', detail: 'knight', ticked: true },
    { id: 'a2', group: 'accounts', kind: 'hoster', name: 'files.example', detail: 'reader@mail.example', ticked: true },
    { id: 's1', group: 'settings', kind: 'passwords', name: '', count: 4, total: 4, ticked: true },
    { id: 'p1', group: 'packagizer', kind: 'rule', name: 'Open movies', ticked: true },
    { id: 'f1', group: 'filter', kind: 'rule', name: 'No samples', ticked: true },
    { id: 'd1', group: 'downloads', kind: 'package', name: 'Elephants Dream', count: 3, ticked: true },
    { id: 'd2', group: 'downloads', kind: 'package', name: 'Night Sky Radio', count: 12, ticked: false },
  ],
};

const held = (id, name, code, params, rule) => ({
  id, name, url: `https://files.example/d/${id}/${name}`, host: 'files.example', status: 'collected', origin: 'paste', size: 0, downloaded: 0,
  package: '', createdAt: '2026-09-24T14:12:00Z', skipped: true, skipCode: code, skipParams: params, skipReason: '', matchedRules: rule ? [rule] : [],
});

const CAPTCHA_PICTURE = `data:image/svg+xml;base64,${Buffer.from(
  `<svg xmlns="http://www.w3.org/2000/svg" width="280" height="90"><rect width="280" height="90" fill="#e9e4d8"/>
  <g stroke="#8c7f66" stroke-width="2" fill="none"><path d="M0 60Q70 10 140 55T280 30"/><path d="M0 25Q90 80 170 30T280 70"/></g>
  <g font-family="Georgia,serif" font-size="52" fill="#3b3426"><text x="28" y="62" transform="rotate(-8 40 50)">K</text>
  <text x="82" y="66" transform="rotate(6 95 50)">7</text><text x="130" y="60" transform="rotate(-5 145 50)">m</text>
  <text x="192" y="66" transform="rotate(9 205 50)">R</text><text x="236" y="60" transform="rotate(-4 245 50)">4</text></g></svg>`,
).toString('base64')}`;

const dialog = (page) => page.getByRole('dialog').last();
const open = (name) => (page) => page.getByRole('button', { name: ui(name, { start: true }) }).first().click();
const field = (page, name) => dialog(page).getByRole('textbox', { name: ui(name, { start: true }) });
const ACCOUNTS = { path: '/accounts', ready: 'Real-Debrid' };
const COLLECTOR = { path: '/collector', ready: 'Sprite Fright' };

/**
 * One picture each. `ready` is on screen once the page has its data and `act`
 * sets the scene up. `cards` names the cards to cut out by their titles,
 * `window` and `panel` cut out the open dialog, `notice` the notice with that
 * text, and `height` shows the top of the page.
 */
const SCENES = [
  { name: 'accounts-overview', ...ACCOUNTS, answers: HOSTERS, cards: ['Add an account', 'Your accounts'] },
  { name: 'accounts-order', ...ACCOUNTS, cards: ['Download priority order'] },
  {
    name: 'accounts-hoster-login', ...ACCOUNTS, answers: HOSTERS, window: true,
    async act(page) {
      await open('Hoster account')(page);
      await dialog(page).getByRole('button', { name: /^Nitroflare/ }).click();
      await page.waitForTimeout(500);
      await dialog(page).locator('input').nth(0).fill('knight@mail.example');
      await dialog(page).locator('input').nth(1).fill('swordfish-and-chips');
    },
  },
  {
    name: 'accounts-sign-in-here', ...ACCOUNTS, answers: { 'GET sitelogins': [SITE], 'POST signinbrowser/openmedia/open': SITE }, window: true,
    async act(page) {
      const login = await page.context().newPage();
      await login.setViewportSize({ width: 1000, height: 640 });
      await login.setContent(LOGIN_PAGE);
      const frame = await login.screenshot({ type: 'jpeg', quality: 90 });
      await login.close();
      await page.routeWebSocket('**/api/signinbrowser/stream', (ws) => {
        ws.send(JSON.stringify({ type: 'page', host: SITE.host, canGoBack: false }));
        ws.send(frame);
      });
      await button(page, 'Sign in here').first().click();
    },
  },
  { name: 'captchas-order', ...ACCOUNTS, answers: CAPTCHA_ACCOUNTS, cards: ['Captcha priority order'] },
  {
    name: 'captchas-window', ...COLLECTOR, window: true,
    answers: {
      'GET captcha': [
        {
          id: 'c1', source: 'files.example', host: 'files.example', kind: 'image', payload: { dataUrl: CAPTCHA_PICTURE },
          expiresAt: '2026-09-24T14:34:00Z',
        },
      ],
    },
  },
  {
    name: 'getting-links-in-seedbox', ...ACCOUNTS, window: true,
    async act(page) {
      await open('Own server')(page);
      await page.waitForTimeout(500);
      await dialog(page).locator('input').nth(0).fill('seedbox.example.net');
      await dialog(page).locator('input').nth(1).fill('knight');
      await dialog(page).locator('input').nth(2).fill('swordfish-and-chips');
    },
  },
  {
    name: 'usenet-server', ...ACCOUNTS, window: true,
    async act(page) {
      await open('Usenet server')(page);
      await dialog(page).getByRole('button', { name: ui('Other server', { start: true }) }).first().click();
      await field(page, 'Server').fill('news.example');
      await field(page, 'Username').fill('knight');
      await dialog(page).locator('input[type=password]').fill('swordfish-and-chips');
    },
  },
  {
    name: 'usenet-search', ...COLLECTOR, answers: SEARCH, window: true,
    async act(page) {
      await button(page, 'Search indexers').click();
      await dialog(page).locator('input').first().fill('Big Buck Bunny');
      await dialog(page).locator('input').first().press('Enter');
      await page.getByText('Big.Buck.Bunny.2008.1080p').waitFor();
    },
  },
  { name: 'link-collector-list', ...COLLECTOR, width: 1500, height: 900 },
  { name: 'link-collector-quality', ...COLLECTOR, width: 1500, tall: 900, cards: ['Link list'], act: (page) => page.getByText('1080p', { exact: true }).first().click() },
  {
    name: 'link-collector-start-question', ...COLLECTOR, window: true,
    answers: { 'POST tasks/start': { started: 0, skipped: 0, askOffline: 1, askDupes: 2, others: 7 } },
    act: (page) => button(page, 'Start all').click(),
  },
  {
    name: 'link-collector-rejected', ...COLLECTOR, notice: 'No samples',
    tasks: (list) => [
      ...list,
      held('h1', 'tears_of_steel_sample.mkv', 'filterRuleReason', { rule: 'No samples', reason: 'only a short sample' }, 'No samples'),
      held('h2', 'sintel_trailer_480p.mp4', 'downloaded', { name: 'sintel_trailer_480p.mp4', finished: '2026-09-12' }),
    ],
  },
  {
    name: 'getting-links-in-paste', ...COLLECTOR, panel: true,
    async act(page) {
      await button(page, 'Options').click();
      await dialog(page).locator('input').first().fill('Elephants Dream');
    },
  },
  { name: 'downloads-list', path: '/downloads', ready: 'bbb_sunflower', width: 1500, height: 1000 },
  {
    name: 'downloads-remove', path: '/downloads', ready: 'bbb_sunflower', window: true,
    answers: { 'POST tasks/disk-weight': { files: 3, bytes: 4.94e9, archives: 3, archiveBytes: 4.94e9 } },
    async act(page) {
      await page.getByText('Sintel', { exact: true }).first().click();
      await page.keyboard.press('Delete');
    },
  },
  {
    name: 'connecting-tokens', path: '/settings/access', ready: 'Dashboard', cards: ['API tokens'], answers: ACCESS,
  },
  {
    name: 'connecting-pairing', path: '/settings/pairing', ready: 'Relay', height: 1000, answers: PAIRING,
  },
  { name: 'connecting-relay', path: '/settings/pairing', ready: 'Relay', cards: ['Relay'], answers: PAIRING },
  { name: 'browser-tools-apps', path: '/settings/browsertools', ready: 'Firefox', cards: ['Desktop app', 'Phone app', 'Browser extension'] },
  {
    name: 'clicknload-switch', path: '/settings/collector', ready: 'Crawl depth', cards: ['Link intake'],
    answers: feature('cnl', { detail: 'listening on 127.0.0.1:9666', detailCode: 'cnlListening', detailArgs: { address: '127.0.0.1:9666' } }),
  },
  { name: 'where-files-land-folder', path: '/settings/downloads', ready: 'Disk space', cards: ['Location'] },
  {
    name: 'subscriptions-card', path: '/settings/downloads', ready: 'Night Sky Radio', cards: ['Subscriptions'], answers: SUBSCRIPTIONS,
  },
  {
    name: 'where-files-land-archives', path: '/settings/archives', ready: 'Archive passwords', cards: ['Archive extraction'],
    answers: settings({ extractTo: '/data/unpacked', archivePasswords: ['open-movies', 'night-sky', 'files.example'] }),
  },
  { name: 'rules-list', path: '/settings/rules', ready: 'Open movies', answers: RULES, cards: ['Rules, in the order they run'] },
  { name: 'rules-edit', path: '/settings/rules', ready: 'Open movies', answers: RULES, window: true, act: (page) => page.getByText('Linux images').first().click() },
  {
    name: 'rules-test', path: '/settings/rules', ready: 'Open movies', cards: ['Try it on a link'], answers: RULES,
    async act(page) {
      await page.getByLabel(ui('File name')).fill('tears_of_steel_1080p.mkv');
      await page.getByLabel(ui('File name')).blur();
    },
  },
  {
    name: 'automation-timetable', path: '/settings/automation', ready: 'Film night', cards: ['Schedules'],
    answers: {
      ...AUTOMATION, ...feature('scheduler'), ...settings({ schedule: SCHEDULE }),
      'GET schedule': {
        entries: SCHEDULE, state: { paused: false, limit: 5 * 1024 * 1024, quiet: false }, next: '2026-09-24T18:00:00Z', suspended: false,
      },
    },
  },
  {
    name: 'automation-quiet-mode', path: '/settings/automation', ready: 'Living room', cards: ['Quiet mode'],
    answers: {
      ...AUTOMATION, ...feature('playback'),
      ...settings({
        quiet: { speedLimit: 2 * 1024 * 1024, maxConcurrent: 1, uploadLimit: 256 * 1024 },
        playback: { enabled: true, ignoreLocal: false, pausedMinutes: 30, holdExtraction: true },
        playbackServers: [PLEX],
      }),
      'GET playback': PLAYBACK,
    },
  },
  {
    name: 'automation-program', path: '/settings/automation', ready: 'Event programs', window: true,
    answers: {
      ...AUTOMATION,
      ...settings({
        eventPrograms: [
          {
            id: 'p1', name: 'Refresh the media library', enabled: true, triggers: ['task.done'], parallel: 1,
            command: { program: '/scripts/refresh.sh', args: ['%%package%%', '%%file%%'], timeoutSeconds: 60 },
          },
        ],
      }),
    },
    act: (page) => page.getByText('Refresh the media library').click(),
  },
  {
    name: 'automation-target', path: '/settings/automation', ready: 'Event targets', window: true,
    answers: {
      ...AUTOMATION, ...feature('eventtargets'), ...settings({ notifyChannels: [DISCORD] }),
    },
    act: (page) => page.getByRole('button', { name: ui('Edit', { start: true }) }).last().click(),
  },
  {
    name: 'torrents-seeding', path: '/settings/torrents', ready: 'Seed ratio target', cards: ['Seeding'],
  },
  {
    name: 'torrents-interface', path: '/settings/torrents', ready: 'Port & mapping', cards: ['Port & mapping'],
    answers: {
      'GET settings': (s) => ({ ...s, torrent: { ...s.torrent, port: 51413, interface: 'wg0' } }),
      'GET torrents/interfaces': {
        interfaces: [
          { name: 'eth0', up: true, addrs: ['192.168.1.10'] },
          { name: 'wg0', up: true, addrs: ['10.64.0.7'] },
        ],
      },
    },
  },
  { name: 'torrents-debrid', path: '/settings/torrents', ready: 'Through a debrid service', cards: ['Through a debrid service'] },
  {
    name: 'mcp-card', path: '/settings/integrations', ready: 'Claude Desktop', cards: ['MCP server'],
    answers: {
      'GET mcp': {
        path: '/mcp', tools: MCP_TOOLS,
        clients: [mcpClient('claude-desktop', 'Claude Desktop', '2026-09-24T14:18:00Z'), mcpClient('cursor', 'Cursor', '2026-09-23T19:42:00Z')],
      },
    },
  },
  {
    name: 'debrid-drive-card', path: '/settings/integrations', ready: 'Debrid drive', cards: ['Debrid drive'],
    answers: { ...feature('debriddrive'), ...settings({ debridDrive: { enabled: true, refreshMinutes: 5 } }) },
  },
  {
    name: 'sonarr-radarr-switch', path: '/settings/access', ready: 'Download client for Sonarr and Radarr', cards: ['Network'],
    answers: { ...ACCESS, ...feature('downloadclient'), ...settings({ downloadClientApi: true }) },
  },
  {
    name: 'backups-card', path: '/settings/look', ready: 'Automatic backups', cards: ['Automatic backups'],
    answers: {
      ...settings({ backupAuto: true, backupIntervalDays: 1, backupAt: '03:00', backupKeep: 7, backupDir: '/backup/knightloader' }),
      'GET system/backups': {
        dir: '/backup/knightloader', defaultDir: '/data/backups', running: false, nextRunAt: '2026-09-25T03:00:00Z', last: null, locked: true,
        files: ['24', '23'].map((day) => ({ name: `knightloader-2026-09-${day}.zip`, bytes: 1.8e6, createdAt: `2026-09-${day}T03:00:00Z` })),
      },
    },
  },
  {
    name: 'from-jdownloader-preview', path: '/settings/look', ready: 'Move over from JDownloader', window: true,
    answers: { 'POST jdimport/read': JD_PREVIEW },
    act: (page) => page.locator('.glim-card', { has: page.getByRole('heading', { name: ui('Move over from JDownloader', { start: true }) }) }).last().locator('input[type=file]').first()
      .setInputFiles({ name: 'cfg.zip', mimeType: 'application/zip', buffer: Buffer.from('zip') }),
  },
];

/** The box around the scene's cards, window or notice, or null for the top of the page. */
async function box(page, scene) {
  // The next card starts right under a notice.
  const margin = scene.notice ? 8 : MARGIN;
  if (scene.height) return { x: 0, y: 0, width: scene.width ?? WIDTH, height: scene.height };
  let parts;
  if (scene.window) parts = [page.locator('.glim-modal-card').last()];
  else if (scene.panel) parts = [dialog(page)];
  else if (scene.notice) parts = [page.locator('.glim-card', { hasText: scene.notice }).last()];
  else parts = scene.cards.map((title) => page.locator('.glim-card, .glim-panel', { has: page.getByRole('heading', { name: ui(title, { start: true }) }) }).last());
  // A card beside a taller one is drawn at its own height.
  if (scene.cards?.length === 1) {
    await parts[0].evaluate((el) =>
      Object.assign(el.style, { width: `${el.offsetWidth}px`, alignSelf: 'start', height: 'auto', flex: 'none' }),
    );
  }
  const boxes = [];
  for (const part of parts) boxes.push(await part.boundingBox());
  const left = Math.min(...boxes.map((b) => b.x)) - margin;
  const top = Math.max(0, Math.min(...boxes.map((b) => b.y)) - margin);
  return {
    x: left,
    y: top,
    width: Math.max(...boxes.map((b) => b.x + b.width)) + margin - left,
    height: Math.max(...boxes.map((b) => b.y + b.height)) + margin - top,
  };
}

async function draw(browser, scene) {
  const missing = new Set();
  const file = `${scene.name}${lang === 'en' ? '' : `.${lang}`}.png`;
  // Tall enough that no card of a settings page scrolls out of the picture.
  const height = scene.tall ?? (scene.cards ? 5000 : HEIGHT);
  const page = await openWeb(browser, { ...scene, lang, ready: `text=${ui(scene.ready, { start: true })}`, viewport: { width: scene.width ?? WIDTH, height }, scale: 2 }, missing);
  try {
    if (scene.act) await scene.act(page);
    await page.evaluate(() => document.fonts.ready);
    await page.mouse.move(0, 0);
    await page.waitForTimeout(1500);
    await page.screenshot({ path: join(out, file), clip: await box(page, scene) });
    console.log(`${file}${missing.size ? `  without data: ${[...missing].join(' ')}` : ''}`);
  } finally {
    await page.context().close();
  }
}

const queue = SCENES.filter((scene) => !args.length || args.includes(scene.name));
mkdirSync(out, { recursive: true });
const browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {});
const failed = [];
await Promise.all(
  Array.from({ length: 4 }, async () => {
    for (let scene = queue.shift(); scene; scene = queue.shift()) {
      await draw(browser, scene).catch((error) => failed.push(`${scene.name}: ${error.message}`));
    }
  }),
);
await browser.close();
if (failed.length) {
  console.error(failed.join('\n'));
  process.exitCode = 1;
}

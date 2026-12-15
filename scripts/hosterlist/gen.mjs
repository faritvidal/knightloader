/**
 * Draws the README's grid of supported hosters and debrid services, one tile
 * per entry with its logo and name, as a light and a dark SVG, and writes the
 * manual's hoster page with a table of each. The pictures go to
 * .github/assets/hosterlist/ and, for the manual, docs/assets/hosterlist/.
 *
 * The entries come from scripts/hosterlist/clients.json, which
 * TestTheHosterListNamesEveryClientAndService in internal/app writes from the
 * app's own hoster clients and the accounts catalogue. Names and logos are the
 * web interface's (see list.mjs). Names are drawn as outlines in the band
 * generator's font, as an <img> loads no web font. check-docs-claims.mjs
 * fails while either output is stale.
 *
 * Deps (global): opentype.js. Run from the repository root:
 *   KL_WRITE_HOSTERLIST=1 go test ./internal/app -run TestTheHosterListNamesEveryClientAndService
 *   node scripts/hosterlist/gen.mjs
 */
import { execSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { basename, dirname, join } from 'node:path';
import { OUT, ROOT, fingerprint, load, page } from './list.mjs';

const require = createRequire(import.meta.url);
const opentype = require(`${execSync('npm root -g').toString().trim()}/opentype.js`);

const config = JSON.parse(readFileSync(join(ROOT, '.github', 'assets', 'section-headers.json'), 'utf8'));
// The same cache file as gen-section-headers.mjs, so the font is fetched once.
const fontPath = join(tmpdir(), 'section-headers-' + basename(decodeURIComponent(new URL(config.font).pathname)));
if (!existsSync(fontPath)) {
  const res = await fetch(config.font);
  if (!res.ok) throw new Error(`font fetch ${res.status}`);
  writeFileSync(fontPath, Buffer.from(await res.arrayBuffer()));
}
const buf = readFileSync(fontPath);
const font = opentype.parse(buf.buffer.slice(buf.byteOffset, buf.byteOffset + buf.byteLength));

// GitHub's own card colours, the comparison table's, so the grid reads as
// part of the page in either theme.
const THEMES = {
  light: { ink: config.light, muted: '#59636e', card: '#f6f8fa', edge: '#d1d9e0', rule: config.light },
  dark: { ink: config.dark, muted: '#9198a1', card: '#151b23', edge: '#3d444d', rule: config.dark },
};

// The band's width, so at width="100%" a name stands about 13px high.
const W = 1280, COLS = 8, GAP = 16;
const TW = (W - (COLS - 1) * GAP) / COLS, TH = 150;
const LOGO_W = TW - 36, LOGO_H = 64, LOGO_Y = 24, NAME_Y = 124, NAME = 20;
const HEAD = 44, HEAD_H = 70, BLOCK_GAP = 40;

const r = (n) => +n.toFixed(2);
const pathData = (p) =>
  p.commands
    .map((c) =>
      c.type === 'Z' ? 'Z'
      : c.type === 'Q' ? `Q${r(c.x1)} ${r(c.y1)} ${r(c.x)} ${r(c.y)}`
      : c.type === 'C' ? `C${r(c.x1)} ${r(c.y1)} ${r(c.x2)} ${r(c.y2)} ${r(c.x)} ${r(c.y)}`
      : `${c.type}${r(c.x)} ${r(c.y)}`)
    .join('');

function shape(s, size) {
  const scale = size / font.unitsPerEm;
  const glyphs = [];
  let x = 0, prev = null;
  for (const ch of s) {
    const g = font.charToGlyph(ch);
    if (prev) x += font.getKerningValue(prev, g) * scale;
    glyphs.push({ g, x });
    x += g.advanceWidth * scale;
    prev = g;
  }
  return { glyphs, width: x };
}

// text draws s with its middle at cx, as small as it has to be to fit width.
function text(s, cx, y, size, fill, width = Infinity) {
  let { glyphs, width: w } = shape(s, size);
  if (w > width) {
    size *= width / w;
    ({ glyphs, width: w } = shape(s, size));
  }
  const x = cx - w / 2;
  return `<path d="${glyphs.map(({ g, x: gx }) => pathData(g.getPath(x + gx, y, size))).join('')}" fill="${fill}"/>`;
}

// A mark's colours stand behind CSS variables, var(--mark-ink, light-dark(a, b)),
// which an SVG drawn as a picture does not resolve.
function resolveColours(svg, theme) {
  return svg
    .replace(/var\(--[\w-]+,\s*(light-dark\([^()]*\)|[^()]*)\)/g, '$1')
    .replace(/light-dark\(\s*([^,()]+?)\s*,\s*([^()]+?)\s*\)/g, (_, l, d) => (theme === 'light' ? l : d));
}

// Each mark keeps its ids apart from the others in the same picture.
function scopeIds(svg, n) {
  const ids = [...svg.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1]);
  for (const id of ids) {
    svg = svg
      .replaceAll(`id="${id}"`, `id="m${n}-${id}"`)
      .replaceAll(`url(#${id})`, `url(#m${n}-${id})`)
      .replaceAll(`href="#${id}"`, `href="#m${n}-${id}"`);
  }
  return svg;
}

// placeSvg puts a whole <svg> document into the box, its aspect kept.
function placeSvg(svg, x, y, w, h) {
  svg = svg.replace(/<\?xml[^>]*\?>\s*/, '').replace(/<!--[\s\S]*?-->\s*/g, '');
  const open = svg.match(/<svg\b[^>]*>/)[0];
  let attrs = open.slice(4, -1).replace(/\s(?:x|y|width|height|xmlns(?::\w+)?)="[^"]*"/g, '');
  if (!/viewBox=/.test(open)) {
    const ow = open.match(/\swidth="([\d.]+)/)?.[1], oh = open.match(/\sheight="([\d.]+)/)?.[1];
    attrs += ` viewBox="0 0 ${ow} ${oh}"`;
  }
  return svg.replace(open, `<svg x="${r(x)}" y="${r(y)}" width="${r(w)}" height="${r(h)}" preserveAspectRatio="xMidYMid meet"${attrs}>`);
}

const FILTERS = {
  light: { ink: (t) => `<feFlood flood-color="${t.ink}"/><feComposite in2="SourceAlpha" operator="in"/>`, deepen: () => slope(0.7) },
  dark: { ink: (t) => `<feFlood flood-color="${t.ink}"/><feComposite in2="SourceAlpha" operator="in"/>`, lift: () => slope(1.55) },
};
// brightness() as HosterIcon's resting logo has it (index.css, glim-mark-lift).
function slope(s) {
  return `<feComponentTransfer><feFuncR type="linear" slope="${s}"/><feFuncG type="linear" slope="${s}"/><feFuncB type="linear" slope="${s}"/></feComponentTransfer>`;
}

function logo(e, x, y, theme, n) {
  const t = THEMES[theme];
  const l = e.logo;
  if (!l) {
    // No logo ships for it: its initial on a ring, in the muted ink.
    const cx = x + LOGO_W / 2, cy = y + LOGO_H / 2;
    return `<circle cx="${r(cx)}" cy="${r(cy)}" r="27" fill="none" stroke="${t.muted}" stroke-width="2.5"/>${text(e.name[0].toUpperCase(), cx, cy + 11, 32, t.muted)}`;
  }
  if (l.kind === 'svg' || l.kind === 'svgfile') {
    const svg = l.kind === 'svg' ? l.svg : readFileSync(join(ROOT, l.path), 'utf8');
    // A wordmark takes the tile's width, or it would stand smaller than the name.
    const [, , vw, vh] = (svg.match(/viewBox="([^"]+)"/)?.[1] ?? '0 0 1 1').split(/[\s,]+/).map(Number);
    const w = vw / vh > 2.5 ? TW - 20 : LOGO_W;
    return placeSvg(scopeIds(resolveColours(svg, theme), n), x - (w - LOGO_W) / 2, y, w, LOGO_H);
  }
  const data = readFileSync(join(ROOT, l.path)).toString('base64');
  const filter = FILTERS[theme][l.rest] ? ` filter="url(#${l.rest})"` : '';
  return `<image x="${r(x)}" y="${r(y)}" width="${LOGO_W}" height="${LOGO_H}" preserveAspectRatio="xMidYMid meet"${filter} href="data:image/png;base64,${data}"/>`;
}

function block(title, entries, top, theme, counter) {
  const t = THEMES[theme];
  const head = shape(title, HEAD).width;
  let out = `${text(title, head / 2, top + 48, HEAD, t.ink)}<rect x="${r(head + 24)}" y="${top + 33}" width="${r(W - head - 24)}" height="2" fill="${t.rule}"/>`;
  const rows = Math.ceil(entries.length / COLS);
  entries.forEach((e, i) => {
    const row = Math.floor(i / COLS);
    const inRow = row === rows - 1 ? entries.length - row * COLS : COLS;
    const left = (W - (inRow * TW + (inRow - 1) * GAP)) / 2;
    const x = left + (i % COLS) * (TW + GAP), y = top + HEAD_H + row * (TH + GAP);
    out += `\n  <g><rect x="${r(x + 0.75)}" y="${r(y + 0.75)}" width="${r(TW - 1.5)}" height="${TH - 1.5}" rx="14" fill="${t.card}" stroke="${t.edge}" stroke-width="1.5"/>`;
    out += logo(e, x + (TW - LOGO_W) / 2, y + LOGO_Y, theme, counter.n++);
    out += text(e.name, x + TW / 2, y + NAME_Y, NAME, t.ink, TW - 20) + '</g>';
  });
  return { svg: out, height: HEAD_H + rows * TH + (rows - 1) * GAP };
}

function draw(list, theme, fp) {
  const counter = { n: 0 };
  const a = block('Hosters', list.hosters, 0, theme, counter);
  const b = block('Debrid services', list.debrid, a.height + BLOCK_GAP, theme, counter);
  const H = a.height + BLOCK_GAP + b.height;
  const t = THEMES[theme];
  const filters = Object.entries(FILTERS[theme])
    .map(([id, f]) => `<filter id="${id}" color-interpolation-filters="sRGB">${f(t)}</filter>`)
    .join('');
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${r(H)}" viewBox="0 0 ${W} ${r(H)}" data-source="${fp}">
  <defs>${filters}</defs>
  ${a.svg}
  ${b.svg}
</svg>
`;
}

const list = load();
if (list.missing.length) {
  for (const m of list.missing) console.error(m);
  process.exit(1);
}
const fp = fingerprint(list);
const write = (rel, s) => {
  mkdirSync(dirname(join(ROOT, rel)), { recursive: true });
  writeFileSync(join(ROOT, rel), s);
};
const light = draw(list, 'light', fp), dark = draw(list, 'dark', fp);
write(OUT.light, light);
write(OUT.dark, dark);
write(OUT.docsLight, light);
write(OUT.docsDark, dark);
write(OUT.page, page(list));
console.log(`${list.hosters.length} hosters, ${list.debrid.length} debrid services, ${fp}`);
for (const e of [...list.hosters, ...list.debrid]) if (!e.logo) console.log(`no logo: ${e.name}`);

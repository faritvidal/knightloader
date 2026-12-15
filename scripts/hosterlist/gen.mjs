/**
 * Draws the README's grid of supported hosters and debrid services, one button
 * per entry with its logo and name as the program's pickers show them, as a
 * light and a dark SVG, and writes the manual's hoster page with a table of
 * each. The pictures go to .github/assets/hosterlist/ and, for the manual,
 * docs/assets/hosterlist/.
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

// The program's README buttons at rest (index.css, glim-readme-btn): the
// surface2 of each theme behind a mark in its own colours.
const THEMES = {
  light: { ink: config.light, button: '#e8e8e8', rule: config.light },
  dark: { ink: config.dark, button: '#393939', rule: config.dark },
};

// A button is the program's 160 by 46.6 at 1.5 canvas units to the CSS pixel,
// so at width="100%" in GitHub's column it stands close to its size there.
const S = 1.5, W = 1280, COLS = 5, GAP_X = 20, GAP_Y = 0.8125 * 16 * S;
const BW = (W - (COLS - 1) * GAP_X) / COLS, BH = BW * (46.6 / 160);
const MARK_X = 14 * S, MARK_W = 32 * S, MARK_H = 25 * S, WORD_H = 26 * S, WORD_W = 112 * S;
const NAME_X = 53 * S, NAME = 16 * S;
const HEAD = 44, HEAD_H = 76, BLOCK_GAP = 48;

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

// text draws s from x, or with its middle at x, as small as it has to be to
// fit width.
function text(s, x, y, size, fill, { width = Infinity, middle = false } = {}) {
  let { glyphs, width: w } = shape(s, size);
  if (w > width) {
    size *= width / w;
    ({ glyphs, width: w } = shape(s, size));
  }
  if (middle) x -= w / 2;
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
function placeSvg(svg, x, y, w, h, align = 'xMidYMid') {
  svg = svg.replace(/<\?xml[^>]*\?>\s*/, '').replace(/<!--[\s\S]*?-->\s*/g, '');
  const open = svg.match(/<svg\b[^>]*>/)[0];
  let attrs = open.slice(4, -1).replace(/\s(?:x|y|width|height|xmlns(?::\w+)?)="[^"]*"/g, '');
  if (!/viewBox=/.test(open)) {
    const ow = open.match(/\swidth="([\d.]+)/)?.[1], oh = open.match(/\sheight="([\d.]+)/)?.[1];
    attrs += ` viewBox="0 0 ${ow} ${oh}"`;
  }
  return svg.replace(open, `<svg x="${r(x)}" y="${r(y)}" width="${r(w)}" height="${r(h)}" preserveAspectRatio="${align} meet"${attrs}>`);
}

const FILTERS = {
  light: { ink: (t) => inked(t), deepen: () => slope(0.7) },
  dark: { ink: (t) => inked(t), lift: () => slope(1.55) },
};
function inked(t) {
  return `<feFlood flood-color="${t.ink}"/><feComposite in2="SourceAlpha" operator="in"/>`;
}
// brightness() as HosterIcon's resting logo has it (index.css, glim-mark-lift).
function slope(s) {
  return `<feComponentTransfer><feFuncR type="linear" slope="${s}"/><feFuncG type="linear" slope="${s}"/><feFuncB type="linear" slope="${s}"/></feComponentTransfer>`;
}

// The program's stand-in for a missing logo (HosterIcon's Monogram): the
// first letter on a tint picked by the name.
function monogram(name, x, y, t) {
  let hue = 0;
  for (const c of name) hue = (hue * 31 + c.charCodeAt(0)) >>> 0;
  const size = MARK_H;
  return `<rect x="${r(x)}" y="${r(y)}" width="${r(size)}" height="${r(size)}" rx="${6 * S}" fill="hsl(${hue % 360} 60% 50%)" fill-opacity="0.22"/>` +
    text(name[0].toUpperCase(), x + size / 2, y + size / 2 + size * 0.2, size * 0.55, t.ink, { middle: true });
}

// mark draws the logo at the button's start and reports whether it writes the
// name out, in which case the button shows it alone.
function mark(e, x, cy, theme, n) {
  const t = THEMES[theme];
  const l = e.logo;
  if (!l) return { svg: monogram(e.name, x, cy - MARK_H / 2, t), word: false };
  if (l.kind === 'svg' || l.kind === 'svgfile') {
    const svg = scopeIds(resolveColours(l.kind === 'svg' ? l.svg : readFileSync(join(ROOT, l.path), 'utf8'), theme), n);
    if (l.wordmark) {
      const [, , vw, vh] = svg.match(/viewBox="([^"]+)"/)[1].split(/[\s,]+/).map(Number);
      const w = Math.min(WORD_W, (WORD_H * vw) / vh), h = (w * vh) / vw;
      return { svg: placeSvg(svg, x, cy - h / 2, w, h), word: true };
    }
    return { svg: placeSvg(svg, x, cy - MARK_H / 2, MARK_W, MARK_H, 'xMinYMid'), word: false };
  }
  const data = readFileSync(join(ROOT, l.path)).toString('base64');
  const filter = FILTERS[theme][l.rest] ? ` filter="url(#${l.rest})"` : '';
  return {
    svg: `<image x="${r(x)}" y="${r(cy - MARK_H / 2)}" width="${MARK_W}" height="${MARK_H}" preserveAspectRatio="xMinYMid meet"${filter} href="data:image/png;base64,${data}"/>`,
    word: false,
  };
}

function block(title, entries, top, theme, counter) {
  const t = THEMES[theme];
  const head = shape(title, HEAD).width;
  let out = `${text(title, 0, top + 48, HEAD, t.ink)}<rect x="${r(head + 24)}" y="${top + 33}" width="${r(W - head - 24)}" height="2" fill="${t.rule}"/>`;
  const rows = Math.ceil(entries.length / COLS);
  entries.forEach((e, i) => {
    const row = Math.floor(i / COLS);
    const inRow = row === rows - 1 ? entries.length - row * COLS : COLS;
    const left = (W - (inRow * BW + (inRow - 1) * GAP_X)) / 2;
    const x = left + (i % COLS) * (BW + GAP_X), y = top + HEAD_H + row * (BH + GAP_Y), cy = y + BH / 2;
    const m = mark(e, x + MARK_X, cy, theme, counter.n++);
    out += `\n  <g><rect x="${r(x)}" y="${r(y)}" width="${r(BW)}" height="${r(BH)}" rx="${r(BH / 2)}" fill="${t.button}"/>${m.svg}`;
    if (!m.word) out += text(e.name, x + NAME_X, cy + NAME * 0.35, NAME, t.ink, { width: BW - NAME_X - 10 * S });
    out += '</g>';
  });
  return { svg: out, height: HEAD_H + rows * BH + (rows - 1) * GAP_Y };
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

// Copies the web interface's picture kit (web/src/components/pictures/kit) into
// src/pictures/kit.ts, since Metro cannot read an SVG file as text the way
// Vite does. Each piece becomes a tree that src/pictures/art.tsx draws with
// react-native-svg, its palette classes turned into the roles the art palette
// colours. check-empty-pictures.mjs fails when the copy and the kit drift.
//
// Run: node mobile/copy-kit.mjs
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
export const KIT_DIR = join(here, '..', 'web', 'src', 'components', 'pictures', 'kit');
export const KIT_FILE = join(here, 'src', 'pictures', 'kit.ts');

const camel = (name) => name.replace(/-(\w)/g, (_, c) => c.toUpperCase());
const value = (v) => (/^-?\d+(\.\d+)?$/.test(v) ? Number(v) : v);

/** parse turns one kit file into its viewBox and its element tree. */
export function parse(svg) {
  const root = { children: [] };
  const open = [root];
  for (const [, close, tag, rest, selfClosing] of svg.matchAll(/<(\/?)([a-zA-Z]+)([^>]*?)(\/?)>/g)) {
    if (close) {
      open.pop();
      continue;
    }
    const attrs = {};
    for (const [, name, v] of rest.matchAll(/([a-zA-Z:-]+)="([^"]*)"/g)) {
      if (name === 'xmlns') continue;
      if (name === 'class') {
        for (const cls of v.split(/\s+/)) {
          const role = cls.match(/^glim-art-(fill|stroke)-(.+)$/);
          if (!role) throw new Error(`unknown class ${cls}`);
          attrs[`${role[1]}Role`] = role[2];
        }
      } else if (name === 'data-kit') attrs.kit = v;
      else attrs[camel(name)] = value(v);
    }
    const node = [tag, attrs];
    open.at(-1).children.push(node);
    if (!selfClosing) {
      node.push([]);
      open.push({ children: node[2] });
    }
  }
  const [svgNode] = root.children;
  return { box: svgNode[1].viewBox.split(' ').map(Number), nodes: svgNode[2] ?? [] };
}

/** kitSource is the whole of kit.ts as this script writes it. */
export function kitSource() {
  const names = readdirSync(KIT_DIR)
    .filter((f) => f.endsWith('.svg'))
    .map((f) => f.slice(0, -4))
    .sort();
  const lines = names.map((name) => {
    const piece = parse(readFileSync(join(KIT_DIR, `${name}.svg`), 'utf8'));
    return `  ${name}: ${JSON.stringify(piece)},`;
  });
  return (
    '// Written by copy-kit.mjs from web/src/components/pictures/kit. Change the\n' +
    '// kit there and run the script again.\n\n' +
    '/** An element: its tag, its attributes, and its children unless it is empty.\n' +
    ' *  fillRole and strokeRole name a colour of the art palette. */\n' +
    'export type KitNode = [tag: string, attrs: Record<string, string | number>, children?: KitNode[]];\n\n' +
    '/** A piece of the kit: its viewBox and what it draws. */\n' +
    'export interface KitPiece {\n  box: number[];\n  nodes: KitNode[];\n}\n\n' +
    `export const KIT = {\n${lines.join('\n')}\n} satisfies Record<string, KitPiece>;\n\n` +
    'export type KitName = keyof typeof KIT;\n'
  );
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  writeFileSync(KIT_FILE, kitSource());
  console.log(`Wrote ${KIT_FILE}`);
}

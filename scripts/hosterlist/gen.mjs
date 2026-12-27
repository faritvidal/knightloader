/**
 * Writes the supported hosters and debrid services into the README, as a list
 * of names behind small logos between its hoster-list markers, and into the manual's hoster page,
 * as the program's brand buttons with a table of each. The logos the page
 * shows as pictures are copied to docs/assets/hosterlist/logos/, the README's
 * small logos go to .github/assets/hosterlist/icons/, and the buttons' look is
 * docs/assets/hosterlist/buttons.css.
 *
 * The entries come from scripts/hosterlist/clients.json, which
 * TestTheHosterListNamesEveryClientAndService in internal/app writes from the
 * app's own hoster clients and the accounts catalogue. Names, logos and tile
 * colours are the web interface's (see list.mjs). check-docs-claims.mjs fails
 * while any output is stale.
 *
 * Run from the repository root:
 *   KL_WRITE_HOSTERLIST=1 go test ./internal/app -run TestTheHosterListNamesEveryClientAndService
 *   node scripts/hosterlist/gen.mjs
 */
import { copyFileSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { basename, join } from 'node:path';
import { OUT, ROOT, load, logoCopies, page, readmeBlock, readmeIcons, readmeList } from './list.mjs';

const list = load();
if (list.missing.length) {
  for (const m of list.missing) console.error(m);
  process.exit(1);
}

const readmePath = join(ROOT, OUT.readme);
const readme = readFileSync(readmePath, 'utf8');
const block = readmeBlock(readme);
if (block === null) {
  console.error(`${OUT.readme} has no hoster-list markers to write the list between`);
  process.exit(1);
}
writeFileSync(readmePath, readme.replace(block, readmeList(list)));
for (const [lang, path] of Object.entries(OUT.pages)) writeFileSync(join(ROOT, path), page(list, lang));

const logos = join(ROOT, OUT.logos);
mkdirSync(logos, { recursive: true });
const copies = logoCopies(list);
const keep = new Set(copies.map((c) => basename(c.to)));
for (const f of readdirSync(logos)) if (!keep.has(f)) rmSync(join(logos, f));
for (const c of copies) copyFileSync(join(ROOT, c.from), join(ROOT, c.to));

const iconDir = join(ROOT, OUT.icons);
mkdirSync(iconDir, { recursive: true });
const icons = readmeIcons(list);
const drawn = new Set(icons.map((i) => basename(i.rel)));
for (const f of readdirSync(iconDir)) if (!drawn.has(f)) rmSync(join(iconDir, f));
for (const i of icons) writeFileSync(join(ROOT, i.rel), i.content);

console.log(`${list.hosters.length} hosters, ${list.debrid.length} debrid services, ${copies.length} logo files, ${icons.length} README icons`);
for (const e of [...list.hosters, ...list.debrid]) if (!e.logo) console.log(`no logo: ${e.name}`);

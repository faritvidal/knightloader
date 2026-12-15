// The options page puts the ground tone and its strength right under the
// theme and OLED, since the tone tints the design chosen there, and apart from
// the accent (GlimStone's rule 56).
//
// Run by CI and by hand: `node extension/check-tone-place.mjs`.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const html = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'src', 'options.html'), 'utf8');
const at = (id) => html.indexOf(`id="${id}"`);
const order = ['themeSeg', 'oled', 'toneChoice', 'toneSeg', 'shapeSeg', 'accentChoice'];
const places = order.map(at);

if (places.includes(-1)) {
  console.error(`options.html lacks ${order[places.indexOf(-1)]}`);
  process.exit(1);
}
if (places.some((p, i) => i > 0 && p < places[i - 1])) {
  console.error(`options.html should read ${order.join(', ')} in that order`);
  process.exit(1);
}
console.log('ok: the ground tone and its strength stand under the theme and OLED, away from the accent');

// A screen's top bar starts below the status bar, however tall it is.
//
// App.tsx draws the app edge to edge and lays the page's ground over the
// status bar, so a top bar that starts inside the inset is hidden under it.
// Every screen takes the space above its bar from useScreenTop in
// src/theme/layout.ts: the usual 56 below a common status bar, and the inset
// with room to spare below a tall one.
//
// Run by hand and by CI, from mobile/: `node check-screen-top.mjs`
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));

const problems = [];
const check = (what, ok) => {
  if (!ok) problems.push(what);
};

let inset = 0;
const layout = compile(join(here, 'src', 'theme', 'layout.ts'), {
  'react-native': { useWindowDimensions: () => ({ width: 400, height: 800 }) },
  'react-native-safe-area-context': { useSafeAreaInsets: () => ({ top: inset, bottom: 48, left: 0, right: 0 }) },
});
const topFor = (top) => {
  inset = top;
  return layout.useScreenTop();
};

for (const top of [0, 24, 36, 48]) {
  const got = topFor(top);
  check(`a ${top} status bar keeps the usual 56 above the bar, got ${got}`, got === 56);
}
for (const top of [52, 58, 67, 90]) {
  const got = topFor(top);
  check(`a ${top} status bar puts the bar below it with room to spare, got ${got}`, got >= top + 8);
}

const sources = ['screens', 'components'].flatMap((dir) =>
  readdirSync(join(here, 'src', dir))
    .filter((f) => f.endsWith('.tsx'))
    .map((f) => join('src', dir, f)),
);
for (const file of sources) {
  check(`${file} sets a fixed space above its top bar instead of useScreenTop`, !/paddingTop: 56\b/.test(readFileSync(join(here, file), 'utf8')));
}

if (problems.length) {
  console.error(`check-screen-top: ${problems.length} problem(s).`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('ok: every top bar starts below the status bar, and a common one keeps the usual 56');

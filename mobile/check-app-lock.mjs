// The app lock closes the app on a cold start and when it comes back after a
// while in the background, and never while the phone's own unlock dialog is the
// thing that sent it there.
//
// src/lock/lockDecision.ts imports nothing at run time, so node strips its
// types and these checks call the real function.
//
// Run by hand and by CI, from mobile/: `node check-app-lock.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { AWAY_MS, shouldLockOnReturn } = await import(
  pathToFileURL(join(here, 'src', 'lock', 'lockDecision.ts')).href
);

const problems = [];
const expect = (what, got, want) => {
  if (got !== want) problems.push(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
};

const base = { enabled: true, asking: false, leftAt: 1_000, now: 1_000 + AWAY_MS + 1 };

expect('a long absence locks', shouldLockOnReturn(base), true);
expect('a short glance does not lock', shouldLockOnReturn({ ...base, now: 1_000 + AWAY_MS }), false);
expect('a switched-off lock never locks', shouldLockOnReturn({ ...base, enabled: false }), false);
expect('the unlock dialog sending the app away does not lock it again', shouldLockOnReturn({ ...base, asking: true }), false);
expect('a start that was never left does not lock here', shouldLockOnReturn({ ...base, leftAt: null }), false);

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('app lock: ok');

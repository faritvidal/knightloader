// The app lock closes the app on a cold start and when it comes back after a
// while in the background, and never while the phone's own unlock dialog is the
// thing that sent it there.
//
// The time away is the phone's own, which setting its clock back does not
// shorten, and the lock is a window above any sheet that was left open.
//
// src/lock/lockDecision.ts imports nothing at run time, so node strips its
// types and these checks call the real function. useAppLock.ts and
// LockScreen.tsx are mounted with stand-ins.
//
// Run by hand and by CI, from mobile/: `node check-app-lock.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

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

{
  let running = 5_000;
  let heard;
  let given = true;
  const { useAppLock } = compile(join(here, 'src', 'lock', 'useAppLock.ts'), {
    'react-native': { AppState: { addEventListener: (_type, f) => ((heard = f), { remove() {} }) } },
    '../../modules/app-lock': { KnightAppLock: { confirm: async () => given, hideContent() {}, elapsed: () => running } },
    './lockDecision': { AWAY_MS, shouldLockOnReturn },
    './lockSetting': { useAppLockSetting: () => ({ ready: true, enabled: true }) },
  });
  let lock;
  const view = mount(() => ((lock = useAppLock('', '')), null));
  await view.settle();
  expect('the phone’s own lock opens the app', lock.locked, false);
  given = false;
  const wall = Date.now;
  heard('background');
  running += AWAY_MS + 1;
  Date.now = () => wall() - 24 * 60 * 60 * 1000;
  heard('active');
  Date.now = wall;
  await view.settle();
  expect('a clock set back does not shorten the absence', lock.locked, true);
}
{
  const { LockScreen } = compile(join(here, 'src', 'lock', 'LockScreen.tsx'), {
    'react-native': { BackHandler: { exitApp() {} }, Modal: 'Modal', StyleSheet: { create: (s) => s }, View: 'View' },
    '../components/glim': { GlimButton: 'GlimButton' },
    '../components/Text': { Text: 'Text' },
    '../i18n/I18nContext': { useT: () => ({ t: (key) => key }) },
    '../theme/AppearanceContext': { useAppearance: () => ({ c: {} }) },
  });
  const windows = (on) => mount(() => LockScreen({ on, onUnlock() {} })).shown().elements.filter((e) => e.type === 'Modal').length;
  expect('the lock is a window above an open sheet', windows(true), 1);
  expect('a start without the lock opens none', windows(false), 0);
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('app lock: ok');

// Back from an instance lands on the overview, Back on the overview leaves the
// app, and the watch only holds back the news of an instance on screen.
//
// src/routes.ts imports nothing at run time, so node strips its types, and
// React Navigation's own stack router plays the actions App.tsx dispatches.
//
// Run by hand and by CI, from mobile/: `node check-routes.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { CommonActions, StackActions, StackRouter } from '@react-navigation/routers';

const here = dirname(fileURLToPath(import.meta.url));
const r = await import(pathToFileURL(join(here, 'src', 'routes.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const routeNames = ['Connections', 'RelayConnect', 'Downloads', 'AddDownload', 'Share', 'Captchas', 'Settings'];
const router = StackRouter({});
const options = { routeNames, routeParamList: {}, routeGetIdList: {} };
const start = (partial) => router.getRehydratedState(partial, options);
const act = (state, action) => router.getStateForAction(state, action, options);
const names = (state) => (state ? state.routes.map((x) => x.name) : null);

let state = start(r.instanceStack());
expect('a cold start on an instance has the overview below it', names(state), ['Connections', 'Downloads']);
state = act(state, StackActions.popTo('Connections'));
expect("the instance's Back badge goes down to the overview", names(state), ['Connections']);
expect("and the overview's Back has nothing to go back to", act(state, CommonActions.goBack()), null);

state = start({ index: 1, routes: [{ name: 'Connections' }, { name: 'RelayConnect' }] });
state = act(state, CommonActions.reset(r.instanceStack()));
expect('a pairing replaces the phrase screen with the instance', names(state), ['Connections', 'Downloads']);
state = act(state, CommonActions.goBack());
expect('so Back from it never shows the words again', names(state), ['Connections']);

state = start({ index: 1, routes: [{ name: 'Connections' }, { name: 'Settings' }] });
state = act(state, CommonActions.reset(r.instanceStack('Captchas')));
expect('a captcha notice opens the list over its instance', names(state), ['Connections', 'Downloads', 'Captchas']);

state = start(r.instanceStack('Downloads', 'collector'));
expect('a share opens on the collector', state.routes[1].params, { tab: 'collector' });

expect('the downloads of an instance are on screen', r.onScreen('Downloads', 'c1'), 'c1');
expect('so is its captcha list', r.onScreen('Captchas', 'c1'), 'c1');
expect('the overview shows no instance', r.onScreen('Connections', 'c1'), null);
expect('nor do the settings', r.onScreen('Settings', 'c1'), null);

if (problems.length) {
  console.error('Where Back goes:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('Routes: an instance opens over the overview, Back leaves it there, and only its own screens hold back its news.');

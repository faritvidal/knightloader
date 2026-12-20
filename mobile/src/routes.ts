// The stacks the app opens an instance in. The overview always lies under an
// instance's screens, so Back leaves the instance for the overview, the
// overview's Back leaves the app, and no screen the person has left keeps
// calling the instance from under another.

export type InstanceScreen = 'Downloads' | 'Captchas';

/** instanceStack opens one instance on `open`, with the overview below it and
 *  its downloads below the captcha list. */
export function instanceStack(open: InstanceScreen = 'Downloads', tab?: 'collector') {
  return {
    index: open === 'Captchas' ? 2 : 1,
    routes: [
      { name: 'Connections' as const },
      { name: 'Downloads' as const, params: tab ? { tab } : {} },
      ...(open === 'Captchas' ? [{ name: 'Captchas' as const }] : []),
    ],
  };
}

/** onScreen is the instance whose tasks or captchas the person is looking at,
 *  so the watch keeps its notices to itself, or null on every other screen. */
export function onScreen(screen: string | undefined, connId: string | null): string | null {
  return screen === 'Downloads' || screen === 'Captchas' ? connId : null;
}

// The kit's sign-in as KnightLoader talks to it: one client for the sign-in
// page, the Security tile and the password question.
import { createSignInApi, type SignInReauth, type SignInReauthState, type SignInResult } from '@glimstone/core';
import { basePath } from '../basePath';

export const signIn = createSignInApi({ root: basePath() + '/' });

/**
 * passwordQuestion is one question for the password, for SignInReauthWindow to
 * draw. answer tries the password. A refusal stays in the window, and ask
 * answers null once the window was closed.
 */
export function passwordQuestion<T>(answer: (password: string) => Promise<SignInResult<T>>) {
  let state: SignInReauthState = { asking: false, password: '', busy: false, error: null, refused: 0 };
  const listeners = new Set<() => void>();
  let waiting: ((value: T | null) => void) | null = null;
  const update = (change: Partial<SignInReauthState>) => {
    state = { ...state, ...change };
    listeners.forEach((fn) => fn());
  };
  const settle = (value: T | null) => {
    const resume = waiting;
    waiting = null;
    update({ asking: false, password: '', busy: false, error: null });
    resume?.(value);
  };

  const reauth: SignInReauth = {
    state: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    set: (password) => update({ password, error: null }),
    async submit() {
      if (!state.asking || state.busy || state.password === '') return;
      update({ busy: true, error: null });
      const r = await answer(state.password);
      if (r.ok) settle(r.value);
      else update({ busy: false, error: r.error, refused: state.refused + 1 });
    },
    cancel: () => settle(null),
  };

  let pending: Promise<T | null> | null = null;
  const ask = (): Promise<T | null> => {
    // Without a window to answer in, the refusal goes back to the caller.
    if (listeners.size === 0) return Promise.resolve(null);
    pending ??= new Promise<T | null>((resolve) => {
      waiting = resolve;
      update({ asking: true, password: '', error: null });
    }).finally(() => (pending = null));
    return pending;
  };
  return { reauth, ask };
}

/**
 * The kit's client asks for the password only before its own changes.
 * KnightLoader's API wants a fresh sign-in too, before a new way in such as
 * joining a fortress, so one question serves both and SignInReauthWindow draws
 * whichever is waiting.
 */
function shareQuestion(kit: SignInReauth) {
  const own = passwordQuestion((password) => signIn.confirm(password));
  const asked = () => (kit.state().asking ? kit : own.reauth);
  const reauth: SignInReauth = {
    state: () => asked().state(),
    subscribe(listener) {
      const stops = [own.reauth.subscribe(listener), kit.subscribe(listener)];
      return () => stops.forEach((stop) => stop());
    },
    set: (password) => asked().set(password),
    submit: () => asked().submit(),
    cancel: () => asked().cancel(),
  };
  return { reauth, ask: async () => (await own.ask()) !== null };
}

const question = shareQuestion(signIn.reauth);

let settingPassword: Promise<unknown> = Promise.resolve();

/** The client SignInReauthWindow and the Security tile share. */
export const reauthClient = {
  ...signIn,
  reauth: question.reauth,
  setPassword(change: Parameters<typeof signIn.setPassword>[0]) {
    const call = signIn.setPassword(change);
    settingPassword = call;
    return call;
  },
};

/**
 * passwordSettled resolves once no password change is on its way. A new
 * password counts before its answer brings this browser a session, and until
 * then every other call is refused.
 */
export async function passwordSettled(): Promise<void> {
  await settingPassword;
}

const READS = new Set(['GET', 'HEAD']);

function pathOf(input: RequestInfo | URL): string {
  const raw = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
  try {
    return new URL(raw, location.href).pathname;
  } catch {
    return raw;
  }
}

/** Whether a refusal is the kit's call for a fresh sign-in that a password answers. */
async function wantsPassword(r: Response): Promise<boolean> {
  if (r.status !== 403) return false;
  try {
    const p = (await r.clone().json()) as { error?: string; askPassword?: boolean };
    return p.error === 'signInAgain' && p.askPassword === true;
  } catch {
    return false;
  }
}

/**
 * retryAfterPassword wraps fetcher so a change to KnightLoader's own API that
 * wants a fresh sign-in asks for the password and runs once more. The kit's
 * own calls ask through its client, and a read is never refused that way.
 */
export function retryAfterPassword(
  fetcher: typeof fetch,
  ask: () => Promise<boolean> = question.ask,
): (input: RequestInfo | URL, init?: RequestInit) => Promise<Response> {
  return async (input, init) => {
    const r = await fetcher(input, init);
    const method = (init?.method ?? (input instanceof Request ? input.method : 'GET')).toUpperCase();
    const path = pathOf(input);
    if (READS.has(method) || !path.includes('/api/') || path.includes('/api/signin/')) return r;
    if (init?.body instanceof ReadableStream || !(await wantsPassword(r))) return r;
    if (!(await ask())) return r;
    return fetcher(input, init);
  };
}

/** askBeforeStaleChanges routes every fetch of the page through retryAfterPassword. */
export function askBeforeStaleChanges(): void {
  window.fetch = retryAfterPassword(window.fetch.bind(window)) as typeof fetch;
}

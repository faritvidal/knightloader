// @vitest-environment jsdom
// The gate asks the kit whether the instance wants a sign-in and shows the app
// or GlimStone's sign-in card.
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { refusal } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { de } from '../lib/locales/de';
import { en } from '../lib/locales/en';
import { reauthClient } from '../lib/signin/kit';
import { readUIState } from '../lib/uistate';
import { AuthGate, gateOpens } from './AuthGate';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const offer = (open: boolean, signedIn: boolean) => ({ open, owner: true, minPassword: 12, signedIn, passkeys: false, services: [] });

describe('gateOpens', () => {
  it('opens for everyone while nobody can sign in', () => {
    expect(gateOpens(offer(true, false))).toBe(true);
  });
  it('opens for a browser that signed in', () => {
    expect(gateOpens(offer(false, true))).toBe(true);
  });
  it('asks a browser that has not signed in', () => {
    expect(gateOpens(offer(false, false))).toBe(false);
  });
  it('opens when the server could not be asked', () => {
    expect(gateOpens(null)).toBe(true);
  });
});

let root: Root;
let host: HTMLDivElement;
let answer: () => Response;

beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn(() => Promise.resolve(answer())),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const json = (body: unknown, status = 200) => () =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

async function render() {
  await act(async () =>
    root.render(
      <I18nProvider>
        <AuthGate>
          <p data-testid="app">the app</p>
        </AuthGate>
      </I18nProvider>,
    ),
  );
}

describe('AuthGate', () => {
  it('shows the app on an open instance', async () => {
    answer = json(offer(true, false));
    await render();
    expect(host.querySelector('[data-testid="app"]')).not.toBeNull();
  });

  it('shows the sign-in card with the forgotten password as a link', async () => {
    answer = json(offer(false, false));
    await render();
    expect(host.querySelector('[data-testid="app"]')).toBeNull();
    expect(host.querySelector('.glim-signin-card')).not.toBeNull();
    expect(host.querySelector('.glim-signin-forgot')?.textContent).toBe('Forgot password?');
  });

  it("says goodbye in the reader's language after a sign-out", async () => {
    localStorage.setItem('kl-lang', 'de');
    sessionStorage.setItem('kl-signin-note', 'bye');
    answer = json(offer(false, false));
    await render();
    await vi.waitFor(() => expect(host.querySelector('.glim-signin-note')?.textContent).toBe(de['signin.bye']));
    localStorage.removeItem('kl-lang');
  });

  it('asks for the password a moved server waits for, until the server has started', async () => {
    let waiting = 3;
    vi.mocked(fetch).mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/api/start-secret')) {
        const { for: what, secret } = JSON.parse(String(init?.body));
        expect(what).toBe('key');
        return secret === 'open sesame' ? Response.json({}) : Response.json({ code: 'startSecret', error: 'no' }, { status: 403 });
      }
      return Response.json(waiting-- > 0 ? { ...offer(true, false), waitsFor: 'key' } : offer(true, false));
    });
    await render();
    expect(host.querySelector('[data-testid="app"]')).toBeNull();
    expect(host.textContent).toContain('Enter the password once, or one of your recovery codes.');

    const submit = async (value: string) => {
      const field = host.querySelector<HTMLInputElement>('#kl-start-password')!;
      await act(async () => {
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field, value);
        field.dispatchEvent(new Event('input', { bubbles: true }));
      });
      await act(async () => {
        host.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      });
    };
    await submit('wrong');
    expect(host.querySelector('[role="alert"]')?.textContent).toBe('This is neither the password nor one of the recovery codes.');
    await submit('open sesame');
    await vi.waitFor(async () => {
      await act(async () => {});
      expect(host.querySelector('[data-testid="app"]')).not.toBeNull();
    }, 5000);
  });

  it('names a host nobody allowed and opens the app once somebody did', async () => {
    let allowed = false;
    vi.mocked(fetch).mockImplementation(async (input) => {
      if (String(input).includes('/api/signin/')) return Response.json(offer(true, false));
      return allowed ? Response.json({}) : Response.json({ code: 'unknownHost', host: 'files.example.com', error: 'no' }, { status: 403 });
    });
    await render();
    expect(host.querySelector('[data-testid="app"]')).toBeNull();
    expect(host.textContent).toContain("KnightLoader doesn't know the name files.example.com yet.");
    expect(host.querySelector<HTMLInputElement>('.glim-copy input')?.value).toBe('knightloader allow-host files.example.com');

    const retry = () => [...host.querySelectorAll('button')].find((b) => b.textContent?.includes('Try again'))!;
    await act(async () => retry().click());
    expect(host.textContent).toContain("files.example.com isn't allowed yet.");
    allowed = true;
    await act(async () => retry().click());
    expect(host.querySelector('[data-testid="app"]')).not.toBeNull();
  });

  it('shows no command for a name that is no host name', async () => {
    vi.mocked(fetch).mockImplementation(async (input) => {
      if (String(input).includes('/api/signin/')) return Response.json(offer(true, false));
      return Response.json({ code: 'unknownHost', host: 'a;reboot;.example.com', error: 'no' }, { status: 403 });
    });
    await render();
    expect(host.textContent).toContain("KnightLoader doesn't know the name a;reboot;.example.com yet.");
    expect(host.querySelector('.glim-copy')).toBeNull();
    expect(host.textContent).not.toContain('allow-host');
  });

  it('asks this instance before it goes by a refused host name', async () => {
    let allowed = true;
    let asked = 0;
    vi.mocked(fetch).mockImplementation(async (input) => {
      if (String(input).includes('/api/signin/')) return Response.json(offer(true, false));
      if (String(input) === '/api/hosts') asked++;
      return allowed ? Response.json({}) : Response.json({ code: 'unknownHost', host: 'files.example.com', error: 'no' }, { status: 403 });
    });
    await render();
    const fromPeer = () =>
      act(async () => {
        await refusal(Response.json({ code: 'unknownHost', host: 'peer.example', error: 'no' }, { status: 403 }));
      });
    await fromPeer();
    await act(async () => {});
    expect(host.querySelector('[data-testid="app"]')).not.toBeNull();

    allowed = false;
    asked = 0;
    await fromPeer();
    await act(async () => {});
    expect(host.querySelector<HTMLInputElement>('.glim-copy input')?.value).toBe('knightloader allow-host files.example.com');
    expect(asked).toBe(1);
  });

  it('brings the card back once a session ends under an open page', async () => {
    answer = json(offer(false, true));
    await render();
    expect(host.querySelector('[data-testid="app"]')).not.toBeNull();
    answer = json(offer(false, false));
    await act(async () => {
      await refusal(new Response('unauthorized', { status: 401 }));
    });
    await act(async () => {});
    expect(host.querySelector('.glim-signin-card')).not.toBeNull();
    expect(host.textContent).toContain('Your session ran out. Please sign in again.');
  });

  it('keeps the app while a first password is being set and its session is still on the way', async () => {
    let set = false;
    let signedIn = false;
    let finish = () => {};
    vi.mocked(fetch).mockImplementation(async (input) => {
      if (String(input).endsWith('/me/password')) {
        set = true;
        await new Promise<void>((resolve) => (finish = resolve));
        signedIn = true;
        return Response.json({ short: false });
      }
      return Response.json(offer(!set, signedIn));
    });
    await render();
    const change = reauthClient.setPassword({ next: 'correct horse battery' });
    await act(async () => {
      await refusal(new Response('unauthorized', { status: 401 }));
    });
    finish();
    await act(async () => {
      await change;
    });
    await act(async () => {});
    expect(host.querySelector('[data-testid="app"]')).not.toBeNull();
  });

  it.each([
    ['the fortress', { active: true }, { phrase: true }, en['signin.resetFortress'].replace('{path}', 'Settings > Pairing')],
    ['its own group', { active: true }, { phrase: false }, en['signin.resetWords'].replace('{path}', 'Settings > Pairing')],
    ['nobody', { active: false }, { phrase: false }, ''],
  ])('says after a reset that the twelve words are new while paired with %s', async (_, group, fortress, sentence) => {
    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/api/connect')) return Response.json(group);
      if (url.endsWith('/api/fortress')) return Response.json(fortress);
      if (url.endsWith('/reset')) return Response.json({ visitor: { role: 'admin' }, removed: { sessions: 1, twoFactor: false, passkeys: 0, tokens: 0, services: 0 } });
      return Response.json(offer(false, false));
    });
    await render();
    await act(async () => host.querySelector<HTMLElement>('.glim-signin-forgot')!.click());
    for (const [name, value] of [['reset-code', 'AAAA-BBBB-CCCC'], ['new', 'correct horse battery'], ['confirm', 'correct horse battery']]) {
      const field = host.querySelector<HTMLInputElement>(`#kl-signin-${name}`)!;
      await act(async () => {
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field, value);
        field.dispatchEvent(new Event('input', { bubbles: true }));
      });
    }
    await act(async () => host.querySelector('form')!.requestSubmit());
    await act(async () => {});
    expect(host.querySelector('[role="status"] p')?.textContent).toBe([en['signin.resetDone'], sentence].filter(Boolean).join(' '));
  });

  it('reads the stored interface state that was refused before the sign-in', async () => {
    let signedIn = false;
    vi.mocked(fetch).mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/uistate')) {
        return signedIn ? Response.json({ 'onboarding.done': true }) : new Response('unauthorized', { status: 401 });
      }
      if (url.endsWith('/login')) {
        signedIn = true;
        return Response.json({ visitor: { name: 'owner' } });
      }
      return Response.json(offer(false, signedIn));
    });
    let state: Record<string, unknown> | undefined;
    void readUIState().then((s) => (state = s));
    await render();

    const field = host.querySelector<HTMLInputElement>('#kl-signin-password')!;
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
      set.call(field, 'correct horse battery');
      field.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => {
      field.form!.requestSubmit();
    });
    await act(async () => {});

    expect(host.querySelector('[data-testid="app"]')).not.toBeNull();
    expect(state).toEqual({ 'onboarding.done': true });
  });
});

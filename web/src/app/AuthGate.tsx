import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { SignInCard, SignInReauthWindow, type SignInCardService } from '@glimstone/react';
import {
  signInCardHandlers,
  signInServiceLabel,
  takeSignInCode,
  type SignInOffer,
  type SignInRemoved,
} from '@glimstone/core';
import { IDENTITY_PROVIDERS } from '@glimstone/core/identityProviders';
import { ApiError, fetchConnect, fetchFortress, fetchHosts, onUnauthorized, onUnknownHost } from '../lib/api';
import { reloadUIState } from '../lib/uistate';
import { Button } from '../components/ui';
import { useT } from '../lib/i18n';
import { IconForward } from '../lib/icons';
import { passwordSettled, reauthClient, signIn } from '../lib/signin/kit';
import { takeSignInNote } from '../lib/signin/note';
import { addressPath } from '../lib/signin/path';
import { words, type PairingWords } from '../lib/signin/words';
import { signInPicture } from '../lib/signInPicture';
import { StartUnlock, waitsForKey } from './StartUnlock';
import { UnknownHost } from './UnknownHost';
import logoUrl from '../assets/logo.svg';

/**
 * gateOpens decides from the kit's offer whether the app shows: nobody can
 * sign in, or this browser is signed in. An offer that did not come, because
 * the server is unreachable, is no locked instance: the app has error states
 * of its own for that.
 */
export function gateOpens(offer: SignInOffer | null): boolean {
  return offer === null || offer.open || offer.signedIn;
}

type Gate =
  | { kind: 'loading' }
  | { kind: 'locked' }
  | { kind: 'app' }
  | { kind: 'unknownHost'; host: string }
  | { kind: 'signIn'; offer: SignInOffer; lapsed: boolean };

// AuthGate shows the app, or the sign-in card when the instance asks for a
// sign-in. While the state is still unknown it renders nothing, so a locked
// instance never flashes the UI it is supposed to be protecting.
export function AuthGate({ children }: { children: ReactNode }) {
  const { t, lang } = useT();
  const [gate, setGate] = useState<Gate>({ kind: 'loading' });

  // Asks this instance whether the host name is allowed and shows the page for
  // an unknown one if not. The refusal reaches onUnknownHost as well, which
  // would ask in a loop.
  const asking = useRef(false);
  const knowsHost = useCallback(async () => {
    asking.current = true;
    try {
      await fetchHosts();
    } catch (e) {
      if (e instanceof ApiError && e.code === 'unknownHost') {
        setGate({ kind: 'unknownHost', host: e.host || location.hostname });
        return false;
      }
    } finally {
      asking.current = false;
    }
    return true;
  }, []);

  // The sign-in answers under any host name, so another call has to tell
  // whether the app opens under this one.
  const enter = useCallback(async () => {
    const open = await knowsHost();
    if (open) setGate({ kind: 'app' });
    return open;
  }, [knowsHost]);

  const ask = useCallback(() => {
    void signIn.options().then((r) => {
      const offer = r.ok ? r.value : null;
      if (offer && waitsForKey(offer)) setGate({ kind: 'locked' });
      else if (offer && !gateOpens(offer)) setGate({ kind: 'signIn', offer, lapsed: false });
      else void enter();
    });
  }, [enter]);
  useEffect(ask, [ask]);
  useEffect(
    () =>
      onUnknownHost(() => {
        if (!asking.current) void knowsHost();
      }),
    [knowsHost],
  );

  // A session can end under an open page: somebody signed out everywhere,
  // changed the password or reset it. The next refused call brings the card
  // back, once the kit confirms the refusal was its own.
  useEffect(
    () =>
      onUnauthorized(() => {
        void passwordSettled().then(signIn.options).then((r) => {
          if (r.ok && !gateOpens(r.value)) setGate({ kind: 'signIn', offer: r.value, lapsed: true });
        });
      }),
    [],
  );

  const allowed = useCallback(async () => {
    const open = await enter();
    if (open) reloadUIState();
    return open;
  }, [enter]);

  const w = useMemo(() => words(t, lang), [t, lang]);

  // The toasts read the interface state from outside the gate, which the
  // server refuses until the sign-in. Their read would otherwise wait out
  // its backoff while the app opens.
  const signedIn = () => {
    reloadUIState();
    setGate({ kind: 'app' });
  };

  const unlocked = () => {
    reloadUIState();
    ask();
  };

  if (gate.kind === 'loading') return null;
  if (gate.kind === 'locked') return <StartUnlock onOpen={unlocked} />;
  if (gate.kind === 'unknownHost') return <UnknownHost host={gate.host} onAgain={allowed} />;
  if (gate.kind === 'signIn') {
    return <SignIn offer={gate.offer} lapsed={gate.lapsed} onSignedIn={signedIn} />;
  }
  return (
    <>
      {children}
      {/* Once, beside every page: it asks before a change that wants a fresh sign-in. */}
      <SignInReauthWindow api={reauthClient} text={w.reauth()} />
    </>
  );
}

/** The sign-in page on GlimStone's sign-in card and the kit's handlers. */
function SignIn({ offer, lapsed, onSignedIn }: { offer: SignInOffer; lapsed: boolean; onSignedIn: () => void }) {
  const { t, lang } = useT();
  const w = useMemo(() => words(t, lang), [t, lang]);
  const [code] = useState(takeSignInCode);
  const [signedOut] = useState(takeSignInNote);
  const note = signedOut ? t('signin.bye') : lapsed ? t('signin.again') : undefined;
  // What a reset took away and whose words it changed, held until the reader
  // has seen it.
  const [reset, setReset] = useState<{ removed: SignInRemoved; newWords: PairingWords | null } | null>(null);

  const all = { ...w.errors(), ...w.arrived(addressPath(t)) } as Record<string, string | undefined>;
  const refused = code ? (all[code] ?? t('signin.failed')) : undefined;

  const first = offer.services[0];
  let service: SignInCardService | undefined;
  if (first) {
    const { name, mark } = signInServiceLabel(first, IDENTITY_PROVIDERS, { services: { unnamed: t('signin.tile.services.unnamed') } });
    service = mark ? { name, mark } : { name };
  }

  const handlers = signInCardHandlers(signIn, {
    words: { errors: w.errors(), failed: t('signin.failed') },
    onSignedIn,
    onReset: (removed) => void pairingWords().then((newWords) => setReset({ removed, newWords })),
  });

  return (
    <SignInCard
      {...signInPicture()}
      logo={logoUrl}
      appName="KnightLoader"
      text={w.card()}
      reset
      minPassword={offer.minPassword}
      note={note}
      error={refused}
      service={service}
      onService={first ? () => location.assign(signIn.serviceAddress(first.id, location.pathname)) : undefined}
      idPrefix="kl-signin"
      autoFocus
      step={reset ? <ResetDone text={w.resetNote(reset.removed, reset.newWords)} onContinue={onSignedIn} /> : undefined}
      onSignIn={handlers.onSignIn}
      onPasskeyOffer={offer.passkeys ? handlers.onPasskeyOffer : undefined}
      onAskCode={handlers.onAskCode}
      onSetPassword={handlers.onSetPassword}
    />
  );
}

/** pairingWords is whose words this instance pairs with, which a reset changes. Null without any, or where it cannot be read. */
async function pairingWords(): Promise<PairingWords | null> {
  try {
    const [group, fortress] = await Promise.all([fetchConnect(), fetchFortress()]);
    if (fortress.phrase) return 'fortress';
    return group.active ? 'group' : null;
  } catch {
    return null;
  }
}

/** ResetDone says what the reset took away before the app opens. */
function ResetDone({ text, onContinue }: { text: string; onContinue: () => void }) {
  const { t } = useT();
  return (
    <div role="status" className="flex flex-col gap-4 text-sm text-stone-text">
      <p>{text}</p>
      <Button icon={<IconForward />} className="w-full" autoFocus onClick={onContinue}>
        {t('auth.reset.continue')}
      </Button>
    </div>
  );
}

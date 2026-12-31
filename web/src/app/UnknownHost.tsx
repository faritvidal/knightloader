import { useEffect, useMemo, useState } from 'react';
import { SignInCard } from '@glimstone/react';
import { CopyField } from '@glimstone/react/CopyField';
import { Button, InfoBubble } from '../components/ui';
import { IconRetry } from '../lib/glyphs';
import { useT } from '../lib/i18n';
import { words } from '../lib/signin/words';
import { signInPicture } from '../lib/signInPicture';
import logoUrl from '../assets/logo.svg';

/** How often the page asks by itself whether the name is allowed. */
const AGAIN_MS = 5000;

/** The names allow-host takes. Whoever points a name here picks it, and the
 *  command is pasted into a shell. */
const HOST_NAME = /^[\w.:-]+$/;

/**
 * UnknownHost is the page under a host name nobody allowed, while nobody has
 * to sign in. It is drawn as the sign-in page. onAgain asks the server once
 * more, opens the app if it can and answers whether it did.
 */
export function UnknownHost({ host, onAgain }: { host: string; onAgain: () => Promise<boolean> }) {
  const { t, lang } = useT();
  const card = useMemo(() => words(t, lang).card(), [t, lang]);
  const [asking, setAsking] = useState(false);
  const [still, setStill] = useState(false);

  useEffect(() => {
    const timer = setInterval(() => {
      if (!document.hidden) void onAgain();
    }, AGAIN_MS);
    return () => clearInterval(timer);
  }, [onAgain]);

  async function again() {
    setAsking(true);
    setStill(false);
    if (await onAgain()) return;
    setAsking(false);
    setStill(true);
  }

  return (
    <SignInCard
      {...signInPicture()}
      logo={logoUrl}
      appName="KnightLoader"
      text={card}
      idPrefix="kl-host"
      autoFocus={false}
      onSignIn={async () => ({ ok: true })}
      step={
        <div className="glim-signin-form text-sm text-stone-text">
          <div className="font-medium">
            <h2 className="inline break-words">{t('hosts.unknown', { host })}</h2> <InfoBubble tip={t('hosts.why')} />
          </div>
          <p className="break-words">{t('hosts.how', { host })}</p>
          {HOST_NAME.test(host) && (
            <div className="flex flex-col gap-1.5">
              <p className="text-xs text-stone-textSub">{t('hosts.command')}</p>
              <CopyField
                value={`knightloader allow-host ${host}`}
                label={t('hosts.command')}
                width="fill"
                text={{ copy: t('common.copy'), copied: t('common.copied') }}
              />
            </div>
          )}
          {still && (
            <p className="glim-signin-note break-words" role="status">
              {t('hosts.still', { host })}
            </p>
          )}
          <Button icon={<IconRetry />} className="w-full" disabled={asking} onClick={() => void again()}>
            {t('common.retry')}
          </Button>
        </div>
      }
    />
  );
}

import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { componentText, fortressText } from '@glimstone/core';
import { Notice } from '@glimstone/react/Notice';
import { Button, InfoBubble } from '../../../components/ui';
import { fetchConnect, putAwayOpenWords, type ConnectInfo } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { IconForward } from '../../../lib/icons';
import { passwordSettled, signIn } from '../../../lib/signin/kit';
import { useToast } from '../../../lib/toast';
import { requestJump } from '../jump';

/**
 * OpenWordsNotice follows the first password: until then anybody who opened
 * this page could read the twelve words, and they still pair.
 */
export function OpenWordsNotice() {
  const { t, lang } = useT();
  const { toast } = useToast();
  const navigate = useNavigate();
  const [open, setOpen] = useState<ConnectInfo['openWords']>();

  useEffect(() => {
    let live = true;
    const read = () =>
      void passwordSettled()
        .then(fetchConnect)
        .then(
          (group) => live && setOpen(group.openWords),
          () => {},
        );
    read();
    const stop = signIn.subscribe(read);
    return () => {
      live = false;
      stop();
    };
  }, []);

  if (!open) return null;

  const page = t('settings.nav.pairing');
  const tip =
    open === 'fortress'
      ? t('signin.openWords.tipFortress', { page, change: fortressText(lang).changePhrase })
      : t('signin.openWords.tipGroup', { page, leave: t('pairing.leave'), create: t('pairing.create') });

  function getNewWords() {
    requestJump({ page: 'pairing', title: open === 'fortress' ? 'pairing.movedTitle' : 'pairing.phraseTitle' });
    navigate('/settings/pairing');
  }

  function putAway() {
    putAwayOpenWords().then(
      () => setOpen(undefined),
      (e: Error) => toast(e.message, 'fail'),
    );
  }

  return (
    <Notice
      tone="warn"
      text={componentText(lang).notice}
      onDismiss={putAway}
      action={
        <Button kind="secondary" icon={<IconForward />} onClick={getNewWords}>
          {t('signin.openWords.action')}
        </Button>
      }
    >
      {t('signin.openWords.notice')}
      <InfoBubble tip={tip} />
    </Notice>
  );
}

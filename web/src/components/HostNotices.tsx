import { componentText } from '@glimstone/core';
import { Notice } from '@glimstone/react/Notice';
import { allowHost, dismissHost, type HostNames } from '../lib/api';
import { useHosts } from '../lib/hosts';
import { useT } from '../lib/i18n';
import { IconCheck } from '../lib/icons';
import { useToast } from '../lib/toast';
import { Button } from './ui';

/** The host names somebody tried to open this instance under, each waiting to be allowed or dismissed. */
export function HostNotices() {
  const { t, lang } = useT();
  const { toast } = useToast();
  const [names, setNames] = useHosts();

  function answer(asked: Promise<HostNames>, done?: string) {
    asked.then(
      (next) => {
        setNames(next);
        if (done) toast(done, 'ok');
      },
      (e: Error) => toast(e.message, 'fail'),
    );
  }

  return names?.waiting?.map((host) => (
    <Notice
      key={host}
      tone="warn"
      text={componentText(lang).notice}
      onDismiss={() => answer(dismissHost(host))}
      action={
        <Button kind="secondary" icon={<IconCheck />} onClick={() => answer(allowHost(host), t('hosts.allowed', { host }))}>
          {t('hosts.allow')}
        </Button>
      }
    >
      {t('hosts.notice', { host })}
    </Notice>
  ));
}

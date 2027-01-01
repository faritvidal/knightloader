import { useState } from 'react';
import { ConnectionRow } from '../../../components/ConnectionRow';
import { Button, Card, FieldError, SectionTitle, TextInput } from '../../../components/ui';
import { ApiError, allowHost, dropHost, type HostNames } from '../../../lib/api';
import { HOST_REFUSALS, useHosts } from '../../../lib/hosts';
import { useT } from '../../../lib/i18n';
import { IconCheck, IconLink } from '../../../lib/icons';

/** HostsCard lists the allowed host names. It shows while a name can be refused or is on the list. */
export function HostsCard({ hue }: { hue: number }) {
  const { t } = useT();
  const [names, setNames] = useHosts();
  const [typed, setTyped] = useState('');
  const [problem, setProblem] = useState('');

  if (!names?.allowed || (!names.asks && names.allowed.length === 0)) return null;

  async function save(change: Promise<HostNames>) {
    try {
      setNames(await change);
      setProblem('');
      return true;
    } catch (e) {
      const known = e instanceof ApiError ? HOST_REFUSALS[e.code as keyof typeof HOST_REFUSALS] : undefined;
      setProblem(known ? t(known) : (e as Error).message);
      return false;
    }
  }

  return (
    <Card hue={hue} className="flex flex-col gap-5">
      <SectionTitle hint={t('hosts.hint')}>{t('hosts.title')}</SectionTitle>
      {names.allowed.length > 0 && (
        <div className="flex flex-col gap-2">
          {names.allowed.map((host) => (
            <ConnectionRow
              key={host}
              name={host}
              mark={<IconLink />}
              text={{ test: '', edit: '', remove: t('accounts.remove') }}
              onRemove={() => void save(dropHost(host))}
            />
          ))}
        </div>
      )}
      <form
        className="flex flex-wrap items-center gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          void save(allowHost(typed.trim())).then((done) => done && setTyped(''));
        }}
      >
        <TextInput
          className="min-w-[12rem] flex-1"
          dir="ltr"
          aria-label={t('hosts.name')}
          placeholder="files.example.com"
          value={typed}
          onChange={(e) => {
            setTyped(e.target.value);
            setProblem('');
          }}
        />
        <Button type="submit" icon={<IconCheck />} disabled={!typed.trim()}>
          {t('hosts.allow')}
        </Button>
      </form>
      {problem && <FieldError role="alert">{problem}</FieldError>}
    </Card>
  );
}

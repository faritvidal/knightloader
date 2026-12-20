import { useEffect, useState, type FormEvent } from 'react';
import { Dropdown } from '../../../components/Dropdown';
import { Button, Card, FieldError, PasswordInput } from '../../../components/ui';
import { ApiError } from '../../../lib/api';
import { useT, type TranslationKey } from '../../../lib/i18n';
import { IconShield } from '../../../lib/icons';
import {
  LOCK_AFTER_CHOICES,
  fetchMasterStatus,
  lockNow,
  removeMasterPassword,
  setLockAfter,
  setMasterPassword,
  type MasterStatus,
} from '../../../lib/masterPassword';
import { SettingRow } from '../controls';

const REFUSED: Record<string, TranslationKey> = {
  masterWrong: 'master.wrong',
  masterTooShort: 'master.tooShort',
  masterNoStore: 'master.noStore',
  masterKeyFromEnv: 'master.keyFromEnv',
};

/**
 * MasterPassword is the desktop app's master password: set, change or remove
 * it, lock the window now and choose when it locks by itself. It shows only
 * where the app answers for one.
 */
export function MasterPassword() {
  const { t } = useT();
  const [status, setStatus] = useState<MasterStatus | null>(null);
  const [current, setCurrent] = useState('');
  const [password, setPassword] = useState('');
  const [repeat, setRepeat] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void fetchMasterStatus().then(setStatus);
  }, []);

  if (!status) return null;

  const words = (err: unknown) => {
    const key = err instanceof ApiError && err.code ? REFUSED[err.code] : undefined;
    return key ? t(key, { n: status.minPassword }) : t('master.failed');
  };

  const run = async (change: () => Promise<MasterStatus>) => {
    setBusy(true);
    setError('');
    try {
      setStatus(await change());
      setCurrent('');
      setPassword('');
      setRepeat('');
    } catch (err) {
      setError(words(err));
    } finally {
      setBusy(false);
    }
  };

  const save = (e: FormEvent) => {
    e.preventDefault();
    if (password !== repeat) {
      setError(t('master.mismatch'));
      return;
    }
    if ([...password].length < status.minPassword) {
      setError(t('master.tooShort', { n: status.minPassword }));
      return;
    }
    void run(() => setMasterPassword(current, password));
  };

  if (!status.available) {
    return (
      <Card hue={5} className="flex flex-col gap-3">
        <SettingRow label={t('master.title')} hint={t('master.hint')}>
          <span className="text-sm text-stone-textSub">{t('master.keyFromEnv')}</span>
        </SettingRow>
      </Card>
    );
  }

  const field = (id: string, label: string, value: string, onChange: (v: string) => void, auto: 'new-password' | 'current-password') => (
    <SettingRow control="long" label={label}>
      <PasswordInput
        id={id}
        value={value}
        onChange={onChange}
        autoComplete={auto}
        showLabel={t('common.showPassword')}
        hideLabel={t('common.hidePassword')}
      />
    </SettingRow>
  );

  return (
    <Card hue={5} className="flex flex-col gap-5">
      <SettingRow label={t('master.title')} hint={t('master.hint')}>
        {status.set && (
          <Button kind="secondary" icon={<IconShield />} onClick={() => void lockNow()}>
            {t('master.lockNow')}
          </Button>
        )}
      </SettingRow>
      <p role="note" className="text-sm text-statusWarn">
        {t('master.warning')}
      </p>
      {status.restart && <p className="text-sm text-stone-textSub">{t('master.restart')}</p>}
      {status.set && (
        <>
          <p className="text-sm text-stone-textSub">{t('master.backups')}</p>
          <SettingRow control="long" label={t('master.lockAfter')} hint={t('master.lockAfterHint')}>
            <Dropdown
              label={t('master.lockAfter')}
              value={String(status.lockAfterMinutes)}
              options={LOCK_AFTER_CHOICES.map((m) => ({ value: String(m), label: t(`master.idle.${m}` as TranslationKey) }))}
              onChange={(v) => void run(() => setLockAfter(Number(v)))}
            />
          </SettingRow>
        </>
      )}
      <form className="flex flex-col gap-4" onSubmit={save}>
        {status.set && field('kl-master-current', t('master.current'), current, setCurrent, 'current-password')}
        {field('kl-master-new', t('master.new'), password, setPassword, 'new-password')}
        {field('kl-master-repeat', t('master.repeat'), repeat, setRepeat, 'new-password')}
        {error && <FieldError role="alert">{error}</FieldError>}
        <div className="flex flex-wrap justify-end gap-3">
          {status.set && (
            <Button
              type="button"
              kind="secondary"
              disabled={busy || !current}
              onClick={() => void run(() => removeMasterPassword(current))}
            >
              {t('master.remove')}
            </Button>
          )}
          <Button type="submit" disabled={busy || !password || (status.set && !current)}>
            {status.set ? t('master.change') : t('master.set')}
          </Button>
        </div>
      </form>
    </Card>
  );
}

import { useCallback, useState } from 'react';
import { useFocusEffect } from '@react-navigation/native';
import { KnightWatch } from '../../modules/watch';
import { cnlListening, setCnlWanted, startCnl, stopCnl } from '../cnl/listener';
import { wordsFor } from '../cnl/useCnl';
import { useT } from '../i18n/I18nContext';
import { askNotifications, notificationsAllowed } from '../watch/watch';
import { GlimRow, GlimToggle, NotchCard } from './glim';

/**
 * The settings card for Click'n'Load: whether the phone takes the links a
 * page's button posts to 127.0.0.1:9666. Absent everywhere but Android.
 */
export function CnlCard({ hue }: { hue: number }) {
  const { t } = useT();
  const [on, setOn] = useState(cnlListening);
  const [refused, setRefused] = useState<string | undefined>();

  useFocusEffect(useCallback(() => setOn(cnlListening()), []));

  if (!KnightWatch) return null;

  const flip = async (next: boolean) => {
    setRefused(undefined);
    if (!next) {
      stopCnl();
      setOn(false);
      await setCnlWanted(false);
      return;
    }
    // The links wait in a notification, so without one they would go nowhere.
    if (!(await notificationsAllowed()) && !(await askNotifications())) {
      setRefused(t('settings.cnlNoNotifications'));
      return;
    }
    const started = await startCnl(wordsFor(t));
    setOn(started);
    if (!started) setRefused(t('settings.cnlBusy'));
    await setCnlWanted(started);
  };

  return (
    <NotchCard title="Click'n'Load" hue={hue} info={t('settings.cnlHint')}>
      <GlimRow
        label={t('settings.cnlListen')}
        sub={refused}
        control={<GlimToggle value={on} label={t('settings.cnlListen')} onChange={(next) => void flip(next)} />}
      />
    </NotchCard>
  );
}

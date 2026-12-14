import { useEffect } from 'react';
import { useT } from '../i18n/I18nContext';
import { cnlWanted, cnlWords, startCnl, type CnlWords } from './listener';

export function wordsFor(t: ReturnType<typeof useT>['t']): CnlWords {
  return {
    title: t('cnl.listening'),
    text: t('cnl.listeningText'),
    arrived: (s) => ({
      title: s.links.length === 1 ? t('cnl.arrivedOne') : t('cnl.arrivedCount', { n: s.links.length }),
      text: t('cnl.arrivedText', { name: s.package }),
    }),
  };
}

/**
 * useCnl starts listening for Click'n'Load when the app opens and the setting
 * is on, and keeps the listener's words in the app's language.
 */
export function useCnl(): void {
  const { t } = useT();
  useEffect(() => {
    const words = wordsFor(t);
    cnlWords(words);
    void cnlWanted().then((on) => on && startCnl(words));
  }, [t]);
}

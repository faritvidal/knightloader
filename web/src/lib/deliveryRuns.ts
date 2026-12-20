// An event target's last messages as GlimStone's runs, so its strip and the
// legend under the list read in this app's words for a message.
import { useMemo } from 'react';
import type { RunMark, RunsText } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import type { Delivery } from './eventtargets';
import { useT } from './i18n';

const MARK: Record<Delivery['outcome'], RunMark> = {
  delivered: 'ok',
  failed: 'fail',
  waiting: 'warn',
};

const COUNT = {
  ok: 'settings.eventTargets.strip.count.delivered',
  fail: 'settings.eventTargets.strip.count.failed',
  warn: 'settings.eventTargets.strip.count.waiting',
} as const;

/** The marks of the messages, newest first as the server lists them. */
export const deliveryMarks = (recent: readonly Delivery[]): RunMark[] => recent.map((d) => MARK[d.outcome]);

export function useDeliveryRunsText(): RunsText {
  const { t, lang } = useT();
  return useMemo(() => {
    const runs = componentText(lang).runs;
    const order = t('settings.eventTargets.strip.order');
    return {
      ...runs,
      marks: {
        ...runs.marks,
        ok: t('settings.eventTargets.strip.delivered'),
        fail: t('settings.eventTargets.strip.failed'),
        warn: t('settings.eventTargets.strip.waiting'),
      },
      order,
      strip(marks) {
        const counted = (['ok', 'fail', 'warn'] as const)
          .map((m) => [m, marks.filter((x) => x === m).length] as const)
          .filter(([, n]) => n > 0)
          .map(([m, n]) => t(COUNT[m], { n }));
        return `${order}: ${counted.join(', ') || t('settings.eventTargets.strip.none')}`;
      },
    };
  }, [t, lang]);
}

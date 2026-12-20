// MovedCard stands where the group's phrase was once this instance is in a
// fortress: it holds Show phrase and Change for the fortress phrase, which its
// instances, phones and browser extensions pair with, and names the ones still
// on the old phrase, which follow by themselves.
import { listOf } from '@glimstone/core';
import { Card, SectionTitle } from '../../../components/ui';
import type { ConnectInfo, FortressState } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { PhraseRow } from './FortressSection';

export function MovedCard({
  view,
  group,
  onRefresh,
  hue,
}: {
  view: FortressState;
  group: ConnectInfo;
  onRefresh: () => void;
  hue?: number;
}) {
  const { t, lang } = useT();
  return (
    <Card hue={hue} className="flex flex-col gap-4">
      <SectionTitle>{t('pairing.movedTitle')}</SectionTitle>
      <div className="flex flex-col gap-2">
        <PhraseRow view={view} group={group} onRefresh={onRefresh} />
        {view.left.length > 0 && (
          <p className="text-sm text-stone-textSub">{t('pairing.oldPhrase', { names: listOf(lang, view.left) })}</p>
        )}
      </div>
    </Card>
  );
}

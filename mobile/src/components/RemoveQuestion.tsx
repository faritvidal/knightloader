import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { keepErase, lastErase } from '../api/eraseChoice';
import { fmtBytes } from '../api/stats';
import { eraseChoices, erases, type DiskWeight, type Erase } from '../api/taskActions';
import type { TranslationKey } from '../i18n/en';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { TYPE } from '../theme/tokens';
import { GlimButton, WellSelector } from './glim';
import { Cross, Trash, TrashFiles } from './IconBadge';
import { Sheet } from './Sheet';
import { Text } from './Text';

const LABELS: Record<Erase, TranslationKey> = {
  nothing: 'actions.removeLinkOnly',
  archives: 'actions.removeLinkAndArchives',
  files: 'actions.removeLinkAndFiles',
};

/**
 * What a removal asks while files of its links are on disk: what goes with
 * them, with the last answer proposed again. Taking links off the list can be
 * undone, erasing cannot, so the button asks once more for that.
 */
export function RemoveQuestion({
  title,
  weight,
  onCancel,
  onConfirm,
}: {
  title: string;
  weight: DiskWeight;
  onCancel: () => void;
  /** A promise keeps the button busy until it is settled. */
  onConfirm: (erase: Erase) => unknown;
}) {
  const { t } = useT();
  const { c } = useAppearance();
  const [picked, setPicked] = useState<Erase>();
  const choices = eraseChoices(weight);
  const last = lastErase();
  const chosen = picked ?? (choices.includes(last) ? last : 'nothing');
  const gone = erases(chosen, weight);
  const confirm = () => {
    if (picked) keepErase(picked);
    return onConfirm(gone.files > 0 ? chosen : 'nothing');
  };

  const line = () => {
    if (chosen === 'nothing') {
      return t('actions.removeKeepsFiles', { files: weight.files, size: fmtBytes(weight.bytes) });
    }
    if (gone.files === 0) return t('actions.removeNoArchives');
    return t(chosen === 'archives' ? 'actions.removeErasesArchives' : 'actions.removeErasesFiles', {
      files: gone.files,
      size: fmtBytes(gone.bytes),
    });
  };

  return (
    <Sheet
      visible
      title={title}
      onClose={onCancel}
      foot={
        <>
          <GlimButton tone="quiet" label={t('settings.cancel')} icon={(ink) => <Cross color={ink} />} onPress={onCancel} />
          <GlimButton
            key={chosen}
            label={t('actions.remove')}
            ask={gone.files > 0 ? t('ask.remove') : undefined}
            icon={(ink) => (gone.files > 0 ? <TrashFiles color={ink} /> : <Trash color={ink} />)}
            onPress={confirm}
          />
        </>
      }
    >
      <View style={styles.body}>
        <Text style={[styles.line, { color: c.text }]}>{line()}</Text>
        <WellSelector options={choices.map((value) => ({ value, label: t(LABELS[value]) }))} value={chosen} onPick={setPicked} />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  body: { gap: 16 },
  line: { fontSize: TYPE.title, lineHeight: 24 },
});

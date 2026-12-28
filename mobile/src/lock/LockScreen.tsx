import { BackHandler, Modal, StyleSheet, View } from 'react-native';
import { GlimButton } from '../components/glim';
import { Text } from '../components/Text';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';

/**
 * The screen over a locked app. Its button asks again after the phone's dialog
 * was dismissed. With the lock on it is a window of its own, since an open
 * sheet is one too and would stay in reach above a view. A start without the
 * lock shows the view alone until the switch is read.
 */
export function LockScreen({ on, onUnlock }: { on: boolean; onUnlock: () => void }) {
  const { c } = useAppearance();
  const { t } = useT();
  const cover = (
    <View style={[styles.cover, { backgroundColor: c.bg }]} accessibilityViewIsModal>
      <Text style={[styles.title, { color: c.text }]}>{t('lock.title')}</Text>
      <Text style={[styles.detail, { color: c.textMuted }]}>{t('lock.detail')}</Text>
      <GlimButton label={t('lock.unlock')} onPress={onUnlock} />
    </View>
  );
  return (
    <>
      {cover}
      {on && (
        <Modal visible statusBarTranslucent animationType="none" onRequestClose={BackHandler.exitApp}>
          {cover}
        </Modal>
      )}
    </>
  );
}

const styles = StyleSheet.create({
  cover: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, alignItems: 'center', justifyContent: 'center', padding: 24, gap: 16 },
  title: { fontSize: 20, fontWeight: '600', textAlign: 'center' },
  detail: { fontSize: 15, textAlign: 'center' },
});

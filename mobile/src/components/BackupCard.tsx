import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { PhraseError, frameKeyFromPhrase, keyFromPhrase, peerAuthFromPhrase } from '../api/seedphrase';
import { splitPhrase } from '../api/phraseWords';
import { toHex } from '../api/sha256';
import { DamagedAge, WrongPassword } from '../backup/age';
import { pickBackup, restoreBackup, writeBackup } from '../backup/phoneSettings';
import {
  groupsOf,
  hasLockedKeys,
  identityOf,
  joinKeys,
  openSecrets,
  readSettingsFile,
  type Identity,
  type Secrets,
  type SettingsBackup,
} from '../backup/settingsFile';
import { useT } from '../i18n/I18nContext';
import { AVAILABLE } from '../i18n/index';
import { useAppearance } from '../theme/AppearanceContext';
import { useMotion } from '../theme/MotionContext';
import { asMotion } from '../theme/motion';
import { TYPE } from '../theme/tokens';
import { PasswordDialog, PhraseDialog } from './BackupDialogs';
import { ConfirmDialog } from './ConfirmDialog';
import { GlimButton, NotchCard } from './glim';
import { Connect, Restore, Save } from './IconBadge';
import { Text } from './Text';

type Step =
  | { ask: 'exportPassword' }
  | { ask: 'replace'; name: string; backup: SettingsBackup }
  | { ask: 'password'; backup: SettingsBackup; error?: string }
  | { ask: 'words'; backup: SettingsBackup; secrets: Secrets; index: number; error?: string };

const REFUSED = { kind: 'backup.notOurs', version: 'backup.otherVersion', damaged: 'backup.damaged' } as const;

/**
 * useSettingsBackup is the export and the restore of the settings backup, for
 * the settings card and for the overview a fresh install opens on. A password
 * is held by its window for the one export or restore and never kept.
 * onRestored hears the language the restore set, null for the phone's own.
 */
export function useSettingsBackup(onRestored: (language: string | null) => void) {
  const { t, setLanguage } = useT();
  const { filedLook, restoreLook } = useAppearance();
  const { chosen: motion, setMotion } = useMotion();
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState('');
  const [step, setStep] = useState<Step | null>(null);

  const failure = (e: unknown) => (e instanceof DamagedAge ? t('backup.damaged') : (e as Error).message);

  const exportWith = async (password: string) => {
    setStep(null);
    setBusy(true);
    setSaid('');
    try {
      const where = await writeBackup({ ...filedLook, motion }, password);
      if (where) setSaid(t('backup.exported', { path: where }));
    } catch (e) {
      setSaid(failure(e));
    } finally {
      setBusy(false);
    }
  };

  const restore = async () => {
    setBusy(true);
    setSaid('');
    try {
      const file = await pickBackup();
      if (!file) return;
      const read = readSettingsFile(file.text);
      if ('refused' in read) setSaid(t(REFUSED[read.refused]));
      else setStep({ ask: 'replace', name: file.name, backup: read.backup });
    } catch (e) {
      setSaid(failure(e));
    } finally {
      setBusy(false);
    }
  };

  const apply = async (backup: SettingsBackup, secrets: Secrets, identity: Identity | null) => {
    setStep(null);
    setBusy(true);
    try {
      const connections = joinKeys(backup.connections, secrets);
      await restoreBackup(backup, connections, identity);
      const language = backup.language && AVAILABLE.includes(backup.language) ? backup.language : null;
      setLanguage(language);
      restoreLook(backup.appearance);
      setMotion(asMotion(backup.appearance.motion));
      const left = backup.connections.filter((c) => !connections.some((k) => k.id === c.id)).map((c) => c.name);
      setSaid(left.length ? `${t('backup.restored')} ${t('backup.leftOut', { names: left.join(', ') })}` : t('backup.restored'));
      onRestored(language);
    } catch (e) {
      setSaid(failure(e));
    } finally {
      setBusy(false);
    }
  };

  const askWords = (backup: SettingsBackup, secrets: Secrets, index: number) => {
    if (index < groupsOf(backup.connections).length) setStep({ ask: 'words', backup, secrets, index });
    else void apply(backup, secrets, null);
  };

  const unlock = async (backup: SettingsBackup, password: string) => {
    setStep(null);
    setBusy(true);
    try {
      const secrets = await openSecrets(backup, password);
      await apply(backup, secrets, identityOf(secrets));
    } catch (e) {
      // Nothing was replaced yet, so the window comes back for another try.
      if (e instanceof WrongPassword) setStep({ ask: 'password', backup, error: t('backup.wrongPassword') });
      else setSaid(failure(e));
    } finally {
      setBusy(false);
    }
  };

  const takeWords = (words: string) => {
    if (step?.ask !== 'words') return;
    const { backup, secrets, index } = step;
    const phrase = splitPhrase(words).join(' ');
    try {
      const groups = [...secrets.groups];
      groups[groupsOf(backup.connections)[index].group] = {
        relayKey: keyFromPhrase(phrase),
        relayFrameKey: toHex(frameKeyFromPhrase(phrase)),
        peerAuthKey: toHex(peerAuthFromPhrase(phrase)),
      };
      askWords(backup, { groups }, index + 1);
    } catch (e) {
      const problem = e instanceof PhraseError ? e.problem : null;
      const error =
        problem?.reason === 'unknown_word'
          ? t('phrase.errUnknownWord', { position: problem.position, word: problem.word })
          : problem?.reason === 'word_count'
            ? t('phrase.errWordCount', { count: problem.count })
            : t('phrase.errChecksum');
      setStep({ ...step, error });
    }
  };

  const group = step?.ask === 'words' ? groupsOf(step.backup.connections)[step.index] : undefined;

  const dialogs = (
    <>
      <PasswordDialog
        visible={step?.ask === 'exportPassword'}
        title={t('backup.title')}
        message={t('backup.passwordHint')}
        twice
        confirmLabel={t('backup.export')}
        confirmIcon={(ink) => <Save color={ink} />}
        onCancel={() => setStep(null)}
        onConfirm={(password) => void exportWith(password)}
      />
      <ConfirmDialog
        visible={step?.ask === 'replace'}
        title={t('backup.importTitle')}
        message={step?.ask === 'replace' ? t('backup.confirm', { file: step.name }) : ''}
        cancelLabel={t('settings.cancel')}
        confirmLabel={t('backup.importTitle')}
        confirmIcon={(ink) => <Restore color={ink} />}
        onCancel={() => setStep(null)}
        onConfirm={() => {
          if (step?.ask !== 'replace') return;
          if (hasLockedKeys(step.backup)) setStep({ ask: 'password', backup: step.backup });
          else askWords(step.backup, { groups: [] }, 0);
        }}
      />
      <PasswordDialog
        visible={step?.ask === 'password'}
        title={t('backup.importTitle')}
        message={t('backup.locked')}
        error={step?.ask === 'password' ? step.error : undefined}
        confirmLabel={t('backup.importTitle')}
        confirmIcon={(ink) => <Restore color={ink} />}
        onCancel={() => setStep(null)}
        onConfirm={(password) => step?.ask === 'password' && void unlock(step.backup, password)}
      />
      <PhraseDialog
        visible={step?.ask === 'words'}
        names={group?.names ?? []}
        error={step?.ask === 'words' ? step.error : undefined}
        confirmIcon={(ink) => <Connect color={ink} />}
        onSkip={() => step?.ask === 'words' && askWords(step.backup, step.secrets, step.index + 1)}
        onConfirm={takeWords}
      />
    </>
  );

  return { busy, said, dialogs, exportSettings: () => setStep({ ask: 'exportPassword' }), restore: () => void restore() };
}

/**
 * The settings card for the backup: Export and Import side by side, as in
 * ArrowLoop, and what the last one did below them.
 */
export function BackupCard({ hue, onRestored }: { hue: number; onRestored: (language: string | null) => void }) {
  const { t } = useT();
  const { c } = useAppearance();
  const backup = useSettingsBackup(onRestored);
  return (
    <NotchCard title={t('backup.title')} hue={hue} info={t('backup.hint')}>
      <View style={styles.actions}>
        <GlimButton
          grow
          label={t('backup.export')}
          icon={(ink) => <Save color={ink} />}
          busy={backup.busy}
          onPress={backup.exportSettings}
        />
        <GlimButton
          grow
          label={t('backup.import')}
          icon={(ink) => <Restore color={ink} />}
          busy={backup.busy}
          onPress={backup.restore}
        />
      </View>
      {backup.said ? <Text style={[styles.said, { color: c.textSub }]}>{backup.said}</Text> : null}
      {backup.dialogs}
    </NotchCard>
  );
}

const styles = StyleSheet.create({
  actions: { flexDirection: 'row', gap: 8 },
  said: { fontSize: TYPE.body, lineHeight: 20, marginTop: 10 },
});

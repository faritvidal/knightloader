import { getRandomBytes } from 'expo-crypto';
import { getDocumentAsync } from 'expo-document-picker';
import { File } from 'expo-file-system';
import { KnightSaveFile } from '../../modules/save-file';
import type { ServerConnection } from '../api/types';
import { chosenDeviceName, loadDeviceName, setDeviceName } from '../api/deviceName';
import { getDefaultConnectionId, listConnections, listDismissed, replaceConnections } from '../storage/connections';
import { getLanguageOverride } from '../storage/languagePreference';
import { restoreIdentity, storedIdentity } from '../storage/relayIdentity';
import { anyKind, loadNotifyPrefs, saveNotifyPrefs } from '../watch/prefs';
import { startWatch, stopWatch } from '../watch/watch';
import { SETTINGS_NAME, lockSecrets, settingsFile, splitKeys, type FiledLook, type Identity, type SettingsBackup } from './settingsFile';

// The settings backup goes through Android's own pickers, which grant the app
// the one file and need no storage permission. The download folder
// for saved files stays out of the backup: its grant ends with the install, so
// the picker asks for it again on the first save.

const DOWNLOAD = 'content://com.android.externalstorage.documents/document/primary%3ADownload';

/**
 * writeBackup saves this phone's settings where somebody picks in Android's
 * "save as" window, which opens on Download, and locks the keys of the
 * connections with password. An empty password leaves the keys out. It returns
 * where the file went, or null when the window was closed.
 */
export async function writeBackup(look: FiledLook, password: string): Promise<string | null> {
  const target = await KnightSaveFile.pickTargetAsync(SETTINGS_NAME, 'application/json', DOWNLOAD);
  if (!target) return null;
  await loadDeviceName();
  const [list, defaultConnection, dismissed, notifications, language, identity] = await Promise.all([
    listConnections(),
    getDefaultConnectionId(),
    listDismissed(),
    loadNotifyPrefs(),
    getLanguageOverride(),
    storedIdentity(),
  ]);
  const { connections, secrets } = splitKeys(list, identity);
  const locked = password ? await lockSecrets(secrets, password, getRandomBytes) : undefined;
  const text = settingsFile(
    { language, appearance: look, notifications, deviceName: chosenDeviceName(), connections, defaultConnection, dismissed },
    locked,
  );
  return KnightSaveFile.writeAsync(target, text);
}

/** pickBackup reads a file somebody picks, or null when the picker was closed. */
export async function pickBackup(): Promise<{ name: string; text: string } | null> {
  // Any type: file managers and cloud apps hand a .json over as text or as nothing at all.
  const picked = await getDocumentAsync({ type: '*/*', copyToCacheDirectory: true });
  if (picked.canceled || !picked.assets?.length) return null;
  const copy = new File(picked.assets[0].uri);
  try {
    return { name: picked.assets[0].name, text: await copy.text() };
  } finally {
    try {
      copy.delete();
    } catch {
      // The picker's copy sits in the cache, which Android clears anyway.
    }
  }
}

/**
 * restoreBackup puts what a backup holds in place of this phone's settings
 * that live outside the screens: the connections with their keys, the member
 * keys, the notifications and the name the phone goes by. The language and
 * the look go through their providers, which the caller holds.
 */
export async function restoreBackup(
  backup: SettingsBackup,
  connections: ServerConnection[],
  identity: Identity | null,
): Promise<void> {
  if (identity) await restoreIdentity(identity);
  await replaceConnections(connections, backup.defaultConnection, backup.dismissed);
  await setDeviceName(backup.deviceName);
  await saveNotifyPrefs(backup.notifications);
  const prefs = await loadNotifyPrefs();
  if (!anyKind(prefs)) stopWatch();
  else if (prefs.stay && connections.length > 0) void startWatch();
}

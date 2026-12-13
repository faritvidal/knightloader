import { getDocumentAsync } from 'expo-document-picker';
import { File } from 'expo-file-system';
import { pickFolder } from './saveFile';

// The OPML file of a subscription import or export travels through Android's
// own pickers, which grant the app that one file or folder and need no storage
// permission.

/** pickOpml reads a file somebody picks, or null when the picker was closed. */
export async function pickOpml(): Promise<string | null> {
  // Any type: file managers hand an .opml over as XML, text or nothing at all.
  const picked = await getDocumentAsync({ type: '*/*', copyToCacheDirectory: true });
  if (picked.canceled || !picked.assets?.length) return null;
  const copy = new File(picked.assets[0].uri);
  try {
    return await copy.text();
  } finally {
    try {
      copy.delete();
    } catch {
      // The picker's copy sits in the cache, which Android clears anyway.
    }
  }
}

/** saveOpml writes the file into a folder somebody picks, and reports false
 *  when the picker was closed without one. */
export async function saveOpml(opml: string): Promise<boolean> {
  const folder = await pickFolder();
  if (!folder) return false;
  folder.createFile('knightloader-subscriptions.opml', 'text/x-opml').write(opml);
  return true;
}

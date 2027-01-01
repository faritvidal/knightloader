import { Linking, Platform } from 'react-native';
import * as IntentLauncher from 'expo-intent-launcher';
import { fetchPlayable, fetchRange } from './client';
import { mediaKind } from './media';
import { preferDirect } from './saveCopy';
import type { ServerConnection, Task } from './types';
import { StreamBusy, directReaders, type RangeReader } from '../play/direct';
import { openLoopback } from '../play/loopback';
import { keepAwake } from '../play/serving';

/**
 * playTask opens task's file in a player app. The player reads it from this
 * phone, on 127.0.0.1, and the phone fetches what it reads from the instance
 * through the group, so the player needs no address of the instance.
 */
export async function playTask(conn: ServerConnection, task: Task, title: string, base = '/api'): Promise<void> {
  const playable = await fetchPlayable(conn, task.id, base);
  const read = await fileReader(conn, task.id, playable.file, base);
  // Once the player is in front, Android freezes this app as cached, and the
  // player would wait for bytes forever. A foreground service keeps it awake
  // for as long as the player reads.
  const release = keepAwake(title, task.name);
  const way = await openLoopback({ size: playable.size, type: playable.type, read }, release).catch((e: unknown) => {
    release();
    throw e;
  });
  try {
    await openInPlayer(way.url, mediaKind(task) ?? 'video');
  } catch (e) {
    way.close();
    throw e;
  }
}

// What a copy asks the relay for at once. An answer from there is opened in
// JavaScript in one go, and a slow phone takes no tap for the seconds that
// a whole piece of a copy needs.
const RELAY_PIECE = 1 << 20;

/**
 * fileReader reads ranges of task id's file, straight from the instance where
 * it is on this phone's network and through the relay otherwise. With `again`,
 * for a copy, a local network that failed is tried again later and the relay
 * may send less than asked for. A player can take neither.
 */
export async function fileReader(
  conn: ServerConnection,
  id: string,
  file: string,
  base = '/api',
  again = false,
): Promise<RangeReader> {
  const relayed: RangeReader = (from, length) => fetchRange(conn, id, file, from, again ? Math.min(length, RELAY_PIECE) : length, base);
  const direct = await directReaders(conn, id, file, base).catch(() => []);
  return direct.reduceRight(
    (rest, way) => preferDirect({ direct: way, relayed: rest, busy: (e) => e instanceof StreamBusy, once: !again }),
    relayed,
  );
}

/**
 * openInPlayer hands url to a player app on Android, or to the browser where
 * no player app takes it.
 */
export async function openInPlayer(url: string, kind: 'audio' | 'video'): Promise<void> {
  if (Platform.OS === 'android') {
    // Not awaited: the promise settles only once the player is closed. It
    // fails straight away when no app plays the type, and then the browser
    // gets the link.
    IntentLauncher.startActivityAsync('android.intent.action.VIEW', { data: url, type: `${kind}/*` }).catch(() =>
      Linking.openURL(url).catch(() => undefined),
    );
    return;
  }
  await Linking.openURL(url);
}

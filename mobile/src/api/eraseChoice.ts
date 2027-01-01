import AsyncStorage from '@react-native-async-storage/async-storage';
import type { Erase } from './taskActions';

// What the last removal on this phone erased, proposed again by the next one.
const KEY = 'kl-remove-erase';

let current: Erase | undefined;

void AsyncStorage.getItem(KEY)
  .then((raw) => {
    if (raw === 'archives' || raw === 'files') current ??= raw;
  })
  .catch(() => {});

/** lastErase is what the last removal was asked to erase, nothing before the first. */
export const lastErase = (): Erase => current ?? 'nothing';

export function keepErase(next: Erase): void {
  current = next;
  void AsyncStorage.setItem(KEY, next).catch(() => {});
}

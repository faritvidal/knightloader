import { useEffect, useState } from 'react';
import AsyncStorage from '@react-native-async-storage/async-storage';

const KEY = 'knightloader-app-lock';

let enabled = false;
let ready = false;
const listeners = new Set<() => void>();

const loading = AsyncStorage.getItem(KEY)
  .then((raw) => {
    enabled = raw === 'on';
  })
  .catch(() => {})
  .finally(() => {
    ready = true;
    listeners.forEach((l) => l());
  });

/** setAppLock stores the switch and tells every screen that reads it. */
export function setAppLock(on: boolean): void {
  enabled = on;
  listeners.forEach((l) => l());
  void AsyncStorage.setItem(KEY, on ? 'on' : 'off').catch(() => {});
}

/** appLockOn is the switch for code outside a screen. */
export const appLockOn = (): boolean => enabled;

/** useAppLockSetting reads the switch, which is not known until the stored value is in. */
export function useAppLockSetting(): { ready: boolean; enabled: boolean } {
  const [, tick] = useState(0);
  useEffect(() => {
    const l = () => tick((n) => n + 1);
    listeners.add(l);
    void loading.then(l);
    return () => void listeners.delete(l);
  }, []);
  return { ready, enabled };
}

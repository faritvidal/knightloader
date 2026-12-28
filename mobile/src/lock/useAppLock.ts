import { useCallback, useEffect, useRef, useState } from 'react';
import { AppState } from 'react-native';
import { KnightAppLock } from '../../modules/app-lock';
import { shouldLockOnReturn } from './lockDecision';
import { useAppLockSetting } from './lockSetting';

// The time since the phone started, which setting its clock does not change.
const elapsed = () => KnightAppLock?.elapsed() ?? 0;

/**
 * useAppLock keeps the app locked until the phone's own screen lock has been
 * given. It starts locked, so nothing shows before the stored switch is read,
 * and asks again after a long stay in the background.
 */
export function useAppLock(title: string, detail: string): { locked: boolean; on: boolean; unlock: () => void } {
  const { ready, enabled } = useAppLockSetting();
  const [locked, setLocked] = useState(true);
  const asking = useRef(false);
  const leftAt = useRef<number | null>(null);

  const unlock = useCallback(() => {
    if (asking.current || !KnightAppLock) return;
    asking.current = true;
    KnightAppLock.confirm(title, detail)
      .then((ok) => ok && setLocked(false))
      .catch(() => {})
      .finally(() => {
        asking.current = false;
      });
  }, [title, detail]);

  useEffect(() => {
    if (ready && !enabled) setLocked(false);
  }, [ready, enabled]);

  useEffect(() => {
    if (ready) KnightAppLock?.hideContent(enabled);
  }, [ready, enabled]);

  useEffect(() => {
    const sub = AppState.addEventListener('change', (next) => {
      if (next === 'background') {
        leftAt.current = elapsed();
      } else if (next === 'active') {
        if (shouldLockOnReturn({ enabled, asking: asking.current, leftAt: leftAt.current, now: elapsed() })) {
          setLocked(true);
        }
        leftAt.current = null;
      }
    });
    return () => sub.remove();
  }, [enabled]);

  useEffect(() => {
    if (locked && ready && enabled) unlock();
  }, [locked, ready, enabled, unlock]);

  return { locked, on: ready && enabled, unlock };
}

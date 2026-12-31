import { requireOptionalNativeModule, type NativeModule } from 'expo';

declare class KnightAppLockModule extends NativeModule {
  /** Whether the phone has a PIN, pattern, password or biometric rather than a swipe. */
  hasDeviceLock(): boolean;
  /** Asks for the phone's own lock and resolves true when it was given. */
  confirm(title: string, detail: string): Promise<boolean>;
  /** Keeps the window out of screenshots and the recent apps list. */
  hideContent(on: boolean): void;
  /** Milliseconds since the phone started, its sleep included. */
  elapsed(): number;
}

/** Null where the module does not exist, which is everywhere but Android. */
export const KnightAppLock = requireOptionalNativeModule<KnightAppLockModule>('KnightAppLock');

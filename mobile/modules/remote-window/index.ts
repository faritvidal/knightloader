import { requireOptionalNativeModule, type NativeModule } from 'expo';

/** What the window shows and how it looks, its colours as the app has them. */
export interface WindowOptions {
  url: string;
  title: string;
  /** The close button's label. */
  close: string;
  background: string;
  surface: string;
  text: string;
  accent: string;
  /** Whether the look is light, for the ink of the system bars. */
  light: boolean;
  /** What the address of a saved file is tagged with, which windowServer.ts made. */
  saveKey: string;
  /** Milliseconds out of sight after which the window closes, 0 without the app lock. */
  lockAfter: number;
}

declare class KnightRemoteWindowModule extends NativeModule {
  /** Shows url in a window of its own and resolves once the window is closed. */
  open(options: WindowOptions): Promise<void>;
}

/** Null where the module does not exist, which is everywhere but Android. */
export const KnightRemoteWindow = requireOptionalNativeModule<KnightRemoteWindowModule>('KnightRemoteWindow');

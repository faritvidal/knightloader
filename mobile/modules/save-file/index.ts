import { requireNativeModule, type NativeModule } from 'expo';

declare class KnightSaveFileModule extends NativeModule {
  /** Opens Android's "save as" window on initialUri with name filled in, and
   *  resolves the file picked there, or null when it was closed. */
  pickTargetAsync(name: string, mime: string, initialUri: string | null): Promise<string | null>;
  /** Writes text over the picked file and resolves the path the files app shows. */
  writeAsync(uri: string, text: string): Promise<string>;
}

export const KnightSaveFile = requireNativeModule<KnightSaveFileModule>('KnightSaveFile');

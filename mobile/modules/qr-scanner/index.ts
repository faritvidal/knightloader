import { requireNativeView } from 'expo';
import type { ViewProps } from 'react-native';

export type QrScannerViewProps = ViewProps & {
  /** The text of the first QR code the camera reads. */
  onCode: (event: { nativeEvent: { data: string } }) => void;
  /** The device has no camera this view can open, or the camera would not start. */
  onFailed?: (event: { nativeEvent: object }) => void;
};

export const QrScannerView = requireNativeView<QrScannerViewProps>('QrScanner');

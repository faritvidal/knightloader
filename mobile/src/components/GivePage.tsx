import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Linking, StyleSheet, View } from 'react-native';
import { WebView } from 'react-native-webview';
import { useAppearance } from '../theme/AppearanceContext';
import { glyphFor } from '../theme/tokens';
import { TYPE } from '../theme/tokens';
import { useT } from '../i18n/I18nContext';
import { COFFEE_WIDGET, PAYPAL_PAGE } from '../donate';
import { GlimButton } from './glim';
import { Cross, Retry } from './IconBadge';
import { Sheet, type SheetLogo } from './Sheet';
import { Text } from './Text';

export type GiveBrand = 'coffee' | 'paypal';

const PAGES: Record<GiveBrand, { name: string; url: string; logo: SheetLogo }> = {
  coffee: {
    name: 'Buy Me a Coffee',
    url: COFFEE_WIDGET,
    logo: { source: require('../../assets/coffee-logo.png'), tile: '#ffdd00', ink: '#0d0c22', wordmark: true },
  },
  // The hosted page rather than the web UI's PayPal buttons: those sign in
  // through a popup, which PayPal does not support inside an app.
  paypal: {
    name: 'PayPal',
    url: PAYPAL_PAGE,
    logo: { source: require('../../assets/paypal-logo.png'), tile: '#ffffff', ink: '#002991', wordmark: true },
  },
};

/** A payment page in a sheet of the app, so a donor gives without leaving it. */
export function GivePage({ brand, onClose }: { brand: GiveBrand | null; onClose: () => void }) {
  const { t } = useT();
  const { c, corners, accent } = useAppearance();
  const web = useRef<WebView<object>>(null);
  const [status, setStatus] = useState<'loading' | 'ready' | 'failed'>('loading');
  const [round, setRound] = useState(0);
  const [canGoBack, setCanGoBack] = useState(false);

  useEffect(() => {
    setStatus('loading');
    setCanGoBack(false);
  }, [brand, round]);

  if (!brand) return null;
  const page = PAGES[brand];
  return (
    <Sheet
      visible
      tall
      // A tap beside the sheet would throw away a payment half filled in.
      held
      logo={page.logo}
      title={page.name}
      onClose={onClose}
      onBack={canGoBack ? () => web.current?.goBack() : onClose}
      foot={
        <>
          {status === 'failed' && (
            <GlimButton
              tone="quiet"
              label={t('share.retry')}
              icon={(ink) => <Retry color={ink} />}
              onPress={() => setRound((r) => r + 1)}
            />
          )}
          <GlimButton tone="quiet" label={t('settings.donateClose')} icon={(ink) => <Cross color={ink} />} onPress={onClose} />
        </>
      }
    >
      {status === 'failed' ? (
        <Text style={[styles.failed, { color: c.statusFailText }]}>{t('failure.unreachable.line')}</Text>
      ) : (
        // Both pages are light in either theme, so the box behind them is too.
        <View style={[styles.page, corners.control]}>
          <WebView
            key={`${brand}-${round}`}
            ref={web}
            source={{ uri: page.url }}
            domStorageEnabled
            onNavigationStateChange={(s) => setCanGoBack(s.canGoBack)}
            onLoadEnd={() => setStatus((s) => (s === 'loading' ? 'ready' : s))}
            onError={() => setStatus('failed')}
            // Terms and privacy links open a window of their own, which belongs
            // in the browser rather than over the payment.
            onOpenWindow={(e) => {
              const url = e.nativeEvent.targetUrl;
              if (/^https?:\/\//.test(url)) void Linking.openURL(url);
            }}
            style={styles.web}
          />
          {status === 'loading' && (
            <View style={styles.loading} pointerEvents="none">
              <ActivityIndicator color={glyphFor(accent)} size="large" />
            </View>
          )}
        </View>
      )}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  page: { flex: 1, overflow: 'hidden', backgroundColor: '#fff' },
  web: { flex: 1, backgroundColor: '#fff' },
  loading: { position: 'absolute', top: 0, start: 0, end: 0, bottom: 0, alignItems: 'center', justifyContent: 'center' },
  failed: { fontSize: TYPE.body },
});

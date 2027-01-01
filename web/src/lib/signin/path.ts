import type { Translate } from './words';

/** pairingPath names the page that shows the twelve words. */
export function pairingPath(t: Translate): string {
  return [t('settings.title'), t('settings.nav.pairing')].join(' > ');
}

/** addressPath names where KnightLoader's own address is set, in the page's words. */
export function addressPath(t: Translate): string {
  return [pairingPath(t), t('settings.access.identity.addressesLabel')].join(' > ');
}

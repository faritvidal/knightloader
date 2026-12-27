import { useBrandColours } from './brandColours';
import type { Brand } from './BrandPicker';
import { HosterIcon } from './HosterIcon';

/**
 * WindowLogo is the logo of the service a window is about, large on a tile in
 * that brand's colours, where another window has its picture.
 */
export function WindowLogo({ brand: b }: { brand: Brand }) {
  const [colours, setRead] = useBrandColours(b);
  return (
    <span
      aria-hidden
      style={colours}
      className={`kl-window-logo ${b.wordmark ? 'kl-window-logo--wordmark' : ''} ${b.tile ?? ''}`}
    >
      <span className="kl-window-logo-mark">{b.mark ?? <HosterIcon host={b.host ?? ''} size={52} lit onPaint={setRead} />}</span>
    </span>
  );
}

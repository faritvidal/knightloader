import { useState, type CSSProperties } from 'react';
import type { Brand } from './BrandPicker';
import { hostPaint, monogramPaint, type Paint } from './HosterIcon';

/**
 * useBrandColours is a brand's colour pair as the custom properties its tile
 * lights up in, none for one with a tile class. A logo the instance fetched
 * for a host tells its colours only once it has been read, so the caller hands
 * them back through the second value.
 */
export function useBrandColours(b: Brand): [CSSProperties | undefined, (read: Paint) => void] {
  const [read, setRead] = useState<Paint>();
  const paint = b.tile ? undefined : (b.paint ?? read ?? (b.host ? hostPaint(b.host) : monogramPaint(b.name)));
  return [paint && ({ '--tile': paint.tile, '--tile-ink': paint.ink } as CSSProperties), setRead];
}

// Logos for the debrid services, captcha solvers and hosters GlimStone's
// catalogs give no mark. A catalog's own mark wins, unless KnightLoader's
// picture stands in for it until GlimStone carries the redrawn one. One
// without wears the picture KnightLoader bundles for its site
// (lib/serviceMarks.ts), and one without that GlimStone's glyph.
import type { TileMark } from '../lib/catalogs/catalog';
import { serviceMark, type ServiceMark } from '../lib/serviceMarks';
import { siteOf, type Brand } from './BrandPicker';

/** ownLogo is the picture KnightLoader bundles for the site at `address`, a bare host or a full URL. */
export const ownLogo = (address: string): ServiceMark | undefined => serviceMark(siteOf(address) || address);

/** hasOwnLogo reports whether KnightLoader bundles a picture for the site at `address`. */
export function hasOwnLogo(address: string): boolean {
  return !!ownLogo(address);
}

/**
 * ownTile is what a picker's tile wears in place of the catalog's glyph: the
 * bundled picture for `host`, the site the provider lives at, which
 * BrandPicker draws through HosterIcon.
 */
export function ownTile(mark: TileMark | undefined, host?: string): Partial<Brand> | undefined {
  const own = host ? ownLogo(host) : undefined;
  if (!own || (mark && !own.info.overCatalog)) return undefined;
  return { mark: undefined, paint: undefined, tile: undefined, host, wordmark: !!own.info.wordmark };
}

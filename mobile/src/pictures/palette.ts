// A picture's colours, the web's .glim-art custom properties worked out from
// the app's resolved tokens, since React Native has no color-mix(). The roles
// are the kit's: the accent and its shade, the stone for bodies, the ground for
// an opening, the muted text for small details, the text colour for the
// brightest marks, and the settled green. The accent and green shades are their
// colour mixed toward black. The stone shade sinks toward the ground, since
// black on the light ramp turns a stripe into a heavy band.
import { mixOklab } from '../theme/contrast';
import type { Palette } from '../theme/tokens';

export type ArtRole = 'accent' | 'accent-shade' | 'stone' | 'stone-shade' | 'deep' | 'detail' | 'cut' | 'ok' | 'ok-shade';

export type ArtPalette = Record<ArtRole, string>;

const BLACK = '#000000';

/**
 * artPalette is the picture palette on `c`, the palette the picture stands
 * on. The picture's accent is half the accent and half `accentInk`, the
 * accent as text on that ground, as the web mixes it.
 */
export function artPalette(
  c: Pick<Palette, 'bg' | 'surface3' | 'textMuted' | 'text' | 'statusOkSolid'>,
  accent: string,
  accentInk: string,
): ArtPalette {
  const art = mixOklab(accent, accentInk);
  return {
    accent: art,
    'accent-shade': mixOklab(art, BLACK, 0.76),
    stone: c.surface3,
    'stone-shade': mixOklab(c.surface3, c.bg, 0.55),
    deep: c.bg,
    detail: c.textMuted,
    cut: c.text,
    ok: c.statusOkSolid,
    'ok-shade': mixOklab(c.statusOkSolid, BLACK, 0.78),
  };
}

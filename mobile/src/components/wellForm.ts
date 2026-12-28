// How WellSelector holds its one row, free of React so a check can run it.
import { segmentFit, totalWidth, type SelectorFit } from '../theme/segmentFit';

/** A segment's padding on either side of its name, and what is left of it in a row that would otherwise lose its names. */
const SEGMENT_PAD = 12;
const TIGHT_PAD = 6;
/** The groove's padding and the space between its segments. */
export const WELL_PAD = 3;
export const WELL_GAP = 2;
/**
 * What a segment keeps to spare beyond its name. segmentFit lets a row through
 * that is a point too wide, which a strip on the web survives and Android's
 * one-line text does not: it cuts the name short.
 */
const SLACK = 2;
/** The widest an equal segment gets. A longer name sizes its own segment. */
const MAX_PINNED_WIDTH = 352;
/** The narrowest a segment with its glyph alone gets, so it stays a target for a thumb. */
const MIN_GLYPH_SEGMENT = 44;

/**
 * How a well holds its one row, the padding beside its names, and how wide the
 * well is, undefined where it takes the whole box.
 */
export interface WellForm {
  fit: SelectorFit;
  pad: number;
  width?: number;
}

/** The form before the labels are measured. */
export const UNMEASURED: WellForm = { fit: 'even', pad: SEGMENT_PAD };

/**
 * wellForm is how a well in a box `room` points wide holds labels of the given
 * one-line widths: equal segments as wide as the longest name, segments as
 * wide as their own names, those without their glyphs, glyphs alone, or the
 * dropdown. The well ends where its segments do. `glyph` is what a glyph and
 * its gap add to a segment, and null where not every segment has one.
 */
export function wellForm(room: number, labels: readonly number[], glyph: number | null): WellForm {
  const roomy = formAt(SEGMENT_PAD, room, labels, glyph);
  if (whole(roomy)) return roomy;
  const tight = formAt(TIGHT_PAD, room, labels, glyph);
  return whole(tight) || roomy.fit !== 'words' ? tight : roomy;
}

const whole = ({ fit }: WellForm) => fit === 'even' || fit === 'content';

function formAt(pad: number, room: number, labels: readonly number[], glyph: number | null): WellForm {
  const count = labels.length;
  const oneLine = labels.map((w) => Math.ceil(w) + (glyph ?? 0) + 2 * pad + SLACK);
  const pinned = Math.min(Math.max(...oneLine), MAX_PINNED_WIDTH);
  const words = glyph === null ? null : oneLine.map((w) => w - glyph);
  const { fit } = segmentFit(room - 2 * WELL_PAD, pinned, oneLine, WELL_GAP, words, true);
  const around = 2 * WELL_PAD + WELL_GAP * (count - 1);
  if (fit === 'even') return { fit, pad, width: pinned * count + around };
  if (fit === 'content') return { fit, pad, width: totalWidth(oneLine) + around };
  if (fit === 'words' && words) return { fit, pad, width: totalWidth(words) + around };
  const glyphs = MIN_GLYPH_SEGMENT * count + around;
  return fit === 'squeezed' && glyphs <= room ? { fit, pad, width: glyphs } : { fit, pad };
}

/**
 * segmentFlex is how a segment of the given form grows. Grow, shrink and basis
 * are named apart, since Yoga reads `flex: 1` as a basis of 0 whenever the
 * basis is auto, which would lay out segments by their names as equal shares.
 */
export function segmentFlex(fit: SelectorFit): { flexGrow: number; flexShrink: number; flexBasis: number | 'auto' } {
  return fit === 'content' || fit === 'words' ? { flexGrow: 1, flexShrink: 0, flexBasis: 'auto' } : { flexGrow: 1, flexShrink: 1, flexBasis: 0 };
}

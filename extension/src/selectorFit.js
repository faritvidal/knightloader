// How a well selector keeps to its one row, ported from glimstone's
// packages/core/src/segmentLayout.ts and selector.ts with the types stripped
// ("It keeps to one row" in the design language). Every well here has a glyph
// on each segment, so a row that does not fit drops them, and then shows them
// alone, each label staying the segment's name and its bubble.

/**
 * clientWidth rounds the room to a whole pixel, so a row that fits exactly can
 * come out half a pixel short.
 */
const SEGMENT_ROUNDING = 1;

const totalWidth = (widths) => widths.reduce((sum, w) => sum + w, 0);

/**
 * segmentFit decides how segments whose labels need `oneLine` pixels on one
 * line share `room`: at `even` pixels each, at their own widths, as words
 * without their glyphs, as glyphs alone, as the dropdown, or cut short. `even`
 * is null for a well whose segments hug their labels, and `words` is what each
 * needs without its glyph.
 */
function segmentFit(room, even, oneLine, gap, words, list) {
  const count = oneLine.length;
  const free = room + SEGMENT_ROUNDING - gap * (count - 1);
  const whole = (fit) => ({ fit, cut: oneLine.map(() => false) });
  if (even !== null && even * count <= free && oneLine.every((w) => w <= even + SEGMENT_ROUNDING)) return whole('even');
  if (totalWidth(oneLine) <= free) return whole('content');
  if (words) return whole(totalWidth(words) <= free ? 'words' : 'squeezed');
  if (list) return whole('list');
  const share = (room - gap * (count - 1)) / count;
  return { fit: 'truncated', cut: oneLine.map((w) => w > share + SEGMENT_ROUNDING) };
}

const SEGMENT_FORMS = ['glim-seg--content', 'glim-seg--words', 'glim-seg--squeezed'];

/** The width each segment takes with its content on one line. */
function oneLineWidths(segs) {
  const own = segs.map((s) => s.style.cssText);
  for (const s of segs) Object.assign(s.style, { flex: 'none', width: 'max-content', minWidth: '0', maxWidth: 'none' });
  const widths = segs.map((s) => parseFloat(getComputedStyle(s).width));
  segs.forEach((s, i) => (s.style.cssText = own[i]));
  return widths;
}

/** The watch on each well, so a well drawn again is not watched twice. */
const segmentWatches = new WeakMap();

/**
 * fitSegments keeps the well `track` on its one row, at once and whenever the
 * box or a segment resizes, since a late web font changes what a label needs.
 * Call it again whenever the segments are drawn anew. The words are put back
 * for each reading, so the well sees when they fit again. A `--hug` track is
 * given its width here, since its labels do not size it.
 */
function fitSegments(track) {
  segmentWatches.get(track)?.disconnect();
  const hug = track.classList.contains('glim-seg--hug');
  const segs = [...track.querySelectorAll(':scope > button')];
  const measure = () => {
    if (segs.length === 0) return;
    const shown = SEGMENT_FORMS.filter((c) => track.classList.contains(c));
    track.classList.remove(...shown);
    const { width, minWidth } = track.style;
    Object.assign(track.style, { width: '100%', minWidth: '0' });
    const oneLine = oneLineWidths(segs);
    track.classList.add('glim-seg--words');
    const words = oneLineWidths(segs);
    track.classList.remove('glim-seg--words');
    const style = getComputedStyle(track);
    const inset = parseFloat(style.paddingLeft) + parseFloat(style.paddingRight);
    const room = track.clientWidth - inset;
    const gap = parseFloat(style.columnGap) || 0;
    Object.assign(track.style, { width, minWidth });
    track.classList.add(...shown);
    // A hidden box measures nothing; it is laid out once it shows.
    if (room <= 0) return;
    const even = hug ? null : Math.floor((room - gap * (segs.length - 1)) / segs.length);
    const { fit } = segmentFit(room, even, oneLine, gap, words, false);
    track.classList.toggle('glim-seg--content', fit === 'content');
    track.classList.toggle('glim-seg--words', fit === 'words');
    track.classList.toggle('glim-seg--squeezed', fit === 'squeezed');
    for (const s of segs) {
      if (fit === 'squeezed') s.dataset.tip = s.querySelector(':scope > span')?.textContent ?? '';
      else delete s.dataset.tip;
    }
    if (!hug) return;
    const widths = { content: oneLine, words }[fit];
    const row = widths ? totalWidth(widths) + gap * (segs.length - 1) + inset + 1 : 0;
    track.style.width = row ? `${row}px` : '100%';
  };
  measure();
  const watch = new ResizeObserver(measure);
  watch.observe(track);
  if (track.parentElement) watch.observe(track.parentElement);
  for (const s of segs) watch.observe(s);
  segmentWatches.set(track, watch);
  void document.fonts?.ready.then(measure);
}

/** The thumb of each well and the observers that keep it in place. */
const thumbWatches = new WeakMap();

/**
 * clearSegments takes a well's segments out before they are drawn anew and
 * leaves its thumb, so the thumb can glide from the old choice to the new one.
 */
function clearSegments(track) {
  for (const seg of track.querySelectorAll(':scope > button')) seg.remove();
}

/**
 * watchSegThumb keeps a well's thumb under its chosen segment, ported from
 * glimstone's watchSelectorThumb. The thumb carries the accent fill, so the
 * choice glides from one segment to the next. It copies a segment's own
 * --accent, as a tab under rainbow sets one, and `data-placed` comes a frame
 * after the first placement, so the thumb lands without gliding in from the
 * corner. Call it again whenever the segments are drawn anew.
 */
function watchSegThumb(track) {
  let watch = thumbWatches.get(track);
  if (!watch) {
    const thumb = document.createElement('span');
    thumb.className = 'glim-seg-thumb';
    thumb.setAttribute('aria-hidden', 'true');
    const place = () => {
      const seg = track.querySelector(':scope > button[aria-pressed="true"]');
      if (!seg) {
        thumb.removeAttribute('data-placed');
        return;
      }
      const box = track.getBoundingClientRect();
      const r = seg.getBoundingClientRect();
      if (r.width === 0) return;
      thumb.style.width = `${r.width}px`;
      thumb.style.height = `${r.height}px`;
      thumb.style.translate = `${r.left - box.left - track.clientLeft}px ${r.top - box.top - track.clientTop}px`;
      const own = getComputedStyle(seg).getPropertyValue('--accent');
      if (own && own !== getComputedStyle(track).getPropertyValue('--accent')) thumb.style.setProperty('--accent', own);
      else thumb.style.removeProperty('--accent');
      if (!thumb.hasAttribute('data-placed')) requestAnimationFrame(() => thumb.setAttribute('data-placed', ''));
    };
    const resize = new ResizeObserver(place);
    resize.observe(track);
    new MutationObserver(place).observe(track, { childList: true, subtree: true, attributes: true, attributeFilter: ['aria-pressed', 'class'] });
    // A turn to right to left mirrors the segments without resizing any of them.
    new MutationObserver(place).observe(track.ownerDocument.documentElement, { attributes: true, attributeFilter: ['dir'] });
    watch = { thumb, place, resize };
    thumbWatches.set(track, watch);
  }
  if (watch.thumb.parentNode !== track) track.prepend(watch.thumb);
  for (const seg of track.querySelectorAll(':scope > button')) watch.resize.observe(seg);
  watch.place();
}

// The app's one tab strip and chip row, so tabs, chips and segments cannot
// drift apart. select="one" picks exactly one, as on the settings pages;
// select="many" toggles several, as the quick filters do. It is built from
// ui.tsx's segBase/segOn/segOff, and the arrow keys move along the strip and
// select, as in Swing.
import {
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type HTMLAttributes,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
  type RefObject,
} from 'react';
import { countSelectorHues } from '../lib/appearance';
import { useLabelMode, type LabelMode } from '../lib/labelModes';
import { IconExpand } from '../lib/icons';
import { ContextMenu, anchorBelow, useContextMenu, type MenuGroup, type MenuItem } from './ContextMenu';
import { Dropdown } from './Dropdown';
import { useReorder } from './dragLift';
import { segmentFit, totalWidth, type SegmentFit } from './segmentLayout';
import { hueStyle, segBase, segOff, segOn, useTooltip } from './ui';

export interface TabDef {
  /** Stable id, handed back by onSelect and used as the route segment. */
  id: string;
  label: string;
  /**
   * The glyph before the label, in the tab's hue in rainbow mode. Its size
   * comes from `glim-nav-row` (20px, like a sidebar row), which overrides the
   * glyph's own width and height attributes.
   */
  icon?: ReactNode;
  /** A count or short mark after the label. */
  badge?: ReactNode;
  /** Reachable but visibly empty, such as a settings page with no controls yet. */
  dim?: boolean;
  /**
   * Makes the tab a real link, so modified clicks open a new tab; a plain
   * click still goes to onSelect.
   */
  href?: string;
  /** The tooltip, for a label that may be truncated. */
  title?: string;
}

interface Common {
  items: TabDef[];
  /** Accessible name for the strip. */
  label: string;
  /** `md` is a page-level tab, `sm` a filter chip. */
  size?: 'sm' | 'md';
  /**
   * Whether an arrow key selects as it moves, as a JTabbedPane does. Defaults
   * to true for select="one"; pass false where selecting is expensive or
   * pushes a history entry.
   */
  activateOnFocus?: boolean;
  className?: string;
  /**
   * Long-press reordering: a hold of about 300ms with under 8px of movement
   * makes the tabs wiggle and lifts the held tab, which then follows the
   * pointer, as in CannonadeCommand's nav rail. Needs `onReorder` too, and
   * never changes `active`.
   */
  reorderable?: boolean;
  /** Called with the full, reordered list of ids after a drop. */
  onReorder?: (ids: string[]) => void;
  /**
   * `well` draws a small exclusive set as segments on one shared track, like
   * BombVault's shape picker, instead of separate badges.
   */
  variant?: 'default' | 'well';
  /**
   * `vertical` is the settings rail. It is a mode of this component so the
   * rail shares the reorder gesture, roving tabindex and rainbow wiring.
   */
  orientation?: 'horizontal' | 'vertical';
  /**
   * Lets every segment of a well hug its own label instead of taking the width
   * of the longest, for a selector at the end of a settings row, where a row
   * of equal segments would not fit beside the setting's name.
   */
  hug?: boolean;
  /**
   * Vertical only: the tabs share the strip's full height, each with a floor
   * height so a long list scrolls instead of shrinking to slivers.
   */
  fill?: boolean;
  /**
   * Vertical only: idle tabs take the sidebar's ground and its row hover, for
   * a rail that reads as part of the navigation beside it.
   */
  sidebarGround?: boolean;
  /** How much of each tab is drawn; see lib/labelModes.ts. */
  display?: LabelMode;
  /**
   * Opts a strip of glyphs into the tabs' label setting, as IconBadge's own
   * `labelled` does for a badge: the setting's glyph and hover modes show each
   * glyph alone with its name in the bubble. `display` wins where both are set.
   */
  labelled?: boolean;
  /**
   * Draws the strip as one FoldChip named by `label`, for a row that has run
   * out of room for its chips (lib/rowFit.ts). Its menu holds the tabs, each
   * with its badge, and picking one selects it as a click on the tab would.
   * `more` follows them, in place of what `after` shows beside the strip. The
   * chip follows the label setting as a strip of glyphs does, `labelled` included.
   */
  folded?: { icon: ReactNode; glyph?: boolean; more?: MenuItem[] };
}

export type TabsProps =
  | (Common & { select?: 'one'; active: string | null; onSelect: (id: string) => void })
  | (Common & { select: 'many'; active: ReadonlySet<string>; onSelect: (id: string) => void });

// Two steps of the 20/14/12/11 type scale: body for a page tab, dense for a chip.
const SIZE = {
  sm: 'gap-1.5 px-2.5 py-1 text-xs',
  md: 'gap-2 px-3 py-2 text-sm',
} as const;

// An idle tab on the sidebar's ground hovers as a sidebar row does.
const SIDEBAR_OFF = 'bg-stone-sidebar text-stone-textMuted hover:bg-hover hover:text-stone-text';

// A well segment reads bigger than a chip at the same stage, so it has its own
// padding; `sm` suits TaskProperties' smaller selectors.
const WELL_SIZE: Record<'sm' | 'md', string> = {
  sm: 'gap-1.5 px-2.5 py-1 text-xs',
  md: 'gap-2 px-3 py-1.5 text-sm',
};

/** The widest a pinned segment gets, in pixels. A longer label sizes its own segment. */
const MAX_PINNED_WIDTH = 352;

/** The space between segments, in the well's groove and in a bare strip. */
const WELL_GAP = '0.2rem';
const STRIP_GAP = '0.25rem';

/**
 * oneLineWidths measures each segment with its label on one line. The
 * segments are held to their flex share, so each is set to max-content for the
 * reading and given its own style back straight after. The width comes from
 * the computed style, since a window's scale-in animation shrinks the box.
 */
function oneLineWidths(segs: HTMLElement[]): number[] {
  const own = segs.map((s) => s.style.cssText);
  for (const s of segs) Object.assign(s.style, { flex: 'none', width: 'max-content', minWidth: '0', maxWidth: 'none' });
  const oneLine = segs.map((s) => parseFloat(getComputedStyle(s).width));
  segs.forEach((s, i) => (s.style.cssText = own[i]));
  return oneLine;
}

/** The width of each segment without its glyph. */
function wordWidths(track: HTMLElement, segs: HTMLElement[]): number[] {
  track.classList.add('glim-sel--words');
  const widths = oneLineWidths(segs);
  track.classList.remove('glim-sel--words');
  return widths;
}

/**
 * glyphWidth is the width of a segment showing its glyph alone, never less
 * than its height, so it stays a target for a thumb.
 */
function glyphWidth(track: HTMLElement, segs: HTMLElement[]): number {
  const shown = Array.from(track.querySelectorAll('[data-tab-label]:not(.sr-only)'));
  for (const l of shown) l.classList.add('sr-only');
  const width = Math.max(...oneLineWidths(segs), ...segs.map((s) => parseFloat(getComputedStyle(s).height) || 0));
  for (const l of shown) l.classList.remove('sr-only');
  return width;
}

/**
 * How a strip holds its one row. `pinned` is the width its segments share
 * while they fit at it, 0 for a strip whose segments hug their labels. `hug`
 * is how wide the track is with its segments side by side, or 0 where it takes
 * the whole box. `gives` marks a box sized by its content, which takes its
 * width from the track.
 */
interface StripLayout extends SegmentFit {
  pinned: number;
  hug: number;
  gives: boolean;
}

const sameLayout = (a: StripLayout | null, b: StripLayout) =>
  !!a &&
  a.fit === b.fit &&
  a.gives === b.gives &&
  Math.abs(a.pinned - b.pinned) < 0.5 &&
  Math.abs(a.hug - b.hug) < 0.5 &&
  a.cut.join() === b.cut.join();

/** Tabs renders a tab strip or chip row; see the props above for its modes. */
export function Tabs(props: TabsProps) {
  const {
    items,
    label,
    size = 'md',
    className = '',
    reorderable = false,
    onReorder,
    variant = 'default',
    orientation = 'horizontal',
    hug = false,
    fill = false,
    sidebarGround = false,
    display: asked,
    labelled = false,
    folded,
  } = props;
  const labelMode = useLabelMode('tabs');
  const display: LabelMode = asked ?? (labelled ? (labelMode === 'hover' ? 'glyph' : labelMode) : 'both');
  const isWell = variant === 'well';
  const vertical = orientation === 'vertical';
  // A strip whose tabs are links chooses a page, and each tab owns a palette
  // position. A selector that sets a value owns one for all its segments, so
  // the chosen one is filled with the selector's colour and two selectors in
  // one card can be told apart. The rainbow engine counts the selectors out in
  // the order they stand, and one that appears, leaves or moves changes the
  // count, hence on every commit.
  const pages = vertical || items.some((item) => item.href !== undefined);
  useLayoutEffect(() => {
    if (pages) return;
    countSelectorHues();
    return countSelectorHues;
  });

  // `hover` renders the label collapsed rather than omitting it, so it grows
  // back in place without re-measuring anything.
  const showIcon = display !== 'text';
  const labelOnHover = display === 'hover';
  const showLabel = display === 'both' || display === 'text' || labelOnHover;
  // In glyph mode the label becomes the accessible name and tooltip.
  const nameOnly = display === 'glyph';

  const many = props.select === 'many';
  const chosen = props.select === 'many' ? props.active : null;
  const only = props.select === 'many' ? null : props.active;
  const { onSelect } = props;
  const auto = props.activateOnFocus ?? !many;

  const strip = useRef<HTMLDivElement>(null);
  const isOn = (id: string) => (chosen ? chosen.has(id) : only === id);

  function tabNodes(): HTMLElement[] {
    return Array.from(strip.current?.querySelectorAll<HTMLElement>('[data-tab-id]') ?? []);
  }

  // Long-press reordering, ported from CannonadeCommand's nav rail; see
  // dragLift.ts. A tab is a click target too, so a mouse arms it by holding.
  const drag = useReorder({
    ids: items.map((i) => i.id),
    container: strip,
    attr: 'data-tab-id',
    axis: vertical ? 'y' : 'x',
    arm: 'hold',
    enabled: reorderable,
    onReorder,
  });
  const byId = new Map(items.map((i) => [i.id, i] as const));
  const orderedItems = drag.order.map((id) => byId.get(id)).filter((i): i is TabDef => !!i);

  // A well pins its segments to the width of its longest label. Glyphs alone
  // are of one width, so there is nothing to pin.
  const pins = isWell && !vertical && !nameOnly && !hug;
  const gap = isWell ? WELL_GAP : STRIP_GAP;

  // A horizontal strip keeps to one row (GlimStone, "It keeps to one row"):
  // pinned while every label fits its pinned width, shared by the labels'
  // one-line widths after that. Where every segment has a glyph, those go next,
  // and then the words. Any other strip turns into the dropdown if it picks one
  // value and cuts its long labels short if it toggles several. Measured again
  // whenever the box or a segment resizes, since a font that arrives late
  // changes what a label needs. Hidden glyphs or labels and the segments behind
  // the dropdown are put back for each reading, so the strip sees when they fit.
  const canSqueeze = display === 'both' && items.length > 0 && items.every((i) => i.icon);
  const [layout, setLayout] = useState<StripLayout | null>(null);
  const labels = items.map((i) => i.label).join('\n');
  useLayoutEffect(() => {
    const el = strip.current;
    if (vertical || !el) {
      setLayout(null);
      return;
    }
    const segs = Array.from(el.querySelectorAll<HTMLElement>(':scope > [data-tab-id]'));
    function measure() {
      // A hidden box measures nothing; it is laid out once it shows.
      if (!el || segs.length === 0 || el.getClientRects().length === 0) return;
      const hidden = Array.from(el.querySelectorAll('[data-tab-label].sr-only'));
      for (const l of hidden) l.classList.remove('sr-only');
      const forms = ['glim-sel--listed', 'glim-sel--words'].filter((form) => el.classList.contains(form));
      el.classList.remove(...forms);
      // The track is only as wide as its segments; given the whole box for the
      // reading, it shows the room it could take.
      const { width, minWidth, maxWidth } = el.style;
      Object.assign(el.style, { width: '100%', minWidth: '0', maxWidth: 'none' });
      const oneLine = oneLineWidths(segs);
      const own = getComputedStyle(el);
      const inset = parseFloat(own.paddingLeft) + parseFloat(own.paddingRight);
      const room = el.clientWidth - inset;
      const gapPx = parseFloat(own.columnGap) || 0;
      // A box sized by its content leaves no room, since the labels do not size
      // the track. The row then takes what it asks for and hands it to the box.
      const pinned = pins ? Math.min(Math.max(...oneLine), MAX_PINNED_WIDTH) : 0;
      const words = canSqueeze ? wordWidths(el, segs) : null;
      const fits = segmentFit(room > 0 ? room : Infinity, pinned || null, oneLine, gapPx, words, !many);
      const gaps = gapPx * (segs.length - 1);
      const glyphs = fits.fit === 'squeezed' ? glyphWidth(el, segs) * segs.length : 0;
      Object.assign(el.style, { width, minWidth, maxWidth });
      for (const l of hidden) l.classList.add('sr-only');
      el.classList.add(...forms);
      const row = {
        even: pinned * segs.length,
        content: totalWidth(oneLine),
        words: totalWidth(words ?? []),
        squeezed: glyphs + gaps <= room ? glyphs : 0,
        list: 0,
        truncated: 0,
      }[fits.fit];
      // A pixel over, so rounding cannot leave the last segment short of room.
      const next = { ...fits, pinned, hug: row && row + gaps + inset + 1, gives: room <= 0 };
      setLayout((last) => (sameLayout(last, next) ? last : next));
    }
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    if (el.parentElement) watch.observe(el.parentElement);
    for (const seg of segs) watch.observe(seg);
    void document.fonts?.ready.then(measure);
    return () => watch.disconnect();
  }, [vertical, pins, labels, canSqueeze, many, display, size]);

  // Pinned segments start from the pinned width while they fit at it, and
  // segments laid out by their labels start from those. Squeezed or cut short,
  // they take even shares of the row, and their floor gives way so the row
  // never overflows its box.
  const fit = layout?.fit ?? 'even';
  const listed = fit === 'list';
  const squeezed = fit === 'squeezed';
  const segmentFlex: CSSProperties = vertical
    ? {}
    : squeezed || listed || fit === 'truncated'
      ? { flex: '1 1 0', minWidth: 0 }
      : { flex: fit === 'even' && layout?.pinned ? `1 0 ${layout.pinned}px` : '1 0 auto' };
  // The track's labels do not size it (contain: inline-size), so it is given
  // its width here. A fixed width would hold a grid column open as the window
  // narrows, so it is a limit on the box's width, except in a box sized by its
  // content.
  const trackWidth: CSSProperties = !layout
    ? {}
    : !layout.hug
      ? { width: '100%' }
      : layout.gives
        ? { width: `${layout.hug}px` }
        : { width: '100%', maxWidth: `${layout.hug}px` };

  // Roving tabindex: the strip is one tab stop and the arrows move inside it.
  const roved = Math.max(
    0,
    orderedItems.findIndex((i) => isOn(i.id)),
  );

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    // The dropdown's keys reach the track through the menu's portal too.
    if (listed) return;
    // Space on an <a> would scroll the page instead of activating it.
    if (e.key === ' ' && e.target instanceof HTMLAnchorElement) {
      const id = e.target.getAttribute('data-tab-id');
      if (id) {
        e.preventDefault();
        onSelect(id);
      }
      return;
    }

    const [fwd, back] = vertical ? ['ArrowDown', 'ArrowUp'] : ['ArrowRight', 'ArrowLeft'];
    if (![fwd, back, 'Home', 'End'].includes(e.key)) return;
    const nodes = tabNodes();
    if (nodes.length === 0) return;

    // A horizontal strip reverses in RTL; a vertical one never does.
    const rtl = !vertical && strip.current ? getComputedStyle(strip.current).direction === 'rtl' : false;
    const step = e.key === fwd ? (rtl ? -1 : 1) : e.key === back ? (rtl ? 1 : -1) : 0;

    const here = nodes.indexOf(document.activeElement as HTMLElement);
    const next =
      e.key === 'Home'
        ? 0
        : e.key === 'End'
          ? nodes.length - 1
          : here < 0
            ? 0
            : (here + step + nodes.length) % nodes.length;

    e.preventDefault();
    const node = nodes[next];
    node?.focus();
    const id = node?.getAttribute('data-tab-id');
    if (auto && id) onSelect(id);
  }

  function onClick(e: MouseEvent<HTMLElement>, item: TabDef) {
    // No click follows a release that ends off the tab or after the reorder
    // moved the tab's node, so the drag's flag can outlive its gesture; see
    // endsDrag for how that stays harmless.
    if (drag.endsDrag(e)) {
      e.preventDefault();
      e.stopPropagation();
      return;
    }
    // A modified click on a link is left to the browser.
    if (item.href && (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0)) return;
    e.preventDefault();
    onSelect(item.id);
  }

  if (folded) {
    const lit = items.filter((i) => isOn(i.id)).length;
    const glyph = folded.glyph || display === 'glyph';
    return (
      <FoldChip
        label={label}
        icon={glyph || showIcon ? folded.icon : null}
        glyph={glyph}
        lit={lit > 0}
        count={many && lit > 0 ? lit : undefined}
        groups={[
          {
            id: 'tabs',
            many,
            items: items.map((i) => ({
              id: i.id,
              label: i.label,
              icon: i.icon,
              detail: typeof i.badge === 'number' || typeof i.badge === 'string' ? String(i.badge) : undefined,
              checked: isOn(i.id),
              onSelect: () => onSelect(i.id),
            })),
          },
          { id: 'more', items: folded.more ?? [] },
        ]}
      />
    );
  }

  return (
    <div
      ref={strip}
      role={listed ? undefined : many ? 'group' : 'tablist'}
      aria-label={listed ? undefined : label}
      aria-orientation={listed ? undefined : vertical ? 'vertical' : 'horizontal'}
      data-hue-selector={pages ? undefined : ''}
      data-strip={vertical ? undefined : ''}
      onKeyDown={onKeyDown}
      // Horizontal strips, the well included, keep to one row and never
      // scroll, so they never push the page sideways. The vertical rail
      // scrolls; min-h-0 lets it shrink below its content inside a flex parent.
      //
      // A reorderable strip is the tabs' offsetParent, the layout a drag
      // measures in. A reorderable rail also gets 4px of room inside its
      // clipping edge for the lift's scale and the reduced-motion outline,
      // which the negative margin takes back so the tiles stay put.
      //
      // The well's groove is surface3, the one step that differs from both
      // places a well sits, a card and a glim-well; surface2 would vanish into
      // a glim-well, which is surface2 itself.
      //
      // A horizontal track is as wide as its segments and never wider than its
      // room (trackWidth). A row that does not fit gives way inside its box, so
      // its labels must not widen the box around it: without the containment a
      // grid or flex parent grows to hold the whole row, and the strip never
      // sees that it ran out of room.
      className={
        vertical
          ? `flex min-h-0 flex-col gap-1 overflow-y-auto ${fill ? 'h-full' : ''} ${
              reorderable ? 'relative -mx-1 px-1' : ''
            } ${className}`
          : `flex max-w-full flex-nowrap items-center [contain:inline-size] ${
              isWell ? 'rounded-[var(--radius-pill)] bg-stone-surface3 p-[0.2rem]' : reorderable ? 'relative' : ''
            } ${listed ? 'glim-sel--listed' : ''} ${fit === 'words' ? 'glim-sel--words' : ''} ${className}`
      }
      style={vertical ? undefined : { gap, ...trackWidth }}
    >
      {orderedItems.map((item, i) => {
        const on = isOn(item.id);
        const look = drag.look(item.id);
        // A long press would otherwise select the label, and on iOS open the
        // link callout, which only CSS can turn off.
        const grip = reorderable ? 'select-none [-webkit-touch-callout:none]' : '';
        // A vertical tile is a row in both and text modes, and a centred glyph
        // (over a collapsed label in hover mode) in glyph and hover modes.
        const stacked = vertical && (display === 'glyph' || labelOnHover);
        // A tab without a glyph keeps its label in glyph mode rather than
        // rendering as an empty box.
        const glyphless = nameOnly && !item.icon;
        // In hover mode a stacked tile has the shape of the phone's bottom bar
        // tab (GlimStone 2.3.0): 48px for a 20px glyph, a 2px gap and a caption
        // line, with about 5px above and below. At 40px with the row's 14px
        // label, the label gets a 6px sliver.
        const captioned = stacked && labelOnHover;
        // A filling tile grows from zero rather than from its content, so a
        // label on two lines does not make its tile taller than the rest.
        const cls = vertical
          ? // Sized like Sidebar.tsx's navBase rows beside it.
            `${segBase} glim-nav-row glim-hue glim-hue-icon group ${on ? `glim-active ${segOn}` : sidebarGround ? SIDEBAR_OFF : segOff}
              flex w-full min-w-0 overflow-hidden text-body
              ${stacked ? `flex-col items-center justify-center gap-0.5 px-2 ${captioned ? 'py-1' : 'py-1.5'}` : 'flex-row items-center gap-3 px-3'}
              ${fill ? `${captioned ? 'min-h-12' : 'min-h-10'} grow shrink-0 basis-0` : ''}
              ${!on && item.dim ? 'opacity-60' : ''}
              ${look} ${grip}`
          : isWell
          ? // An idle segment has no fill of its own and shows the surface3
            // groove until the pointer lights it (rule 21). The chosen one is
            // filled with the colour its selector was counted.
            `${segBase} glim-nav-row ${pages ? '' : 'glim-hue'} justify-center text-center leading-snug ${WELL_SIZE[size]}
              ${on ? 'glim-active bg-accent text-accentContrast' : 'bg-transparent text-stone-textSub hover:bg-hover hover:text-stone-text'}
              flex items-center ${!on && item.dim ? 'opacity-60' : ''}`
          : `${segBase} glim-nav-row glim-hue glim-hue-icon ${on ? `glim-active ${segOn}` : segOff} ${
              SIZE[size]
            } flex max-w-full items-center justify-center ${!on && item.dim ? 'opacity-60' : ''}
              ${look} ${grip}`;

        // In hover mode the label grows from zero height inside a centred
        // tile, pushing the glyph up without the tile changing size. Focus
        // reveals it too. The ceiling is the label's own line box: a line
        // height of 1 cuts off every descender in a box that hides its overflow.
        const hiddenLabel =
          'glim-label-reactive glim-label-reactive-y leading-[1.4] max-h-0 opacity-0 group-hover:max-h-[1.4em] ' +
          'group-hover:opacity-100 group-focus-visible:max-h-[1.4em] group-focus-visible:opacity-100';
        const inner = (
          <>
            {showIcon && item.icon}
            {(showLabel || glyphless) && (
              // A rail tile beside its glyph takes a second line where its name
              // needs one, split evenly. A 20px line holds the font at 14px, so
              // two lines fill the 40px every tile has without cutting a
              // descender, and the clip reaches 3px further for the marks that
              // Arabic and Devanagari set outside the line. A strip's label
              // never takes a second line: cut short, it keeps its whole text
              // in the bubble, and squeezed it stays the segment's name.
              <span
                data-tab-label
                className={`${
                  vertical && !stacked
                    ? 'line-clamp-2 overflow-clip [overflow-clip-margin:3px] break-words text-balance leading-5'
                    : 'min-w-0 truncate'
                } ${squeezed ? 'sr-only' : ''} ${labelOnHover ? hiddenLabel : ''} ${captioned ? 'text-xs' : ''}`}
              >
                {item.label}
              </span>
            )}
            {item.badge !== undefined && item.badge !== null && (
              // On the filled tab the badge takes the ink colour.
              <span
                className="glim-num rounded-[var(--radius-pill)] px-1 text-meta font-semibold leading-none
                  text-stone-textMuted [.glim-active_&]:bg-black/15 [.glim-active_&]:text-current"
              >
                {item.badge}
              </span>
            )}
          </>
        );

        const shared: TabShared = {
          'data-tab-id': item.id,
          // What GlimStone's free amount looks for to lie over its segment.
          'data-sel-id': listed ? undefined : item.id,
          'aria-label': nameOnly && !glyphless ? item.label : undefined,
          // Behind the dropdown a segment is only there to be measured.
          'aria-hidden': listed || undefined,
          tabIndex: i === roved && !listed ? 0 : -1,
          style: isWell
            ? // The filled segment follows the shape setting, or its square
              // corner would poke out of the track's rounded one. Inline, since
              // two competing radius classes resolve by stylesheet order.
              { ...segmentFlex, borderRadius: 'var(--radius-pill)' }
            : // A tab of a strip that chooses a page has its own position. A
              // selector's segments inherit the one their strip was counted.
              { ...hueStyle(pages ? i : undefined), ...segmentFlex },
          className: cls,
          // A native link drag would fire pointercancel and end the reorder.
          draggable: reorderable ? false : undefined,
          onPointerDown: reorderable ? (e: PointerEvent<HTMLElement>) => drag.press(e, item.id) : undefined,
          onClick: (e: MouseEvent<HTMLElement>) => onClick(e, item),
        };

        return (
          <TabTrigger
            key={item.id}
            href={item.href}
            many={many}
            on={on}
            tip={item.title ?? (nameOnly || squeezed || layout?.cut[i] ? item.label : undefined)}
            shared={shared}
          >
            {inner}
          </TabTrigger>
        );
      })}
      {listed && (
        <div className="glim-sel-list">
          <Dropdown
            label={label}
            look={size === 'sm' ? 'dense' : 'field'}
            width="fill"
            value={only}
            options={items.map((i) => ({ value: i.id, label: i.label }))}
            onChange={onSelect}
          />
        </div>
      )}
    </div>
  );
}

/**
 * FoldChip stands in for a strip of chips the row has no room for: one chip in
 * their look that opens them as a menu, lit while any of them is. `glyph`
 * leaves it the glyph and the chevron, with the name in its bubble.
 */
export function FoldChip({
  label,
  icon,
  glyph = false,
  lit = false,
  count,
  groups,
}: {
  label: string;
  icon: ReactNode;
  glyph?: boolean;
  lit?: boolean;
  /** How many of its chips are lit, where more than one can be. */
  count?: number;
  groups: MenuGroup[];
}) {
  const menu = useContextMenu();
  const bubble = useTooltip<HTMLButtonElement>(glyph ? label : undefined);
  const { role: _tipRole, tabIndex: _tipTabIndex, ref, ...tipProps } = bubble.triggerProps;
  return (
    <>
      <button
        ref={ref as RefObject<HTMLButtonElement | null>}
        type="button"
        aria-label={glyph ? label : undefined}
        aria-haspopup="menu"
        aria-expanded={!!menu.anchor}
        {...(glyph ? tipProps : undefined)}
        onClick={(e) => menu.openAt(anchorBelow(e.currentTarget), e.currentTarget)}
        className={`${segBase} ${lit ? `glim-active ${segOn}` : segOff} ${SIZE.sm} flex shrink-0 items-center
          [&_svg]:h-3.5 [&_svg]:w-3.5`}
      >
        {icon}
        {!glyph && <span className="whitespace-nowrap">{label}</span>}
        {count !== undefined && (
          <span
            className="glim-num rounded-[var(--radius-pill)] px-1 text-meta font-semibold leading-none
              text-stone-textMuted [.glim-active_&]:bg-black/15 [.glim-active_&]:text-current"
          >
            {count}
          </span>
        )}
        <IconExpand />
      </button>
      {bubble.node}
      {menu.anchor && <ContextMenu anchor={menu.anchor} label={label} onClose={menu.close} groups={groups} />}
    </>
  );
}

type TabShared = HTMLAttributes<HTMLElement> & { 'data-tab-id': string; 'data-sel-id'?: string };

/**
 * TabTrigger is one tab, a component of its own because the tooltip is a hook.
 * `tip` is what the tab cannot show itself: its name in glyph mode, or the
 * whole of a label that may be truncated.
 */
function TabTrigger({
  href,
  many,
  on,
  tip,
  shared,
  children,
}: {
  href?: string;
  many: boolean;
  on: boolean;
  tip?: string;
  shared: TabShared;
  children: ReactNode;
}) {
  const bubble = useTooltip<HTMLElement>(tip);
  // A tab has a role of its own and a roving tab stop, so the trigger's go.
  const { role: _tipRole, tabIndex: _tipTabIndex, ref, ...tipHoverProps } = bubble.triggerProps;
  const tipProps = tip ? tipHoverProps : undefined;
  return (
    <>
      {href ? (
        <a
          ref={ref as RefObject<HTMLAnchorElement | null>}
          href={href}
          role={many ? undefined : 'tab'}
          aria-selected={many ? undefined : on}
          aria-current={on ? 'page' : undefined}
          {...shared}
          {...tipProps}
        >
          {children}
        </a>
      ) : (
        <button
          ref={ref as RefObject<HTMLButtonElement | null>}
          type="button"
          role={many ? undefined : 'tab'}
          aria-selected={many ? undefined : on}
          aria-pressed={many ? on : undefined}
          {...shared}
          {...tipProps}
        >
          {children}
        </button>
      )}
      {bubble.node}
    </>
  );
}

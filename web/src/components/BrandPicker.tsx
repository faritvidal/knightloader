// A picker of brands (GlimStone, "Pickers and wizards"): one window, every
// provider a tile in the shape of the README's buttons with its logo at the
// start and its name beside it. The debrid services, the captcha services, the
// hosters, the VPN providers and the MCP clients are all picked from it, so
// their windows look the same. The tile is ReadmeButton's markup, with one
// fitting of long names for the whole window rather than one per tile, since
// several hundred hosters would each pay for their own. Under the pointer a
// tile lights up in its brand's colour, never the accent ("Brand tiles").
import { keepReadmeFit } from '@glimstone/core';
import { useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from 'react';
import { pickFirstTile, pickTileKey } from '../lib/picker';
import { HosterIcon, hostPaint, monogramPaint, type Paint } from './HosterIcon';
import { InfoBubble } from './ui';

export interface Brand {
  id: string;
  name: string;
  /** The second line, shown under the pointer: the brand's site, or that it is connected. */
  sub?: string;
  /** The host or address the logo is fetched for, where the brand brings no mark of its own. */
  host?: string;
  /** Keeps the second line in view at rest, for one that says a state. */
  held?: boolean;
  /** A logo of the page's own in place of the one fetched for host. */
  mark?: ReactNode;
  /** The mark is the brand's name written out, so it stands on the tile in the name's place. */
  wordmark?: boolean;
  /** The `.glim-tile-*` class the tile lights up in. */
  tile?: string;
  /** The colours the tile lights up in, for a brand without a class; a host's are its logo's. */
  paint?: Paint;
  /** Why the brand cannot be picked, behind an (i) on a greyed-out tile. */
  unavailable?: string;
}

/** The part of the window a picker's tiles share: every list of tiles in it. */
const pickArea = (el: Element): HTMLElement | null => el.closest<HTMLElement>('[role="dialog"]');

/** siteOf is the site an address belongs to, as a second line: its host without "www". */
export function siteOf(address: string): string {
  try {
    return new URL(address).hostname.replace(/^www\./, '');
  } catch {
    return '';
  }
}

function tileKey(e: KeyboardEvent<HTMLUListElement>) {
  const area = pickArea(e.currentTarget) ?? e.currentTarget;
  if (pickTileKey(e.key, e.target as Element, area)) e.preventDefault();
}

export function BrandPicker({
  brands,
  onPick,
  none,
  selected,
}: {
  brands: Brand[];
  onPick: (id: string) => void;
  /** What to say when there is no brand to pick. */
  none: string;
  /** The brand picked before, which stands marked and takes the focus when Back leads from its form to the tiles. */
  selected?: string;
}) {
  const list = useRef<HTMLUListElement>(null);
  useLayoutEffect(() => {
    const area = list.current && pickArea(list.current);
    if (area) pickFirstTile(area)?.focus();
  }, []);
  useLayoutEffect(() => (list.current ? keepReadmeFit(list.current) : undefined), [brands]);
  if (brands.length === 0) return <p className="px-2 py-6 text-center text-sm text-stone-textMuted">{none}</p>;
  return (
    <ul ref={list} data-new="account-picker" className="glim-provider-pick" onKeyDown={tileKey}>
      {brands.map((b) => (
        <BrandTile key={b.id} brand={b} current={b.id === selected} onPick={onPick} />
      ))}
    </ul>
  );
}

/**
 * BrandTile is one brand's tile. A logo the instance fetched for its host
 * tells its colours only once it has been read, so the tile keeps them.
 */
function BrandTile({ brand: b, current, onPick }: { brand: Brand; current: boolean; onPick: (id: string) => void }) {
  const [read, setRead] = useState<Paint>();
  const button = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (current) button.current?.focus();
  }, [current]);
  const paint = b.tile ? undefined : (b.paint ?? read ?? (b.host ? hostPaint(b.host) : monogramPaint(b.name)));
  const colours = paint && ({ '--tile': paint.tile, '--tile-ink': paint.ink } as CSSProperties);
  const face = (
    <>
      <span className={`glim-readme-btn-mark ${b.wordmark ? 'glim-readme-btn-mark--wordmark' : ''}`} aria-hidden>
        {/* Lazy, so only tiles scrolled into view fetch their logo. */}
        {b.mark ?? <HosterIcon host={b.host ?? ''} size={25} lit={!b.unavailable} onPaint={setRead} />}
      </span>
      <span className="glim-readme-btn-text">
        <span className="glim-readme-btn-name">{b.name}</span>
        {b.sub && <span className="glim-readme-btn-sub">{b.sub}</span>}
      </span>
    </>
  );
  const label = b.sub ? `${b.name} ${b.sub}` : b.name;
  if (b.unavailable) {
    return (
      <li className="glim-readme-btn-unit group glim-readme-btn-soon">
        <span className="glim-readme-btn" aria-disabled aria-label={label}>
          {face}
        </span>
        <span className="glim-readme-btn-hint text-stone-textSub">
          <InfoBubble tip={b.unavailable} />
        </span>
      </li>
    );
  }
  return (
    <li
      style={colours}
      className={`glim-readme-btn-unit group ${b.tile ?? ''} ${b.held ? 'glim-readme-btn-unit--note' : ''}`}
    >
      <button
        ref={button}
        type="button"
        onClick={() => onPick(b.id)}
        aria-label={label}
        aria-current={current || undefined}
        className="glim-readme-btn glim-brand-tile"
      >
        {face}
      </button>
      <span className="glim-readme-btn-sheen" aria-hidden />
    </li>
  );
}

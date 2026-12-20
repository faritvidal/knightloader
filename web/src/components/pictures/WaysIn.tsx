import { useT } from '../../lib/i18n';
import { ART, Kit, Part, Pop, fitWidth, type KitName } from './art';
import { HUE, pictureHue, useRoom, useStage } from './scene';
import { HubLabel, SpokeLabel, Stream, lineOf, spokeLayout, type SpokeShape } from './spokes';

/** One way a link reaches the collector. */
export interface Way {
  id: string;
  name: string;
  /** What stands for the way, drawn from the kit. */
  thing: KitName;
  /** Open for links, switched off, or with nothing set up for it yet. */
  state: 'on' | 'off' | 'unset';
  /** What an open way reads from: a folder, a device, a count. */
  detail?: string;
}

const SIZES = { pitch: 50, hub: 34, node: 18 };

/**
 * WaysIn draws every way a link reaches the collector as a line into it. A way
 * that is open carries packets, one that is off or not set up stands grey, and
 * a click on a way goes to where it is set up.
 */
export function WaysIn({
  ways,
  label,
  onPick,
}: {
  ways: Way[];
  /** What the picture shows, read out before the ways. */
  label: string;
  onPick: (id: string) => void;
}) {
  const { t } = useT();
  const idle = { off: t('settings.modules.off'), unset: t('settings.selftest.status.skipped') };
  const drawn = ways.map((way) => ({ way, sub: way.state === 'on' ? way.detail : idle[way.state] }));
  const alt = `${label}: ${drawn.map((d) => (d.way.state === 'on' ? d.way.name : `${d.way.name} (${d.sub})`)).join(', ')}`;
  // Only the wide picture is laid out at the card's width.
  const { box, room } = useRoom<HTMLDivElement>();
  return (
    <div ref={box} data-new="ways-in" className="kl-pic @container">
      {(['wide', 'narrow'] as const).map((shape) => (
        <Net key={shape} shape={shape} drawn={drawn} alt={alt} room={room} onPick={onPick} />
      ))}
    </div>
  );
}

function Net({
  shape,
  drawn,
  alt,
  room,
  onPick,
}: {
  shape: SpokeShape;
  drawn: { way: Way; sub?: string }[];
  alt: string;
  room: number;
  onPick: (id: string) => void;
}) {
  const { t } = useT();
  const { stage, still } = useStage(drawn.map((d) => `${d.way.id}:${d.way.state}`).join(' '));
  const { width, height, hub, hubLabel, spokes } = spokeLayout(shape, drawn.length, SIZES, room);
  return (
    <svg
      ref={stage}
      viewBox={`0 0 ${width} ${height}`}
      role="group"
      aria-label={alt}
      className={`${ART} mx-auto w-full overflow-visible ${
        shape === 'wide' ? 'kl-net-wide kl-net-42' : 'kl-net-narrow kl-net-42 max-w-[26rem]'
      }`}
    >
      {drawn.map(({ way, sub }, i) => {
        const spoke = spokes[i];
        const on = way.state === 'on';
        return (
          <g key={way.id} data-part={`way-${way.id}`} className={`glim-art-l${2 + (i % 4)} ${pictureHue(i + 1).className}`} style={pictureHue(i + 1).style} data-way={way.id} data-state={way.state}>
            {on ? <path d={lineOf(spoke)} fill="none" stroke={HUE} strokeWidth="2" strokeLinecap="round" /> : <path d={lineOf(spoke)} className="kl-art-track" />}
            {/* A link comes in, so the packet walks the line towards the hub. */}
            {on && !still && <Stream from={spoke.to} to={spoke.from} lead={0.2 + (i % 4) * 0.35} />}
            <g
              className="kl-net-node"
              tabIndex={0}
              role="button"
              aria-label={sub ? `${way.name} (${sub})` : way.name}
              onClick={() => onPick(way.id)}
              onKeyDown={(e) => {
                if (e.key !== 'Enter' && e.key !== ' ') return;
                e.preventDefault();
                onPick(way.id);
              }}
            >
              <circle className="kl-net-ring" cx={spoke.x} cy={spoke.y} r={SIZES.node + 5} />
              {/* Unpainted, so the whole place answers the pointer. */}
              <circle cx={spoke.x} cy={spoke.y} r={SIZES.node} fill="none" pointerEvents="visibleFill" />
              <g opacity={on ? undefined : 0.4}>
                <Kit name={way.thing} x={spoke.x} y={spoke.y} width={fitWidth(way.thing, SIZES.node * 2)} />
              </g>
            </g>
            <SpokeLabel at={spoke.label} name={way.name} sub={sub} faint={!on} />
          </g>
        );
      })}
      <Part name="collector" layer={1}>
        <g data-hub {...pictureHue(0)}>
          <Pop x={hub.x} y={hub.y}>
            <Kit name="tray" x={0} y={0} width={SIZES.hub * 2.1} />
          </Pop>
        </g>
      </Part>
      <HubLabel at={hubLabel}>{t('nav.collector')}</HubLabel>
    </svg>
  );
}

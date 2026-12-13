import { useT } from '../../lib/i18n';
import { useTooltip } from '../ui';
import { ART, Kit, Lit, Part, Pop, fitWidth, type KitName } from './art';
import { trip, useStage, type Trip } from './scene';
import { Hop, Traveller, litFrom, loopOf, type Loop } from './station';

/** Which of the steps after a download are switched on. The download itself always happens. */
export interface AfterDownloadSteps {
  verify: boolean;
  repair: boolean;
  unpack: boolean;
  move: boolean;
  cleanup: boolean;
}

/** Where a station's setting is: the words that say so, and the way there. */
export interface StationWay {
  leadsTo: string;
  go: () => void;
}

/** The ways by station. The download itself and the finished file have nothing to set. */
export type StationWays = Partial<Record<keyof AfterDownloadSteps, StationWay>>;

interface Station {
  id: string;
  label: string;
  /** What stands at the station, and which groups of it. */
  thing: { name: KitName; only?: string[] };
  on: boolean;
  way?: StationWay;
}

interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Where the stations stand and where their names go: side by side in a wide card, stacked in a narrow one. */
interface Arrangement {
  width: number;
  height: number;
  at: (i: number) => [x: number, y: number];
  caption: (i: number) => Box;
  /** A station and its name together, which is what a station with a way answers the pointer on. */
  cell: (i: number) => Box;
  captionClass: string;
  className: string;
  /** How big a station's thing stands. */
  size: number;
}

const ROW: Arrangement = {
  width: 616,
  height: 104,
  at: (i) => [44 + i * 88, 28],
  caption: (i) => ({ x: 2 + i * 88, y: 58, width: 84, height: 44 }),
  cell: (i) => ({ x: 2 + i * 88, y: 2, width: 84, height: 100 }),
  captionClass: 'items-center text-center',
  className: 'kl-net-wide kl-net-38 max-w-[44rem]',
  size: 46,
};

const COLUMN: Arrangement = {
  width: 290,
  height: 292,
  at: (i) => [26, 26 + i * 40],
  caption: (i) => ({ x: 56, y: 8 + i * 40, width: 230, height: 36 }),
  cell: (i) => ({ x: 2, y: 6 + i * 40, width: 286, height: 40 }),
  captionClass: 'justify-center',
  className: 'kl-net-narrow kl-net-38 max-w-[20rem]',
  size: 30,
};

const RADIUS = 17;
// Seconds a station works on the file.
const WORK = 0.9;

/**
 * AfterDownload plays what happens to a file once it has arrived, with the
 * steps that are switched on. A station that is on takes the file in and
 * answers; one that is off stays grey and the file passes it. A station with a
 * way leads to its setting on a click or Enter.
 */
export function AfterDownload({
  steps,
  title,
  ways = {},
}: {
  steps: AfterDownloadSteps;
  title: string;
  ways?: StationWays;
}) {
  const { t } = useT();
  const stations: Station[] = [
    { id: 'download', label: t('status.running'), thing: { name: 'cloud' }, on: true },
    { id: 'verify', label: t('status.verifying'), thing: { name: 'shield', only: ['shield-body', 'shield-check'] }, on: steps.verify, way: ways.verify },
    { id: 'repair', label: t('status.repairing'), thing: { name: 'shield', only: ['shield-body', 'shield-plaster'] }, on: steps.repair, way: ways.repair },
    { id: 'unpack', label: t('status.extracting'), thing: { name: 'zip' }, on: steps.unpack, way: ways.unpack },
    { id: 'move', label: t('picture.journey.move'), thing: { name: 'folder' }, on: steps.move, way: ways.move },
    { id: 'cleanup', label: t('picture.journey.cleanup'), thing: { name: 'bin' }, on: steps.cleanup, way: ways.cleanup },
  ];
  // Read out as the steps that run, since the picture says no more than that.
  const label = `${title}: ${stations.filter((s) => s.on).map((s) => s.label).join(', ')}`;
  return (
    <div data-new="after-download" className="@container">
      <Walk arrangement={ROW} stations={stations} label={label} />
      <Walk arrangement={COLUMN} stations={stations} label={label} />
    </div>
  );
}

function Walk({ arrangement, stations, label }: { arrangement: Arrangement; stations: Station[]; label: string }) {
  const { t } = useT();
  const { stage, still } = useStage(stations.map((s) => (s.on ? '1' : '0')).join(''));

  // The last point is the slot the finished file comes to rest in.
  const finish = stations.length;
  const points = Array.from({ length: finish + 1 }, (_, i) => arrangement.at(i));
  const walk = trip(points, (i) => (stations[i]?.on ? WORK : 0));
  const loop = loopOf(walk);
  const [endX, endY] = points[finish];

  return (
    <svg
      ref={stage}
      viewBox={`0 0 ${arrangement.width} ${arrangement.height}`}
      // One image, until a part of it can be pressed.
      role={stations.some((s) => s.way) ? 'group' : 'img'}
      aria-label={label}
      className={`${ART} mx-auto w-full overflow-visible ${arrangement.className}`}
    >
      <Part name="way">
        <path d={walk.motion.path} className="kl-art-track" />
      </Part>

      {stations.map((s, i) => (
        <StationMark key={s.id} station={s} index={i} arrangement={arrangement} walk={walk} loop={loop} still={still} />
      ))}

      {/* Where the finished file comes to rest: the disk, with the seal it earns. */}
      <Part name="disk" layer={3}>
        <Pop x={endX} y={endY}>
          <Kit name="drive" x={0} y={0} width={fitWidth('drive', arrangement.size)} />
        </Pop>
      </Part>
      <Part name="sheet" layer={5}>
        {/* The still frame has the file arrived, which the seal on the disk says. */}
        {!still && (
          <Traveller trip={walk} loop={loop} taking={walk.stops.filter((_, i) => stations[i]?.on)}>
            <Sheet />
          </Traveller>
        )}
      </Part>
      <Part name="seal" layer={6}>
        <Check x={endX} y={endY} size={arrangement.size} at={walk.stops[finish].arrive} loop={loop} still={still} />
      </Part>

      <Caption box={arrangement.caption(finish)} className={arrangement.captionClass} name={t('status.done')} on />
    </svg>
  );
}

/** A station with its name under or beside it. With a way the two are one link. */
function StationMark({
  station: s,
  index,
  arrangement,
  walk,
  loop,
  still,
}: {
  station: Station;
  index: number;
  arrangement: Arrangement;
  walk: Trip;
  loop: Loop;
  still: boolean;
}) {
  const [x, y] = arrangement.at(index);
  const { arrive } = walk.stops[index];
  const tip = useTooltip<SVGGElement>(s.way?.leadsTo ?? null);
  const size = arrangement.size;
  const radius = size / 2 + 3;
  const width = fitWidth(s.thing.name, s.on ? size : size - 6);

  const drawn = (
    <>
      <Part name={s.id} layer={index === 0 ? 1 : 2}>
        <g transform={`translate(${x} ${y})`} data-station={s.id} data-state={s.on ? 'on' : 'off'}>
          {s.way && <circle className="kl-station-ring" r={radius + 4} />}
          <g>
            {s.on && !still && <Hop at={arrive} loop={loop} />}
            {/* A station that is off has its thing set back. */}
            <g opacity={s.on ? undefined : 0.35}>
              <Kit name={s.thing.name} only={s.thing.only} x={0} y={0} width={width} />
            </g>
            {s.on && <Check x={0} y={0} size={size} at={arrive} loop={loop} still={still} />}
          </g>
        </g>
      </Part>
      <Caption box={arrangement.caption(index)} className={arrangement.captionClass} name={s.label} on={s.on} />
    </>
  );
  if (!s.way) return drawn;

  const { go, leadsTo } = s.way;
  return (
    <g
      {...tip.triggerProps}
      role="link"
      aria-label={`${s.label}. ${leadsTo}`}
      // The ring around the station is its focus ring.
      className="kl-station-way glim-focus-drawn"
      onClick={go}
      onKeyDown={(e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        go();
      }}
    >
      {/* Unpainted, so the gap between a station and its name answers the pointer too. */}
      <rect {...arrangement.cell(index)} fill="none" pointerEvents="visibleFill" />
      {drawn}
      {tip.node}
    </g>
  );
}

function Caption({ box, className, name, on }: { box: Box; className: string; name: string; on: boolean }) {
  const { t } = useT();
  return (
    <foreignObject {...box}>
      <div
        className={`flex h-full flex-col text-meta leading-tight ${className} ${on ? 'text-stone-text' : 'text-stone-textMuted'}`}
      >
        <span className="max-w-full break-words">{name}</span>
        {!on && <span>{t('settings.modules.off')}</span>}
      </div>
    </foreignObject>
  );
}

/** Check is the small green seal on a thing's upper right that says its step is done. */
function Check({ x, y, size, at, loop, still }: { x: number; y: number; size: number; at: number; loop: Loop; still: boolean }) {
  const k = size / 46;
  return (
    <g data-lit transform={`translate(${x + 12 * k} ${y - 13 * k}) scale(${k})`} opacity={still ? undefined : 0}>
      {!still && <animate attributeName="opacity" {...litFrom(at, loop)} {...loop.smil} />}
      <Lit tone="ok" shape={{ cx: 0, cy: 0, r: 7.5 }} />
      <path d="M-3.5 .2L-1 2.7L3.6 -2.3" fill="none" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="glim-art-stroke-cut" />
    </g>
  );
}

/** The file on its way: a sheet of paper. */
function Sheet() {
  return <Kit name="sheet" x={0} y={0} width={15} />;
}

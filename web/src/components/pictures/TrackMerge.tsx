import type { ReactNode } from 'react';
import { WIDTH } from './lane';
import { ART, Kit, Part, Pop, fitWidth, type KitName } from './art';
import { HUE, pictureHue, trip, useRoom, useStage } from './scene';
import { Answer, Hop, Traveller, litFrom, loopOf, type Loop } from './station';

// The source stands on the left, each track runs along a line of its own, and
// the lines meet in the file on the right. The picture is laid out at its
// card's width, one unit to the pixel, and never narrower than the lane's.
const SOURCE = 24;
const PICKED = 78;
// From where the lines meet to the file, and from the file to the right edge.
const JOIN = 44;
const EDGE = 32;
// How much further in the file stands when a sidecar stands beside it.
const SIDECAR = 36;
const FIRST = 44;
const PITCH = 60;
// Half the room a track's thing stands in.
const TILE = 15;
// Seconds a track is picked out of the source before it goes on.
const PICK = 0.6;
// The height of a line of words under the file.
const LINE = 16;

export interface MediaTrack {
  id: 'video' | 'audio' | 'subtitle' | 'thumbnail' | 'metadata' | 'chapters';
  name: string;
  /** What is taken of it, in the words of the setting. */
  value: string;
}

// What each track is drawn as: a strip of film, a note, a screen with a
// subtitle, a picture with hills, a tag, and a timeline cut into chapters.
const THING: Record<MediaTrack['id'], KitName> = {
  video: 'film',
  audio: 'note',
  subtitle: 'caption',
  thumbnail: 'picture',
  metadata: 'tag',
  chapters: 'chapters',
};

// The tracks that are files of their own when nothing is merged. Tags and
// chapters still go into the files, and are drawn into the video's.
const OWN_FILE: ReadonlySet<MediaTrack['id']> = new Set(['video', 'audio', 'subtitle', 'thumbnail']);

/**
 * Waits is a thing that stands set back until `at` and comes forward in one
 * step, with a ring and a small hop. In a still frame it stands forward.
 */
function Waits({ x, y, radius, at, loop, still, children }: { x: number; y: number; radius: number; at: number; loop: Loop; still: boolean; children: ReactNode }) {
  return (
    <g transform={`translate(${x} ${y})`}>
      {!still && <Answer radius={radius} at={at} loop={loop} />}
      <g>
        {!still && <Hop at={at} loop={loop} />}
        <g opacity={0.35}>{children}</g>
        <g opacity={still ? undefined : 0}>
          {!still && <animate attributeName="opacity" {...litFrom(at, loop)} {...loop.smil} />}
          {children}
        </g>
      </g>
    </g>
  );
}

/**
 * TrackMerge shows what a video download is put together from with the
 * current settings: the source fans out into the tracks that go into the
 * file, they run together, and one file with its extension and name comes
 * out. `split` says that each chapter becomes a file of its own as well, and
 * `sidecar` is the extension of a file written beside the download. `apart`
 * says that nothing is merged: each track that is a file ends in a file of
 * its own on its line.
 */
export function TrackMerge({
  tracks,
  extension,
  filename,
  label,
  split,
  sidecar,
  apart,
}: {
  tracks: MediaTrack[];
  extension: string;
  /** The output template as it is set. */
  filename: string;
  label: string;
  /** The words for the further files, one per chapter, or none. */
  split?: string;
  sidecar?: string;
  /** The words for the tracks kept apart, each in a file of its own, or none for one merged file. */
  apart?: string;
}) {
  const { box, room } = useRoom<HTMLDivElement>();
  const width = Math.max(WIDTH, room);
  const file = width - EDGE - (sidecar ? SIDECAR : 0);
  const meet = file - JOIN;
  const { stage, still } = useStage([...tracks.map((tr) => tr.id), split, sidecar, apart].join('\n'));
  const lane = (i: number) => FIRST + i * PITCH;
  const middle = lane((tracks.length - 1) / 2);
  const merged = apart === undefined;
  // A file on the last line reaches further down than the lines do.
  const foot = lane(tracks.length - 1) + (merged ? 20 : 28);
  // Where each track ends: the one file, or kept apart, a file of its own or the video's.
  const video = Math.max(0, tracks.findIndex((tr) => tr.id === 'video'));
  const ownFile = (i: number) => !merged && OWN_FILE.has(tracks[i].id);
  const end = (i: number) => (merged ? middle : lane(ownFile(i) ? i : video));
  const main = merged ? middle : lane(video);

  // Every parcel moves at the one speed, so a track on an outer line arrives
  // later, and each walk is padded to the longest so they loop together.
  const route = (i: number, tail = 0) =>
    trip([[SOURCE, middle], [PICKED, lane(i)], [meet, lane(i)], [file, end(i)]], (stop) => (stop === 1 ? PICK : 0), 0.5, tail);
  const whole = Math.max(...tracks.map((_, i) => route(i).dur)) + 1.8;
  const walks = tracks.map((_, i) => route(i, whole - route(i).dur));
  const loop = loopOf(walks[0]);
  const complete = Math.max(...walks.map((w) => w.stops[3].arrive));

  const said = [...tracks.map((tr) => `${tr.name} ${tr.value}`), apart ?? extension, sidecar, filename, split]
    .filter(Boolean)
    .join(', ');
  return (
    <div ref={box} data-new="track-tiles">
      <svg
        ref={stage}
        viewBox={`0 0 ${width} ${foot + 24 + (split ? LINE : 0)}`}
        role="img"
        aria-label={`${label}: ${said}`}
        className={`${ART} block w-full overflow-visible`}
      >
        {tracks.map((tr, i) => (
          <g key={tr.id} data-part={`track-${tr.id}`} data-track={tr.id} className={`glim-art-l${Math.min(2 + i, 5)} ${pictureHue(i + 1).className}`} style={pictureHue(i + 1).style}>
            <path
              d={`M${SOURCE} ${middle}L${PICKED} ${lane(i)}H${meet}L${file} ${end(i)}`}
              fill="none"
              stroke={HUE}
              strokeOpacity=".6"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
            <Waits x={PICKED} y={lane(i)} radius={TILE + 3} at={walks[i].stops[1].arrive} loop={loop} still={still}>
              <Kit name={THING[tr.id]} x={0} y={0} width={fitWidth(THING[tr.id], TILE * 2.2)} />
            </Waits>
            {/* Over the line, which the parcel travels along. */}
            <foreignObject x={PICKED + TILE + 8} y={lane(i) - 42} width={meet - PICKED - TILE - 16} height="34">
              <span className="block truncate text-meta leading-[16px] text-stone-textMuted">{tr.name}</span>
              {/* dir="auto": a list of language codes, or a selector somebody typed. */}
              <span dir="auto" className="block truncate text-[13px] font-medium leading-[18px] text-stone-text">
                {tr.value}
              </span>
            </foreignObject>
          </g>
        ))}

        <Part name="source" layer={1}>
          <Kit name="play" x={SOURCE} y={middle} width={TILE * 2} />
        </Part>

        <Part name="file" layer={6}>
          <g {...pictureHue(0)}>
            <g data-file={merged ? extension : 'video'} transform={`translate(${file} ${main})`}>
              <g className="glim-art-pop">
              <Waits x={0} y={0} radius={26} at={complete} loop={loop} still={still}>
                {/* One more sheet stacked behind for the files the chapters become. */}
                {split && (
                  <g data-split transform="translate(8 -8)">
                    <Kit name="sheet" only={['sheet-body']} x={0} y={0} width={34} />
                  </g>
                )}
                <Kit name={merged ? 'sheet' : THING.video} x={0} y={0} width={merged ? 34 : 40} />
              </Waits>
              </g>
            </g>
            {sidecar && (
              <g transform={`translate(${file + SIDECAR} ${main + 10})`} data-sidecar={sidecar}>
                <Waits x={0} y={0} radius={16} at={complete} loop={loop} still={still}>
                  <Kit name="sheet" only={['sheet-body']} x={0} y={0} width={22} />
                </Waits>
              </g>
            )}
          </g>
        </Part>
        {tracks.map(
          (tr, i) =>
            ownFile(i) &&
            i !== video && (
              <g key={tr.id} data-part={`file-${tr.id}`} data-apart={tr.id} className={`glim-art-l6 ${pictureHue(i + 1).className}`} style={pictureHue(i + 1).style}>
                <Waits x={file} y={lane(i)} radius={22} at={complete} loop={loop} still={still}>
                  <Kit name={THING[tr.id]} x={0} y={0} width={fitWidth(THING[tr.id], 40)} />
                </Waits>
              </g>
            ),
        )}
        <foreignObject x="8" y={foot} width={width - 16} height={18 + (split ? LINE : 0)}>
          <span dir="ltr" className="glim-num flex items-center justify-end gap-1.5 text-meta leading-[18px] text-stone-text">
            {/* The file's kind beside its name, where it reads, rather than small on the sheet. */}
            {merged && (
              <span data-extension className="shrink-0 rounded-[var(--radius-pill)] bg-accent px-1.5 font-bold uppercase leading-[16px] text-accentContrast">
                {extension}
              </span>
            )}
            {sidecar && (
              <span className="shrink-0 rounded-[var(--radius-pill)] bg-stone-surface3 px-1.5 font-bold uppercase leading-[16px]">{sidecar}</span>
            )}
            <span data-filename className="truncate">
              {filename}
            </span>
          </span>
          {split && <span className="block truncate text-end text-meta leading-[16px] text-stone-textMuted">{split}</span>}
        </foreignObject>

        {!still &&
          tracks.map((tr, i) => (
            // It is taken in where it is picked and in the file, and runs past the point where the lines meet.
            <g key={tr.id} data-part={`parcel-${tr.id}`} className={`glim-art-l7 ${pictureHue(i + 1).className}`} style={pictureHue(i + 1).style}>
              <Traveller trip={walks[i]} loop={loop} taking={[walks[i].stops[0], walks[i].stops[1], walks[i].stops[3]]} stays>
                <Kit name={THING[tr.id]} x={0} y={0} width={fitWidth(THING[tr.id], 16)} />
              </Traveller>
            </g>
          ))}
      </svg>
    </div>
  );
}

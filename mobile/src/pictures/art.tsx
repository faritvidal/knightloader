// The kit drawn with react-native-svg, as web/src/components/pictures/art.tsx
// draws it in the browser: each piece from the front, in flat fills of the
// picture palette, each body split on its diagonal into a lit and a shaded
// half. The web's Part layers only order the pictures' arrival, which the app
// does not play, so a piece is drawn without one.
import type { ComponentType, ReactNode } from 'react';
import { Circle, ClipPath, Defs, G, Mask, Path, Rect } from 'react-native-svg';
import { KIT, type KitName, type KitNode } from './kit';
import type { ArtPalette, ArtRole } from './palette';

const TAGS = { circle: Circle, clipPath: ClipPath, defs: Defs, g: G, mask: Mask, path: Path, rect: Rect } as unknown as Record<
  string,
  ComponentType<Record<string, unknown>>
>;

const n = (v: number, places = 2) => +v.toFixed(places);

// A piece drawn whole, or only the named groups of it, such as a shield
// without its check. Defs stay, so the clips of what is left still hold.
function draw(nodes: KitNode[], paint: ArtPalette, id: string, only: readonly string[] | undefined): ReactNode[] {
  return nodes.flatMap(([tag, attrs, children], i) => {
    const { kit, fillRole, strokeRole, ...rest } = attrs;
    if (only && typeof kit === 'string' && !only.includes(kit)) return [];
    const props: Record<string, unknown> = {};
    for (const [name, v] of Object.entries(rest)) props[name] = typeof v === 'string' ? v.replaceAll('__ID__', id) : v;
    if (fillRole) props.fill = paint[fillRole as ArtRole];
    if (strokeRole) props.stroke = paint[strokeRole as ArtRole];
    const Tag = TAGS[tag];
    return [
      <Tag key={i} {...props}>
        {children ? draw(children, paint, id, only) : undefined}
      </Tag>,
    ];
  });
}

/**
 * Kit draws a piece of the kit centred on x, y and `width` wide. `id` prefixes
 * its clip and mask ids, which only have to differ between the pieces of one
 * picture, since each Svg keeps its own.
 */
export function Kit({
  name,
  x,
  y,
  width,
  only,
  paint,
  id,
}: {
  name: KitName;
  x: number;
  y: number;
  width: number;
  only?: readonly string[];
  paint: ArtPalette;
  id: string;
}) {
  const { box, nodes } = KIT[name];
  const scale = width / box[2];
  const height = box[3] * scale;
  return (
    <G transform={`translate(${n(x - width / 2)} ${n(y - height / 2)}) scale(${n(scale, 4)}) translate(${-box[0]} ${-box[1]})`}>
      {draw(nodes, paint, id, only)}
    </G>
  );
}

/** LitCircle draws a circle as the kit draws a body: its upper left half in the
 *  tone and the rest in the tone's shade. */
export function LitCircle({ cx, cy, r, tone, paint }: { cx: number; cy: number; r: number; tone: 'accent' | 'ok' | 'stone'; paint: ArtPalette }) {
  const k = r / Math.SQRT2;
  return (
    <>
      <Circle cx={cx} cy={cy} r={r} fill={paint[`${tone}-shade`]} />
      <Path d={`M${n(cx - k)} ${n(cy + k)}A${r} ${r} 0 0 1 ${n(cx + k)} ${n(cy - k)}Z`} fill={paint[tone]} />
    </>
  );
}

/** LitPath draws any outline as LitCircle draws a circle: in the tone's shade,
 *  and lit above the diagonal of its box from the top right to the bottom left. */
export function LitPath({
  d,
  box,
  tone,
  paint,
  id,
}: {
  d: string;
  box: [x: number, y: number, width: number, height: number];
  tone: 'accent' | 'ok';
  paint: ArtPalette;
  id: string;
}) {
  const [x, y, w, h] = box;
  return (
    <>
      <Defs>
        <ClipPath id={id}>
          <Path d={d} />
        </ClipPath>
      </Defs>
      <Path d={d} fill={paint[`${tone}-shade`]} />
      <Path d={`M${x} ${y}H${x + w}L${x} ${y + h}Z`} clipPath={`url(#${id})`} fill={paint[tone]} />
    </>
  );
}

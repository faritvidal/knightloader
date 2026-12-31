import { ART, Glint, Kit, Lit, Part, Pop } from './art';
import { arcs, DRAWINGS, SIGNS, type WindowKind } from './windowDrawings';

/** WindowPicture is the picture of one kind of window. */
export function WindowPicture({ kind }: { kind: WindowKind }) {
  const { pieces, mark, turn, sparks } = DRAWINGS[kind];
  return (
    <svg viewBox="0 0 120 96" className={ART} aria-hidden="true" data-window={kind}>
      {pieces.map((p, i) => (
        <Part key={i} name={`${p.name}-${i}`} layer={1 + i}>
          <g transform={p.lean ? `rotate(${p.lean} ${p.x} ${p.y})` : undefined}>
            <Kit name={p.name} only={p.only} x={p.x} y={p.y} width={p.width} />
          </g>
        </Part>
      ))}
      {turn && (
        <Part name="turn" layer={3}>
          <Pop x={turn[0]} y={turn[1]} motion="glim-art-turn">
            {arcs(turn[2]).map((d, i) => (
              <path key={d} d={d} className={i ? 'glim-art-fill-accent-shade' : 'glim-art-fill-accent'} />
            ))}
          </Pop>
        </Part>
      )}
      {mark && (
        <Part name="mark" layer={4}>
          <Pop x={mark.x} y={mark.y}>
            <Lit tone={mark.tone} shape={{ cx: 0, cy: 0, r: mark.r }} />
            {mark.sign === 'square' ? (
              <rect x={-mark.r * 0.32} y={-mark.r * 0.32} width={mark.r * 0.64} height={mark.r * 0.64} rx={mark.r * 0.1} className="glim-art-fill-cut" />
            ) : (
              <path
                d={SIGNS[mark.sign]}
                transform={`scale(${mark.r})`}
                fill="none"
                strokeWidth={0.22}
                strokeLinecap="round"
                strokeLinejoin="round"
                className="glim-art-stroke-cut"
              />
            )}
          </Pop>
        </Part>
      )}
      {sparks && (
        <Part name="sparks" layer={5}>
          {sparks.map(([x, y, size], i) => (
            <Glint key={i} x={x} y={y} size={size} beat={i} />
          ))}
        </Part>
      )}
    </svg>
  );
}

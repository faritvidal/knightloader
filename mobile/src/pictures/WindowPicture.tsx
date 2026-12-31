import { useMemo } from 'react';
import { View } from 'react-native';
import Svg, { G, Path, Rect } from 'react-native-svg';
import { useAppearance } from '../theme/AppearanceContext';
import { Kit, LitCircle } from './art';
import { artPalette } from './palette';
import { arcs, DRAWINGS, SIGNS, type WindowKind } from './windowDrawings';

const WIDTH = 136;
const HEIGHT = 109;

const SPARK = 'M0 -1Q.1 -.1 1 0Q.1 .1 0 1Q-.1 .1 -1 0Q-.1 -.1 0 -1Z';

/** WindowPicture is the picture over a sheet's question, as the web draws it. */
export function WindowPicture({ kind }: { kind: WindowKind }) {
  const { c, accent, accentInk, dark, oled } = useAppearance();
  const look = dark ? (oled ? 'oled' : 'dark') : 'light';
  const paint = useMemo(() => artPalette(c, accent, accentInk, look), [c, accent, accentInk, look]);
  const { pieces, mark, turn, sparks } = DRAWINGS[kind];
  return (
    <View accessible={false} importantForAccessibility="no-hide-descendants">
      <Svg width={WIDTH} height={HEIGHT} viewBox="0 0 120 96">
        {pieces.map(({ lean = 0, ...p }, i) => (
          <G key={i} transform={`rotate(${lean} ${p.x} ${p.y})`}>
            <Kit {...p} paint={paint} id={`w${i}`} />
          </G>
        ))}
        {turn && (
          <G transform={`translate(${turn[0]} ${turn[1]})`}>
            {arcs(turn[2]).map((d, i) => (
              <Path key={d} d={d} fill={paint[i ? 'accent-shade' : 'accent']} />
            ))}
          </G>
        )}
        {mark && (
          <G transform={`translate(${mark.x} ${mark.y})`}>
            <LitCircle cx={0} cy={0} r={mark.r} tone={mark.tone} paint={paint} />
            {mark.sign === 'square' ? (
              <Rect x={-mark.r * 0.32} y={-mark.r * 0.32} width={mark.r * 0.64} height={mark.r * 0.64} rx={mark.r * 0.1} fill={paint.cut} />
            ) : (
              <Path
                d={SIGNS[mark.sign]}
                transform={`scale(${mark.r})`}
                fill="none"
                stroke={paint.cut}
                strokeWidth={0.22}
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            )}
          </G>
        )}
        {sparks?.map(([x, y, size]) => (
          <Path key={`${x} ${y}`} d={SPARK} transform={`translate(${x} ${y}) scale(${size / 2})`} fill={paint.accent} />
        ))}
      </Svg>
    </View>
  );
}

// The steps the logo generators take every logo through, around
// src/lib/logoTile.ts: draw it at SIZE pixels, lift it off its plate and fit
// what is left to the size again, and read the colours and the mask its lit
// tile shows. Needs Node 22.18 or later, which runs the TypeScript module as it is.
import { createHash } from 'node:crypto';
import { logoTileOf, rgbOf, withoutPlate } from '../src/lib/logoTile.ts';

export const SIZE = 64;

const FIT = { fit: 'contain', background: { r: 0, g: 0, b: 0, alpha: 0 } };

// An SVG drawn at its own size is upscaled from a few pixels otherwise. A
// wordmark is as high as a symbol and up to four times as wide, and no wider
// than its letters, as the button sets it against its start.
async function draw(sharp, input, wordmark = false) {
  const meta = await sharp(input).metadata();
  const density = meta.format === 'svg' ? Math.max(72, (72 * SIZE * 2) / Math.min(meta.width, meta.height)) : undefined;
  const width = wordmark ? Math.min(SIZE * 4, Math.round((SIZE * meta.width) / meta.height)) : SIZE;
  return pixels(sharp(input, { density }).resize(width, SIZE, FIT));
}

async function pixels(image) {
  const { data, info } = await image.ensureAlpha().raw().toBuffer({ resolveWithObject: true });
  return { width: info.width, height: info.height, data: new Uint8ClampedArray(data) };
}

const fromPixels = (sharp, px) => sharp(Buffer.from(px.data), { raw: { width: px.width, height: px.height, channels: 4 } });

/** encode writes pixels as the small palette PNG the page loads. */
export const encode = (sharp, px) =>
  fromPixels(sharp, px).png({ palette: true, quality: 90, effort: 10, compressionLevel: 9 }).toBuffer();

/**
 * prepare reads a logo file or buffer into the PNG to ship, the mask for its
 * lit tile where it needs one of its own, and its entry for the generated
 * list. `disc` lets a round plate go as well as a square one, and `lift`
 * false keeps a plate that belongs to the mark. `image` tells two files that
 * draw the same picture.
 */
export async function prepare(sharp, input, { disc = false, lift = true, wordmark = false } = {}) {
  const drawn = await draw(sharp, input, wordmark);
  const lifted = lift ? withoutPlate(drawn, disc) : null;
  const plain = lifted
    ? await pixels(sharp(await fromPixels(sharp, lifted).png().toBuffer()).trim({ threshold: 0 }).resize(SIZE, SIZE, FIT))
    : drawn;
  const { info, lit } = logoTileOf(drawn, plain);
  return {
    png: await encode(sharp, plain),
    lit: lit && (await encode(sharp, lit)),
    info,
    lifted: Boolean(lifted),
    image: createHash('sha256').update(drawn.data).digest('hex'),
  };
}

/**
 * litMask reads a hand-drawn picture of a lit tile, its parts cut out in the
 * tile's own colour, into the mask the page shows in the ink.
 */
export async function litMask(sharp, input, tile, ink, wordmark = false) {
  const px = await draw(sharp, input, wordmark);
  const [t, k] = [rgbOf(tile), rgbOf(ink)];
  const span = Math.hypot(k[0] - t[0], k[1] - t[1], k[2] - t[2]);
  for (let i = 0; i < px.data.length; i += 4) {
    const away = Math.hypot(px.data[i] - t[0], px.data[i + 1] - t[1], px.data[i + 2] - t[2]);
    px.data[i + 3] = Math.round(px.data[i + 3] * Math.min(1, away / span));
    px.data.set(k, i);
  }
  return encode(sharp, px);
}

// The side of the square a symbol's outline covers, the height of a
// wordmark's letters, and the share of its outline a symbol inks on average.
const SYMBOL_SIDE = 50;
const WORDMARK_HEIGHT = 42;
const MEAN_COVER = 0.45;

/**
 * balance scales a finished logo and its lit mask alike, so that every logo
 * looks about as large as the next on its tile: a mark drawn with a margin
 * looks small beside a favicon that runs to the edge, and a solid square large
 * beside a line drawing. Wordmarks share the height of their letters instead.
 * It returns null for a logo that is balanced already.
 */
export async function balance(sharp, png, lit, wordmark = false) {
  const layers = [await pixels(sharp(png))];
  if (lit) layers.push(await pixels(sharp(lit)));
  const { width, height } = layers[0];
  let [x0, y0, x1, y1, ink] = [width, height, -1, -1, 0];
  for (const px of layers) {
    for (let y = 0; y < height; y++) {
      for (let x = 0; x < width; x++) {
        const a = px.data[(y * width + x) * 4 + 3];
        if (px === layers[0]) ink += a / 255;
        if (a < 24) continue;
        [x0, y0, x1, y1] = [Math.min(x0, x), Math.min(y0, y), Math.max(x1, x), Math.max(y1, y)];
      }
    }
  }
  if (x1 < 0) return null;
  const [w, h] = [x1 - x0 + 1, y1 - y0 + 1];
  const side = SYMBOL_SIDE * (MEAN_COVER / Math.max(0.05, ink / (w * h))) ** 0.15;
  const scale = wordmark ? Math.min(WORDMARK_HEIGHT / h, (SIZE * 4) / w) : Math.min(side / Math.sqrt(w * h), SIZE / w, SIZE / h);
  const [cw, ch] = [Math.max(1, Math.round(w * scale)), Math.max(1, Math.round(h * scale))];
  const canvas = wordmark ? cw : SIZE;
  const [left, top] = [Math.floor((canvas - cw) / 2), Math.floor((SIZE - ch) / 2)];
  if (Math.abs(scale - 1) < 0.04 && width === canvas && Math.abs(x0 - left) <= 1 && Math.abs(y0 - top) <= 1) return null;
  const fit = async (px) => {
    const part = fromPixels(sharp, px).extract({ left: x0, top: y0, width: w, height: h });
    const sized = await pixels(sharp(await part.png().toBuffer()).resize(cw, ch, { fit: 'fill', kernel: 'lanczos3' }));
    const placed = sharp({ create: { width: canvas, height: SIZE, channels: 4, background: { r: 0, g: 0, b: 0, alpha: 0 } } })
      .composite([{ input: Buffer.from(sized.data), raw: { width: cw, height: ch, channels: 4 }, left, top }]);
    return encode(sharp, await pixels(sharp(await placed.png().toBuffer())));
  };
  return { png: await fit(layers[0]), lit: lit ? await fit(layers[1]) : null };
}

/** entry writes a logo's LogoTile as an object literal for a generated list. */
export function entry(info) {
  const fields = [`tile: '${info.tile}'`, `ink: '${info.ink}'`];
  if (info.rest) fields.push(`rest: '${info.rest}'`);
  if (info.lit) fields.push('lit: true');
  if (info.wordmark) fields.push('wordmark: true');
  if (info.overCatalog) fields.push('overCatalog: true');
  return `{ ${fields.join(', ')} }`;
}

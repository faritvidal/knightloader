// The steps the logo generators take every logo through, around
// src/lib/logoTile.ts: draw it at SIZE pixels, lift it off its plate and fit
// what is left to the size again, and read the colours and the mask its lit
// tile shows. Needs Node 22.18 or later, which runs the TypeScript module as it is.
import { createHash } from 'node:crypto';
import { logoTileOf, rgbOf, withoutPlate } from '../src/lib/logoTile.ts';

export const SIZE = 64;

const FIT = { fit: 'contain', background: { r: 0, g: 0, b: 0, alpha: 0 } };

// An SVG drawn at its own size is upscaled from a few pixels otherwise. A
// wordmark is as high as a symbol and up to four times as wide.
async function draw(sharp, input, wordmark = false) {
  const meta = await sharp(input).metadata();
  const density = meta.format === 'svg' ? Math.max(72, (72 * SIZE * 2) / Math.min(meta.width, meta.height)) : undefined;
  return pixels(sharp(input, { density }).resize(wordmark ? SIZE * 4 : SIZE, SIZE, FIT));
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

/** entry writes a logo's LogoTile as an object literal for a generated list. */
export function entry(info) {
  const fields = [`tile: '${info.tile}'`, `ink: '${info.ink}'`];
  if (info.rest) fields.push(`rest: '${info.rest}'`);
  if (info.lit) fields.push('lit: true');
  if (info.wordmark) fields.push('wordmark: true');
  if (info.overCatalog) fields.push('overCatalog: true');
  return `{ ${fields.join(', ')} }`;
}

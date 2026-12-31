// @vitest-environment jsdom
import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';

import { WindowPicture } from './windowArt';
import { WINDOW_KINDS } from './windowDrawings';

it.each(WINDOW_KINDS)('draws every piece of the picture for %s', (kind) => {
  const host = document.createElement('div');
  host.innerHTML = renderToStaticMarkup(<WindowPicture kind={kind} />);
  const pieces = [...host.querySelectorAll('[data-part]')];
  expect(pieces.length).toBeGreaterThan(0);
  for (const piece of pieces) expect(piece.querySelector('path, rect, circle, ellipse')).not.toBeNull();
});

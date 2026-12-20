// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { ListNarrowing } from './ListNarrowing';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

function draw(selection?: string) {
  act(() =>
    root.render(
      <I18nProvider>
        <ListNarrowing
          shown={3}
          total={3}
          narrowed={false}
          onClear={() => undefined}
          selection={selection ? <span>{selection}</span> : undefined}
          views={<span>views</span>}
        />
      </I18nProvider>,
    ),
  );
  return host.querySelector('[data-line="narrowing"]');
}

it('keeps the line for the selection while nothing is picked', () => {
  const empty = draw();
  expect(empty).not.toBeNull();
  const picked = draw('1 ausgewählt');
  expect(picked).toBe(host.querySelector('[data-line="narrowing"]'));
  expect(picked!.className).toBe(empty!.className);
});

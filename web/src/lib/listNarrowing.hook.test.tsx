// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';

import type { QuickFilterId } from '../components/ListToolbar';
import { useListNarrowing, type ListNarrowing } from './listNarrowing';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const allowed: QuickFilterId[] = ['running', 'finished', 'disabled'];

it('uncovers a row hidden by both a filter and the search in one go', () => {
  vi.stubGlobal('fetch', () => new Promise(() => {}));
  let n!: ListNarrowing;
  function Probe() {
    n = useListNarrowing('downloads', allowed);
    return null;
  }
  const root = createRoot(document.createElement('div'));
  act(() => root.render(<Probe />));
  act(() => n.toggleFilter('running'));
  act(() => n.setSearch({ text: 'foo', category: 'name' }));

  act(() => n.uncover({ filters: true, search: true }));
  expect(n.narrowing.filters).toEqual([]);
  expect(n.narrowing.search).toEqual({ text: '', category: 'name' });
  act(() => root.unmount());
  vi.unstubAllGlobals();
});

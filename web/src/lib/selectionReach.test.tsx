// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it } from 'vitest';

import type { Task } from './api';
import { NO_FOLDS, useDrawnRows, type Folded } from './selectionReach';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const groups: [string, Task[]][] = [
  ['Films', [{ id: 'a' } as Task, { id: 'b' } as Task]],
  ['Music', [{ id: 'c' } as Task]],
];

function rows(folds: Folded): string[] {
  let out: ReadonlySet<string> = new Set();
  function Probe() {
    out = useDrawnRows(groups, folds);
    return null;
  }
  const root = createRoot(document.createElement('div'));
  act(() => root.render(<Probe />));
  act(() => root.unmount());
  return [...out];
}

it('leaves out the links of a folded package', () => {
  expect(rows(new Set(['Films']))).toEqual(['c']);
});

it('counts the links of every package when folds do not matter', () => {
  expect(rows(NO_FOLDS)).toEqual(['a', 'b', 'c']);
});

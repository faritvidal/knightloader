import { describe, expect, it } from 'vitest';

import { effectiveShortcut, findConflict } from './overrides';
import { formatShortcut, keyToken, matchesShortcut } from './shortcuts';
import type { Command } from './types';

const press = (key: string, altKey = false) => ({ key, altKey, ctrlKey: false, metaKey: false, shiftKey: false }) as KeyboardEvent;

describe('arrow keys in shortcuts', () => {
  it('fires alt+up and alt+down on the arrow keys', () => {
    expect(matchesShortcut(press('ArrowUp', true), 'alt+up')).toBe(true);
    expect(matchesShortcut(press('ArrowDown', true), 'alt+down')).toBe(true);
    expect(matchesShortcut(press('ArrowUp', true), 'alt+down')).toBe(false);
  });

  it('records an arrow key under the name the defaults use', () => {
    expect(keyToken('ArrowLeft')).toBe('left');
    expect(keyToken(' ')).toBe('space');
    expect(keyToken('K')).toBe('k');
  });

  it('reads a binding stored with the browser key name like the default', () => {
    expect(formatShortcut('alt+arrowup')).toBe(formatShortcut('alt+up'));
    expect(matchesShortcut(press('ArrowUp', true), 'alt+arrowup')).toBe(true);
    const moveUp = { id: 'downloads.moveUp', defaultShortcut: 'alt+up' } as Command;
    const other = { id: 'other' } as Command;
    expect(effectiveShortcut(other, { other: 'alt+arrowup' })).toBe('alt+up');
    expect(findConflict([moveUp, other], {}, 'alt+up', 'other')).toBe(moveUp);
  });
});

// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest';

import { clearSearchFocus, searchFocusAskedAt } from '../../pages/settings/jump';
import { settingsCommands } from './settings';
import type { CommandContext } from './types';

const searchFrom = (path: string) => {
  window.history.replaceState(null, '', path);
  const navigate = vi.fn();
  settingsCommands.find((c) => c.id === 'settings.search')?.run({ navigate } as unknown as CommandContext);
  return navigate;
};

afterEach(() => {
  clearSearchFocus();
  window.history.replaceState(null, '', '/');
});

it('goes to the settings to search them', () => {
  expect(searchFrom('/downloads')).toHaveBeenCalledWith('/settings');
  expect(searchFocusAskedAt()).toBeGreaterThan(0);
});

it('searches from the settings page that is open without leaving it', () => {
  expect(searchFrom('/settings/network')).not.toHaveBeenCalled();
  expect(searchFocusAskedAt()).toBeGreaterThan(0);
});

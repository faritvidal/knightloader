// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { setCommandPaletteOpen } from '../lib/commandPaletteOpen';
import type { Command } from '../lib/commands/types';
import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { CommandPalette } from './CommandPalette';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const command = {
  id: 'test.field',
  labelKey: 'settings.search.command',
  icon: () => null,
  group: 'commands.group.settings',
  surfaces: ['global'],
  enabled: () => true,
  visible: () => true,
  run: () => document.getElementById('field')?.focus(),
} as unknown as Command;

vi.mock('../lib/commands/types', async (original) => ({
  ...(await original<typeof import('../lib/commands/types')>()),
  useCommandContext: () => ({}),
  useCommands: () => [command],
}));

let root: Root;
let host: HTMLDivElement;

beforeEach(async () => {
  Element.prototype.scrollIntoView = () => {};
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <button id="opener" />
            <input id="field" />
            <CommandPalette />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  document.getElementById('opener')?.focus();
  await act(async () => {
    setCommandPaletteOpen(true);
    await new Promise((done) => requestAnimationFrame(done));
  });
});

afterEach(() => {
  act(() => setCommandPaletteOpen(false));
  act(() => root.unmount());
  host.remove();
});

const press = (key: string) =>
  act(async () => {
    document.querySelector('[role="dialog"] input')?.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
  });

it('leaves the focus where the command put it', async () => {
  await press('Enter');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(document.activeElement?.id).toBe('field');
});

it('gives the focus back to where it was when it closes without a command', async () => {
  await press('Escape');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(document.activeElement?.id).toBe('opener');
});

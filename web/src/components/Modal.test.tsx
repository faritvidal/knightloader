// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import type { Brand } from './BrandPicker';
import { Modal } from './ui';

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

// A list row opens its failure advice in place, inside a cell that truncates
// and a row that cannot be selected, and a window takes neither from it.
it('wraps and lets its text be selected when opened inside a truncated row', async () => {
  await act(async () => {
    root.render(
      <I18nProvider>
        <div className="select-none">
          <div className="truncate">
            <Modal title="Why this failed" onClose={() => {}}>
              <p>A sentence long enough to need a second line.</p>
            </Modal>
          </div>
        </div>
      </I18nProvider>,
    );
  });
  const backdrop = document.querySelector('[role=dialog]')!.parentElement!;
  expect(backdrop.classList).toContain('whitespace-normal');
  expect(backdrop.classList).toContain('select-text');
});

it('closes on a press beside it, unless it holds a form that would lose what was typed', async () => {
  let closed = 0;
  const draw = (closeOnBackdrop?: boolean) =>
    act(async () => {
      root.render(
        <I18nProvider>
          <Modal title="Add an account" closeOnBackdrop={closeOnBackdrop} onClose={() => closed++}>
            <input />
          </Modal>
        </I18nProvider>,
      );
    });
  const press = () =>
    act(() => {
      const backdrop = document.querySelector('[role=dialog]')!.parentElement!;
      backdrop.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    });
  await draw();
  press();
  expect(closed).toBe(1);
  await draw(false);
  press();
  expect(closed).toBe(1);
});

it('keeps the option to stop asking in the row of the buttons', async () => {
  await act(async () => {
    root.render(
      <I18nProvider>
        <Modal title="Remove this download?" mute="remove" onClose={() => {}} footer={<button type="button">Remove</button>} />
      </I18nProvider>,
    );
  });
  const box = document.querySelector('[role=dialog] [role=checkbox], [role=dialog] input[type=checkbox]')!;
  const row = box.closest('.glim-modal-foot')!;
  expect(row.textContent).toMatch(/Do not ask again.*Remove$/i);
});

it('leads with the logo of the service it is about, lit in that brand\'s colours', async () => {
  const draw = (logo: Brand) =>
    act(async () => {
      root.render(
        <I18nProvider>
          <Modal title="Add an account" logo={logo} onClose={() => {}} />
        </I18nProvider>,
      );
    });
  const tile = () => document.querySelector<HTMLElement>('.kl-window-stage .kl-window-logo')!;

  await draw({ id: 'a', name: 'Alpha', mark: <svg data-mark="alpha" />, paint: { tile: '#123456', ink: '#ffffff' } });
  expect(tile().querySelector('[data-mark="alpha"]')).not.toBeNull();
  expect(tile().style.getPropertyValue('--tile')).toBe('#123456');
  expect(tile().className).not.toContain('kl-window-logo--wordmark');

  await draw({ id: 'b', name: 'Beta', mark: <svg data-mark="beta" />, wordmark: true, tile: 'glim-tile-house' });
  expect(tile().className).toContain('kl-window-logo--wordmark');
  expect(tile().className).toContain('glim-tile-house');
});

it('leaves the name to the logo where the logo spells it out', async () => {
  await act(async () => {
    root.render(
      <I18nProvider>
        <Modal
          title="Beta"
          logo={{ id: 'b', name: 'Beta', mark: <svg />, wordmark: true, tile: 'glim-tile-house' }}
          titleInLogo
          hint="What it is for"
          sub="One line"
          onClose={() => {}}
        />
      </I18nProvider>,
    );
  });
  const dialog = document.querySelector('[role="dialog"]')!;
  const named = document.getElementById(dialog.getAttribute('aria-labelledby')!)!;
  expect(named.textContent).toBe('Beta');
  expect(named.closest('h2')!.className).toContain('kl-window-head--in-logo');
  expect(document.querySelector('.kl-window-sub')!.textContent).toContain('One line');
  expect(document.querySelector('.kl-window-sub .kl-window-sub-hint')).not.toBeNull();
});

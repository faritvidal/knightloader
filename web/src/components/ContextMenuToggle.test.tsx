// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { ContextMenu, anchorBelow, useContextMenu } from './ContextMenu';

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

function Opener({ name }: { name: string }) {
  const menu = useContextMenu();
  return (
    <>
      <button type="button" aria-haspopup="menu" onClick={(e) => menu.openAt(anchorBelow(e.currentTarget), e.currentTarget)}>
        {name}
      </button>
      {menu.anchor && (
        <ContextMenu
          anchor={menu.anchor}
          label={`${name} menu`}
          onClose={menu.close}
          groups={[{ id: 'g', items: [{ id: 'x', label: `${name} entry`, onSelect: () => {} }] }]}
        />
      )}
    </>
  );
}

function press(el: HTMLElement) {
  act(() => {
    el.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }));
    el.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, button: 0 }));
    el.click();
  });
}

const menus = () => Array.from(document.querySelectorAll('[role="menu"]'), (m) => m.getAttribute('aria-label'));

describe('a menu opened from a button', () => {
  it('closes on a second press of that button', () => {
    act(() => root.render(<Opener name="More" />));
    const more = host.querySelector('button')!;
    press(more);
    expect(menus()).toEqual(['More menu']);
    press(more);
    expect(menus()).toEqual([]);
    press(more);
    expect(menus()).toEqual(['More menu']);
  });

  it('gives way to another button that opens its own menu', () => {
    act(() =>
      root.render(
        <>
          <Opener name="One" />
          <Opener name="Two" />
        </>,
      ),
    );
    const [one, two] = host.querySelectorAll('button');
    press(one);
    press(two);
    expect(menus()).toEqual(['Two menu']);
  });

  it('lights its entries in the accent under the pointer', () => {
    act(() => root.render(<Opener name="More" />));
    press(host.querySelector('button')!);
    const entry = document.querySelector('[role="menuitem"]')!;
    expect(entry.className).toMatch(/\bhover:bg-accentRaised\b/);
    expect(entry.className).toMatch(/\bhover:text-accentContrast\b/);
    expect(entry.className).not.toMatch(/\bhover:bg-hover\b/);
  });
});

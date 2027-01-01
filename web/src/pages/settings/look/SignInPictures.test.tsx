// @vitest-environment jsdom
import { act, useState } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { SIGN_IN_SCENES, SIGN_IN_SCENE_TEXT, type SignInScene } from '@glimstone/core';

import { SignInPictures } from './SignInPictures';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
const picked = vi.fn();

function Picker({ start }: { start: SignInScene }) {
  const [scene, setScene] = useState(start);
  return (
    <SignInPictures
      value={scene}
      text={SIGN_IN_SCENE_TEXT}
      onChange={(next) => {
        picked(next);
        setScene(next);
      }}
    />
  );
}

beforeEach(() => {
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  // jsdom has no popovers.
  Object.assign(HTMLElement.prototype, { showPopover() {}, hidePopover() {} });
  picked.mockClear();
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  document.documentElement.dir = '';
  vi.unstubAllGlobals();
});

const first = SIGN_IN_SCENES[0];
const second = SIGN_IN_SCENES[1];
const last = SIGN_IN_SCENES[SIGN_IN_SCENES.length - 1];
const field = () => host.querySelector<HTMLButtonElement>('button[aria-haspopup="dialog"]')!;
const show = (start: SignInScene) => {
  act(() => root.render(<Picker start={start} />));
  act(() => field().click());
};
const button = (name: string) => host.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`)!;
const shown = () => host.querySelector('canvas[data-shown]')!.getAttribute('data-scene');

it('shows the picture only while the field is open', () => {
  act(() => root.render(<Picker start={first} />));
  expect(field().getAttribute('aria-label')).toBe(`${SIGN_IN_SCENE_TEXT.label}: ${SIGN_IN_SCENE_TEXT[first]}`);
  expect(host.querySelector('canvas')).toBeNull();
  act(() => field().click());
  expect(field().getAttribute('aria-expanded')).toBe('true');
  expect(shown()).toBe(first);
});

it('stays open while somebody steps through, and closes on a second press of the field', () => {
  show(first);
  act(() => button(SIGN_IN_SCENE_TEXT[second]).click());
  expect(shown()).toBe(second);
  act(() => {
    field().dispatchEvent(new Event('pointerdown', { bubbles: true }));
    host.querySelector('[popover]')!.dispatchEvent(Object.assign(new Event('toggle'), { newState: 'closed' }));
  });
  act(() => field().click());
  expect(host.querySelector('canvas')).toBeNull();
});

it('steps on to the next picture and picks it', () => {
  show(first);
  act(() => button(SIGN_IN_SCENE_TEXT[second]).click());
  expect(picked).toHaveBeenCalledExactlyOnceWith(second);
  expect(shown()).toBe(second);
  expect(host.querySelector('[aria-live]')!.textContent).toBe(SIGN_IN_SCENE_TEXT[second]);
});

it('goes round from the first picture to the last and back', () => {
  show(first);
  act(() => button(SIGN_IN_SCENE_TEXT[last]).click());
  expect(shown()).toBe(last);
  act(() => button(SIGN_IN_SCENE_TEXT[first]).click());
  expect(shown()).toBe(first);
});

it('answers the arrow keys', () => {
  show(first);
  const key = (name: string) => act(() => button(SIGN_IN_SCENE_TEXT[last]).dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true })));
  key('ArrowRight');
  expect(picked).toHaveBeenLastCalledWith(second);
});

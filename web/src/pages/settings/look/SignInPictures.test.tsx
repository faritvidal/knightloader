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
const show = (start: SignInScene) => act(() => root.render(<Picker start={start} />));
const button = (name: string) => host.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`)!;
const shown = () => host.querySelector('canvas[data-shown]')!.getAttribute('data-scene');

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

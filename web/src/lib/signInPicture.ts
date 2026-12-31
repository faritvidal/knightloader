// The picture the sign-in page stands in (GlimStone, "The sign-in screens").
// The choice is kept in this browser, because the page has no account to ask
// yet.

import { signInScene, type SignInMark, type SignInScene } from '@glimstone/core';
import logo from '../assets/logo.svg?raw';

const KEY = 'kl-signin-scene';

// The shield is the lowest sheet of the paper cut. The sword's groups come
// blade first, and the hilt lies on top of it.
let part = 0;

export const SIGN_IN_MARK: SignInMark = {
  svg: logo.replace(/^ {6}<g>/gm, () => `<g data-sheet="${part++ ? 2 : 1}">`),
  // The middle of the shield. The sword's hilt sticks out above it.
  middle: [349.6, 523],
  colours: ['#382112', '#5d381d', '#7c4d33', '#ba8331', '#e6bc59'],
};

export function storedScene(): SignInScene {
  return signInScene(localStorage.getItem(KEY));
}

export function storeScene(scene: SignInScene): void {
  localStorage.setItem(KEY, scene);
}

/** signInPicture is what every page drawn as the sign-in page hands its card. */
export function signInPicture(): { mark: SignInMark; scene: SignInScene } {
  return { mark: SIGN_IN_MARK, scene: storedScene() };
}

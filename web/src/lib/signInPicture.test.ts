// @vitest-environment jsdom
import { beforeEach, describe, expect, it } from 'vitest';
import { SIGN_IN_MARK, signInPicture, storeScene } from './signInPicture';

beforeEach(() => localStorage.clear());

describe('the picture on the sign-in page', () => {
  it('is the particles until somebody picks another', () => {
    expect(signInPicture().scene).toBe('grains');
  });

  it('is the one picked in this browser', () => {
    storeScene('plain');
    expect(signInPicture().scene).toBe('plain');
  });

  it('falls back to the particles on a name it does not know', () => {
    localStorage.setItem('kl-signin-scene', 'marble');
    expect(signInPicture().scene).toBe('grains');
  });

  it('lays the shield, the blade and the hilt on sheets of their own', () => {
    const root = new DOMParser().parseFromString(SIGN_IN_MARK.svg, 'image/svg+xml');
    const sheets = [...root.querySelectorAll('#kl-sword > g')].map((g) => g.getAttribute('data-sheet'));
    expect(sheets).toEqual(['1', '2', '2', '2', '2', '2']);
    expect(root.querySelector('#kl-shield [data-sheet], #kl-shield[data-sheet]')).toBeNull();
  });
});

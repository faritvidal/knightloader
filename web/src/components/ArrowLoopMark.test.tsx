import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { ArrowLoopMark } from './ArrowLoopMark';

const markup = renderToStaticMarkup(<ArrowLoopMark />);
const count = (tag: string) => markup.split(`<${tag} `).length - 1;

describe('the ArrowLoop mark', () => {
  it('draws every shape of the logo, the rings and arrow as well as the fletching at both ends', () => {
    expect(count('path')).toBe(12);
    expect(count('polygon')).toBe(16);
  });

  it('keeps the dark grey only the fletching carries', () => {
    expect(markup).toContain('#4d5054');
  });
});

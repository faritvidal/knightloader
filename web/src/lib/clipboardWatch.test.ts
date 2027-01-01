import { describe, expect, it } from 'vitest';

import { clipboardLinks, linkNames } from './clipboardWatch';
import cases from './clipboardWatch.cases.json';

// desktop/clipwatch_test.go runs the same cases against the desktop app's
// watch, so both send the same links for the same copied text.
describe('clipboardLinks', () => {
  for (const c of cases) {
    it(c.name, () => {
      expect(clipboardLinks(c.text)).toEqual(c.links);
    });
  }
});

describe('linkNames', () => {
  it('names each host once and a magnet by the name it carries', () => {
    const links = ['http://192.168.1.1/a', 'http://192.168.1.1/b', 'magnet:?xt=urn:btih:abc&dn=Some+film', 'magnet:?xt=urn:btih:def'];
    expect(linkNames(links)).toBe('192.168.1.1, Magnet: Some film, Magnet');
  });

  it('counts the names it leaves out', () => {
    expect(linkNames(['http://a/', 'http://b/', 'http://c/', 'http://d/', 'http://e/'])).toBe('a, b, c +2');
  });
});

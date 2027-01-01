import { expect, it } from 'vitest';

import { shellWord } from './FolderCheck';

it('quotes a folder a shell would read as more than a name', () => {
  expect(shellWord('/data/downloads/tv-sonarr')).toBe('/data/downloads/tv-sonarr');
  expect(shellWord('/data/My Films')).toBe("'/data/My Films'");
  expect(shellWord("/data/$(id);it's")).toBe(`'/data/$(id);it'\\''s'`);
});

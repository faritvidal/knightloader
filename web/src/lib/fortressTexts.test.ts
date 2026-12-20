import { describe, expect, it } from 'vitest';

import texts from '../../../internal/fortress/texts.json';
import { fortressTexts } from './fortressTexts';
import { load, AVAILABLE } from './locales';

const byLang: Record<string, Record<string, string>> = texts;

// Loaded with the file, where no timeout runs: compiling every catalogue, half
// a megabyte each, outlasts a test's five seconds on a busy machine.
const dicts = Object.fromEntries(await Promise.all(AVAILABLE.map(async (lang) => [lang, await load(lang)])));

// Run `node scripts/gen-fortress-texts.mjs` when one of these fails.
describe('internal/fortress/texts.json', () => {
  it('has a section for every language of the interface', () => {
    expect(Object.keys(byLang).sort()).toEqual([...AVAILABLE].sort());
  });

  it.each(AVAILABLE)('holds the %s texts the locale has, so the status speaks like the interface', (lang) => {
    expect(byLang[lang]).toEqual(fortressTexts({ [lang]: dicts[lang] })[lang]);
  });
});

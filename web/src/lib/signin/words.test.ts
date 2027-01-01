import { describe, expect, it } from 'vitest';
import { TOKEN_SCOPES } from '../api';
import { words } from './words';

describe('words', () => {
  it('names every right a token can carry', () => {
    const t = (key: string) => `<${key}>`;
    const { scopes } = words(t, 'en').tileText('/').tokens;
    for (const scope of TOKEN_SCOPES) expect(scopes[scope]).toMatch(/^<settings\.access\.tokens\./);
  });
});

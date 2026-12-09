// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';

import { refusal } from '../../../lib/api';
import type { TranslationKey } from '../../../lib/i18n';
import { refusalText } from './PhraseCard';

const t = (key: TranslationKey) => key;
const answer = (status: number, body: unknown) => refusal(new Response(JSON.stringify(body), { status }));

describe('refusalText', () => {
  it('words the kit asking for a fresh sign-in', async () => {
    expect(refusalText(t, await answer(403, { error: 'signInAgain', askPassword: false }))).toBe('signin.errors.signInAgain');
  });

  it('says a typed password was wrong', async () => {
    expect(refusalText(t, await answer(403, { error: 'wrong password', code: 'passwordWrong' }))).toBe('pairing.passwordWrong');
  });
});

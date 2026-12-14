import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import { en } from './locales/en';
import { INDEXER_CATEGORIES, addRefusal, failureText } from './indexerSearch';

const t = (key: string, vars: Record<string, string | number> = {}) =>
  Object.entries(vars).reduce((s, [k, v]) => s.replaceAll(`{${k}}`, String(v)), (en as Record<string, string>)[key] ?? key);

function refused(code: string, params?: Record<string, string>) {
  const e = new ApiError('english');
  e.code = code;
  e.params = params;
  return e;
}

describe('indexer search', () => {
  it('names every category in English', () => {
    for (const c of INDEXER_CATEGORIES) expect(en).toHaveProperty(c.label);
  });

  it('words each failure code with the indexer and its reason', () => {
    expect(failureText(t, { indexer: 'Geek', code: 'refused', detail: 'Incorrect user credentials' })).toBe(
      'Geek refused the request: Incorrect user credentials',
    );
    expect(failureText(t, { indexer: 'Geek', code: 'timeout' })).toBe('Geek did not answer in time');
    expect(failureText(t, { indexer: 'Geek', code: 'somethingNew', detail: 'x' })).toContain('Geek');
  });

  it('turns an add refusal into the reason a toast shows', () => {
    expect(addRefusal(t, refused('resultGone'))).toBe(en['indexerSearch.gone']);
    expect(addRefusal(t, refused('noUsenet'))).toBe(en['container.noUsenet']);
    expect(addRefusal(t, refused('indexer.notNzb', { indexer: 'Geek', detail: '' }))).toBe(
      'Geek sent something that is not an .nzb file',
    );
    expect(addRefusal(t, new Error('plain'))).toBe('plain');
  });
});

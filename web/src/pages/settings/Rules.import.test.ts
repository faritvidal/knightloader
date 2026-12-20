// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';

import { parseRuleSet, ruleImportReason } from './Rules';

const reasonFor = (text: string) => {
  try {
    parseRuleSet(text);
  } catch (e) {
    return ruleImportReason(e);
  }
  return null;
};

describe('a rule file that cannot be imported', () => {
  it('names each problem by a key every language has', () => {
    expect(reasonFor('{ not json')).toBe('settings.rules.importReason.notJson');
    expect(reasonFor('{"foo":1}')).toBe('settings.rules.importReason.noRules');
    expect(reasonFor('"text"')).toBe('settings.rules.importReason.noRules');
    expect(reasonFor('[1]')).toBe('settings.rules.importReason.badRule');
    expect(reasonFor('[{"conditions":"x"}]')).toBe('settings.rules.importReason.badRule');
  });

  it('takes a bare list of rules', () => {
    expect(parseRuleSet('[{"conditions":[]}]').rules).toHaveLength(1);
  });
});

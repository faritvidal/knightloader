// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { RowRefusal } from '../pages/settings/controls';
import { SettingsProvider, type SettingsDraft } from '../pages/settings/context';
import { shownAt } from '../pages/settings/paths';
import { RuleEditor, type Grammar } from './RuleEditor';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

const grammar = {
  fields: [],
  variables: [],
  actions: [
    { id: 'downloadDir', kind: 'template' },
    { id: 'extractDir', kind: 'template' },
  ],
} as unknown as Grammar;

it('shows a refused folder at its box and at the row of its rule', () => {
  const refused = 'packagizer.rules.2.action.extractDir';
  const draft = {
    cfg: {},
    fieldError: (at: string, below = false) => (shownAt(refused, at, below) ? 'overlaps the watch folder' : undefined),
    showRefusalsAt: () => () => {},
  } as unknown as SettingsDraft;
  act(() =>
    root.render(
      <I18nProvider>
        <SettingsProvider draft={draft} features={{ features: { modules: [], pages: [] }, toggle: async () => {} }}>
          <ul>
            {[1, 2].map((i) => (
              <li key={i}>
                <RowRefusal field={`packagizer.rules.${i}`} below />
              </li>
            ))}
          </ul>
          <RuleEditor
            rule={{ action: {} }}
            field="packagizer.rules.2"
            flavour="packagizer"
            grammar={grammar}
            problems={[]}
            categories={[]}
            onChange={() => {}}
          />
        </SettingsProvider>
      </I18nProvider>,
    ),
  );
  expect([...host.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['', 'overlaps the watch folder']);
  const invalid = [...host.querySelectorAll('input[aria-invalid="true"]')];
  expect(invalid).toHaveLength(1);
  expect(document.getElementById(invalid[0].getAttribute('aria-describedby')!)?.textContent).toBe('overlaps the watch folder');
});

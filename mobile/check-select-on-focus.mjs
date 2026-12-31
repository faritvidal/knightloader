// A field that marks its text on focus loses no typed character on Android.
//
// React Native selects the text once more with the first layout after the
// focus, which the first typed character causes, so the second one replaces
// it. The shared TextInput in src/components/Text.tsx marks the text itself.
//
// Run by hand and by CI, from mobile/: `node check-select-on-focus.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

async function focusOn(os, props) {
  const { TextInput } = compile(join(here, 'src', 'components', 'Text.tsx'), {
    'react-native': {
      Platform: { OS: os },
      StyleSheet: { flatten: (s) => s },
      Text: 'NativeText',
      TextInput: 'NativeTextInput',
      View: 'View',
    },
    '../i18n/I18nContext': { useT: () => ({ lang: 'en' }) },
    '../theme/AppearanceContext': { useAppearance: () => ({ c: {} }) },
    '../theme/font': { familyFor: () => 'Plex' },
    '../theme/tokens': { TRACKING: {} },
  });
  const marked = [];
  const shown = mount(() => TextInput(props));
  const input = shown.shown().elements.find((e) => e.type === 'NativeTextInput').props;
  if (input.ref) input.ref.current = { setSelection: (...range) => marked.push(range) };
  input.onFocus({});
  await shown.settle();
  return { marked, native: Boolean(input.selectTextOnFocus) };
}

expect('Android gets the text marked once', await focusOn('android', { value: '#2F6FEB', selectTextOnFocus: true }), {
  marked: [[0, 7]],
  native: false,
});
expect('iOS marks it by itself', await focusOn('ios', { value: '#2F6FEB', selectTextOnFocus: true }), { marked: [], native: true });
expect('any other field keeps its caret', await focusOn('android', { value: 'name' }), { marked: [], native: false });

if (problems.length) {
  console.error('Marking a field on focus:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('ok: a field marks its text once on focus and keeps every typed character');

// The hex field of the phone app's colour picker: it takes a code typed digit
// by digit, and the picker stands above the keyboard with its field in sight.
//
// Run by hand and by CI, from mobile/: `node check-colour-field.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile, mount, React } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const component = (name) => join(here, 'src', 'components', name);
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const window = { width: 360, height: 800 };
const heard = {};
const native = {
  Keyboard: {
    addListener: (event, f) => {
      (heard[event] ??= new Set()).add(f);
      return { remove: () => heard[event].delete(f) };
    },
  },
  Modal: 'Modal',
  PanResponder: { create: (handlers) => ({ panHandlers: handlers }) },
  Pressable: 'Pressable',
  StyleSheet: { create: (s) => s },
  View: 'View',
  useWindowDimensions: () => window,
};
const keyboardModule = compile(component('keyboard.ts'), { 'react-native': native });
const { default: ColorPicker } = compile(component('ColorPicker.tsx'), {
  'react-native': native,
  'react-native-safe-area-context': { useSafeAreaInsets: () => ({ top: 24, bottom: 24, left: 0, right: 0 }) },
  '../theme/AppearanceContext': { useAppearance: () => ({ c: {}, corners: {} }) },
  '../theme/MotionContext': { useMotion: () => ({ motion: 'on' }) },
  '../i18n/I18nContext': { useT: () => ({ t: (k) => k }) },
  '../theme/tokens': { TYPE: {}, BTN_H_KEY: 40 },
  './glim': { GlimButton: 'GlimButton' },
  './IconBadge': { Confirm: 'Confirm' },
  './keyboard': keyboardModule,
  './Text': { Text: 'Text', TextInput: 'TextInput' },
});

const flat = (style) => Object.assign({}, ...[style].flat(9).filter(Boolean));
const picked = [];
const props = { visible: true, initial: '#2f6feb', onPick: (hex) => picked.push(hex), onClose: () => {} };
const picker = mount(() => ColorPicker(props));
const find = (test) => picker.shown().elements.find(test);
const field = () => find((e) => e.type === 'TextInput').props;
const type = async (text) => {
  field().onChangeText(text);
  await picker.settle();
};

expect('the field opens on the colour in use', field().value, '#2F6FEB');
expect('a tap on it marks the old code, so typing replaces it', field().selectTextOnFocus, true);
for (const text of ['#2F6FE', '#2F', '', 'C', 'C0F']) {
  await type(text);
  expect('the field keeps what is typed', field().value, text);
}
expect('and half a code changes no colour', picked, []);
await type('C0FFEE');
expect('a whole code without its # is taken', picked, ['#c0ffee']);
expect('and stays as it was typed', field().value, 'C0FFEE');
field().onBlur();
await picker.settle();
expect('leaving the field writes it out', field().value, '#C0FFEE');
await type('12');
field().onBlur();
await picker.settle();
expect('leaving half a code brings the colour back', field().value, '#C0FFEE');

await type('12');
find((e) => e.props.accessibilityLabel === '120°').props.onPress();
await picker.settle();
expect('the hue rail writes over half a code', field().value.startsWith('#'), true);

await type('12');
props.visible = false;
await picker.settle();
props.visible = true;
await picker.settle();
expect('a reopened picker shows its colour', field().value, '#2F6FEB');

const pad = () => flat(find((e) => e.props.accessibilityLabel === 'settings.picker.area').props.style);
const ground = () => flat(find((e) => e.type === 'Pressable').props.style);
const room = () => window.height - ground().paddingTop - ground().paddingBottom;
// Everything of the panel besides the pad: its padding, the gaps, the rail and
// the row with the field.
const REST = 32 + 24 + 22 + 40;
const keyboard = async (height) => {
  for (const f of heard[height ? 'keyboardDidShow' : 'keyboardDidHide'] ?? []) f({ endCoordinates: { height } });
  await picker.settle();
};
expect('the pad fills the panel', pad().width, 280);
await keyboard(300);
expect('the picker rises above the keyboard', ground().paddingBottom >= 300 + 24, true);
expect('with its pad whole where there is room', pad().width, 280);
window.height = 640;
await picker.settle();
expect('on a small phone the pad gives way', pad().width < 280 && pad().width >= 96, true);
expect('and stays a square', pad().height, pad().width);
expect('so the field stays in sight', pad().height + REST <= room(), true);
await keyboard(0);
expect('without the keyboard the pad has its size back', pad().width, 280);
picker.unmount();
expect('a closed picker no longer listens', Object.values(heard).every((s) => s.size === 0), true);

if (problems.length) {
  console.error('The hex field of the colour picker:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('ok: the hex field takes a code digit by digit and stands above the keyboard');

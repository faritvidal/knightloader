// A scroll that holds a text field, or a window with one, lets a tap through
// while the keyboard is up.
//
// The responder system walks the React tree, and a <Modal> sits in that tree
// where it is written, so a ScrollView or FlatList above it takes the first
// tap on any button in the window to close the keyboard. The person taps
// Export, the keyboard goes, nothing else happens, and the second tap works.
// keyboardShouldPersistTaps="handled" hands the tap to the button.
//
// The check names the screens whose scroll hosts such a window and asks each
// of their scrolls to say so.
import { readFileSync } from 'node:fs';

const SCREENS = ['src/screens/SettingsScreen.tsx', 'src/screens/ConnectionsScreen.tsx'];
const SCROLLS = /<(MovingScroll|MovingList|ScrollView|FlatList)\b/g;

/** The opening tag of the element at start, up to its first `>` outside braces. */
function openingTag(src, start) {
  let depth = 0;
  for (let i = start; i < src.length; i++) {
    const ch = src[i];
    if (ch === '{') depth++;
    else if (ch === '}') depth--;
    else if (depth === 0 && ch === '>') return src.slice(start, i + 1);
  }
  return src.slice(start);
}

let failed = 0;
for (const file of SCREENS) {
  const src = readFileSync(new URL(file, import.meta.url), 'utf8');
  for (const m of src.matchAll(SCROLLS)) {
    if (!/keyboardShouldPersistTaps="handled"/.test(openingTag(src, m.index))) {
      const line = src.slice(0, m.index).split('\n').length;
      console.error(`${file}:${line}: <${m[1]}> takes the first tap to close the keyboard; give it keyboardShouldPersistTaps="handled"`);
      failed++;
    }
  }
}
if (failed) process.exit(1);
console.log('keyboard taps ok');
